// Package recorder menjalankan FFmpeg yang merekam satu kamera ke segmen di disk.
package recorder

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type Camera struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	RTSPURL    string `json:"rtsp_url"`
	RTSPSubURL string `json:"rtsp_sub_url,omitempty"`
	LiveURL    string `json:"live_url,omitempty"` // tujuan siaran di VPS; kosong berarti tidak disiarkan
}

type Options struct {
	FFmpeg, RecDir           string
	SegmentSeconds           int
	StallAfter, RestartDelay time.Duration // nol berarti bawaan 30 dan 5 detik
	Log                      *slog.Logger
	OnError                  func(cameraID int64, message string) // pesan sudah disensor
	FFprobe                  string                               // kosong berarti alamat dipakai apa adanya
	OnCodec                  func(cameraID int64, main, sub string)
	LiveTag                  string // tanda pada FFmpeg siaran, lihat KillOrphans
}

const stopGrace = 5 * time.Second

// Args adalah argumen FFmpeg. MP4 terfragmentasi yang langsung ditulis tetap terbaca bila listrik mati.
func Args(rtspURL, runDir string, segmentSeconds int) []string {
	return []string{
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-rtsp_transport", "tcp", "-timeout", "10000000", "-i", rtspURL,
		"-map", "0:v:0", "-map", "0:a:0?", "-c:v", "copy", "-c:a", "aac", "-b:a", "64k",
		"-f", "segment", "-segment_time", strconv.Itoa(segmentSeconds), "-segment_format", "mp4",
		// flush_packets: tanpa ini FFmpeg menahan ratusan KB di memori sebelum menulis,
		// sehingga listrik mati pada gambar berbitrate rendah menghilangkan semuanya.
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof:flush_packets=1",
		"-reset_timestamps", "1", "-strftime", "1", filepath.Join(runDir, "%Y%m%dT%H%M%SZ.mp4"),
	}
}

// Run merekam sampai ctx dibatalkan. Tiap kali FFmpeg dimulai dipakai folder baru,
// sehingga jam yang mundur tidak bisa menimpa rekaman lama.
func Run(ctx context.Context, cam Camera, o Options, onRun func(runDir string, active bool)) {
	if o.StallAfter == 0 {
		o.StallAfter = 30 * time.Second
	}
	if o.RestartDelay == 0 {
		o.RestartDelay = 5 * time.Second
	}
	log := o.Log.With("camera", cam.Code)
	source, check := cam, o.FFprobe != ""
	for ctx.Err() == nil {
		if check {
			source.RTSPURL = resolve(ctx, cam, o, log)
		}
		recorded, err := runOnce(ctx, source, o, log, onRun)
		check = o.FFprobe != "" && !recorded // alamat atau codec mungkin berubah
		if err != nil && ctx.Err() == nil {
			log.Warn("perekaman berhenti, diulang", "err", Redact(err.Error()))
			if o.OnError != nil {
				o.OnError(cam.ID, Redact(err.Error()))
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(o.RestartDelay):
		}
	}
}

// resolve memeriksa kamera dan melaporkan codecnya. Bila gagal, alamat dari config tetap dipakai.
func resolve(ctx context.Context, cam Camera, o Options, log *slog.Logger) string {
	url, main, err := Resolve(ctx, o.FFprobe, cam.RTSPURL, false)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("kamera tidak bisa diperiksa", "err", err)
			if o.OnError != nil {
				o.OnError(cam.ID, err.Error())
			}
		}
		return cam.RTSPURL
	}
	if url != cam.RTSPURL {
		log.Warn("alamat di config tidak jalan, memakai alamat lain", "url", Redact(url))
	}
	if o.OnCodec != nil {
		var sub string
		if cam.RTSPSubURL != "" {
			_, sub, _ = Resolve(ctx, o.FFprobe, cam.RTSPSubURL, true)
		}
		o.OnCodec(cam.ID, main, sub)
	}
	return url
}

// runOnce mengembalikan recorded bila FFmpeg sempat menulis sesuatu.
func runOnce(ctx context.Context, cam Camera, o Options, log *slog.Logger, onRun func(string, bool)) (recorded bool, err error) {
	uid := make([]byte, 8)
	rand.Read(uid)
	dir := filepath.Join(o.RecDir, strconv.FormatInt(cam.ID, 10), hex.EncodeToString(uid))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	onRun(dir, true)
	defer onRun(dir, false)
	// Dijalankan sebelum onRun(false): sesudah itu perapih boleh memindahkan file.
	defer func() { recorded = recorded || dirSize(dir) > 0 }()

	cmd := exec.Command(o.FFmpeg, Args(cam.RTSPURL, dir, o.SegmentSeconds)...)
	cmd.Env = append(os.Environ(), "TZ=UTC") // nama file memakai UTC
	out := &lineLogger{log: log}
	// Baris terakhir FFmpeg biasanya menyebut sebabnya (kode salah, kamera tidak terjangkau).
	// Semua jalur keluar menunggu FFmpeg selesai, jadi out sudah tidak ditulis lagi.
	defer func() {
		if err != nil && ctx.Err() == nil && out.last != "" {
			err = fmt.Errorf("%w: %s", err, out.last)
		}
	}()
	cmd.Stderr = out
	cmd.WaitDelay = stopGrace
	if err := cmd.Start(); err != nil {
		return false, err
	}
	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		out.flush()
		done <- err
	}()

	tick := time.NewTicker(min(o.StallAfter/4, time.Second))
	defer tick.Stop()
	size, grew := int64(0), time.Now()
	for {
		select {
		case err := <-done:
			if err == nil {
				err = errors.New("stream berakhir")
			}
			return recorded, err
		case <-ctx.Done():
			cmd.Process.Signal(os.Interrupt)
			select {
			case <-done:
			case <-time.After(stopGrace):
				cmd.Process.Kill()
				<-done
			}
			return recorded, ctx.Err()
		case <-tick.C:
			if now := dirSize(dir); now != size {
				size, grew, recorded = now, time.Now(), recorded || now > 0
			} else if time.Since(grew) >= o.StallAfter {
				cmd.Process.Kill()
				<-done
				return recorded, errors.New("rekaman tidak bertambah")
			}
		}
	}
}

// dirSize menjumlahkan ukuran file; file yang sedang dipindah perapih dilewati.
func dirSize(dir string) (total int64) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// lineLogger meneruskan stderr FFmpeg per baris, setelah rahasia dihapus.
type lineLogger struct {
	log  *slog.Logger
	buf  []byte
	last string // baris terakhir, sudah disensor
}

const maxLine = 4096

func (l *lineLogger) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			break
		}
		l.emit(l.buf[:i])
		l.buf = l.buf[i+1:]
	}
	if len(l.buf) > maxLine {
		l.flush()
	}
	return len(p), nil
}

func (l *lineLogger) flush() {
	l.emit(l.buf)
	l.buf = nil
}

func (l *lineLogger) emit(line []byte) {
	if line = bytes.TrimSpace(line); len(line) > 0 {
		l.last = Redact(string(line))
		l.log.Warn("ffmpeg", "msg", l.last)
	}
}
