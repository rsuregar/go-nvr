// Package finalize merapikan segmen yang selesai direkam menjadi file siap unggah.
package finalize

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Meta struct {
	SegmentUID string    `json:"segment_uid"`
	CameraID   int64     `json:"camera_id"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Size       int64     `json:"size"`
	MD5        string    `json:"md5"`
	// TimeUncertain: direkam saat jam STB belum tersinkron.
	TimeUncertain bool `json:"time_uncertain,omitempty"`
}

const defaultCmdTimeout = 2 * time.Minute

type Finalizer struct {
	FFmpeg, FFprobe, RecDir, OutboxDir, BadDir string
	Grace                                      time.Duration // nol berarti 60 detik
	CmdTimeout                                 time.Duration // nol berarti defaultCmdTimeout
	IsActive                                   func(runDir string) bool

	once   sync.Once
	id     string   // identitas proses ini pada tanda jam
	marked []string // uid tidak pasti yang dibuat proses ini

	seen map[string]stamp // isi folder aktif pada putaran sebelumnya
}

type stamp struct {
	size    int64
	modTime time.Time
}

// Ekstensi dibuang dulu: "4" di ".mp4" berarti menit bagi paket time.
const nameLayout = "20060102T150405Z"

// errBadFile menandai isi file yang memang rusak, bukan gangguan pada mesin.
var errBadFile = errors.New("file rusak")

// SegmentUID sama untuk segmen yang sama, walau dirapikan ulang setelah mati mendadak.
func SegmentUID(runUID, fileName string) string {
	sum := sha256.Sum256([]byte(runUID + "/" + fileName))
	return hex.EncodeToString(sum[:16])
}

// ScanOnce memproses semua segmen yang sudah selesai ditulis.
func (f *Finalizer) ScanOnce(ctx context.Context) (done, bad int, err error) {
	grace := f.Grace
	if grace == 0 {
		grace = time.Minute
	}
	if err := os.MkdirAll(f.OutboxDir, 0o700); err != nil {
		return 0, 0, err
	}
	runs, err := filepath.Glob(filepath.Join(f.RecDir, "*", "*"))
	if err != nil {
		return 0, 0, err
	}
	// Waktu di masa depan terjadi setelah jam dikoreksi mundur: itu bukan file baru.
	recent := func(t time.Time) bool { age := time.Since(t); return age >= 0 && age < grace }
	previous := f.seen
	f.seen = map[string]stamp{}
	for _, run := range runs {
		info, err := os.Stat(run)
		if err != nil || !info.IsDir() {
			continue
		}
		cameraID, err := strconv.ParseInt(filepath.Base(filepath.Dir(run)), 10, 64)
		if err != nil {
			continue
		}
		active := f.IsActive != nil && f.IsActive(run)
		entries, err := os.ReadDir(run)
		if err != nil {
			return done, bad, err
		}
		var files []os.FileInfo
		var changed []bool // folder aktif: file yang belum terbukti diam sejak putaran lalu
		newest := 0
		for _, e := range entries {
			if fi, err := e.Info(); err == nil && filepath.Ext(e.Name()) == ".mp4" {
				files = append(files, fi)
				if active {
					path := filepath.Join(run, fi.Name())
					now := stamp{fi.Size(), fi.ModTime()}
					last, known := previous[path]
					changed = append(changed, !known || last.size != now.size || !last.modTime.Equal(now.modTime))
					f.seen[path] = now
				}
				if !fi.ModTime().Before(files[newest].ModTime()) {
					newest = len(files) - 1
				}
			}
		}
		for i, fi := range files {
			// Di folder aktif, jam yang mundur bisa membuat file lama tampak terbaru. Karena itu file
			// juga harus diam selama satu putaran sebelum dianggap selesai.
			if (active && (i == newest || changed[i])) || (!active && recent(fi.ModTime())) {
				continue
			}
			src := filepath.Join(run, fi.Name())
			switch err := f.process(ctx, cameraID, src); {
			case err == nil:
				done++
			case errors.Is(err, errBadFile):
				slog.Warn("segmen rusak dipindahkan", "file", src, "err", err)
				if err := f.quarantine(src); err != nil {
					return done, bad, err
				}
				bad++
			default:
				return done, bad, err
			}
		}
		if !active && len(files) == 0 && !recent(info.ModTime()) {
			if os.Remove(run) == nil { // gagal bila ternyata tidak kosong
				os.Remove(run + markerExt)
			}
		}
	}
	return done, bad, nil
}

func (f *Finalizer) quarantine(src string) error {
	if err := os.MkdirAll(f.BadDir, 0o700); err != nil {
		return err
	}
	run := filepath.Dir(src)
	name := filepath.Base(filepath.Dir(run)) + "_" + filepath.Base(run) + "_" + filepath.Base(src)
	return os.Rename(src, filepath.Join(f.BadDir, name))
}

func (f *Finalizer) process(ctx context.Context, cameraID int64, src string) error {
	uid := SegmentUID(filepath.Base(filepath.Dir(src)), filepath.Base(src))
	out := filepath.Join(f.OutboxDir, uid+".mp4")
	jsonPath := filepath.Join(f.OutboxDir, uid+".json")
	if exists(out) && exists(jsonPath) { // sudah jadi, hanya sumbernya belum sempat dihapus
		return os.Remove(src)
	}
	started, err := time.Parse(nameLayout, strings.TrimSuffix(filepath.Base(src), ".mp4"))
	if err != nil {
		return fmt.Errorf("%w: nama file %s", errBadFile, filepath.Base(src))
	}
	video, _, err := f.probe(ctx, src)
	if err != nil {
		return err
	}

	tmp := filepath.Join(f.OutboxDir, uid+".tmp")
	defer os.Remove(tmp)
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", src, "-map", "0", "-c", "copy"}
	if video == "hevc" {
		args = append(args, "-tag:v", "hvc1") // Safari dan iOS
	}
	if err := f.run(ctx, nil, f.FFmpeg, append(args, "-movflags", "+faststart", "-f", "mp4", tmp)...); err != nil {
		return err
	}
	_, duration, err := f.probe(ctx, tmp)
	if err != nil {
		return err
	}
	if duration <= 0 {
		return fmt.Errorf("%w: durasi nol", errBadFile)
	}
	size, sum, err := syncAndHash(tmp)
	if err != nil {
		return err
	}
	unsure, mine := f.marker(filepath.Dir(src))
	meta, err := json.Marshal(Meta{SegmentUID: uid, CameraID: cameraID, StartedAt: started,
		DurationMS: duration, Size: size, MD5: sum, TimeUncertain: unsure})
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, out); err != nil {
		return err
	}
	// JSON ditulis terakhir: tanpa JSON, file belum dianggap siap.
	if err := writeSynced(jsonPath, meta); err != nil {
		return err
	}
	if unsure && mine {
		f.marked = append(f.marked, uid)
	}
	if err := syncDir(f.OutboxDir); err != nil {
		return err
	}
	return os.Remove(src)
}

// probe mengembalikan codec video dan durasi dalam milidetik.
func (f *Finalizer) probe(ctx context.Context, file string) (video string, ms int64, err error) {
	var out strings.Builder
	err = f.run(ctx, &out, f.FFprobe, "-v", "error", "-show_entries",
		"stream=codec_type,codec_name:format=duration", "-of", "json", file)
	if err != nil {
		return "", 0, err
	}
	var info struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
			CodecType string `json:"codec_type"`
		}
		Format struct{ Duration string }
	}
	if err := json.Unmarshal([]byte(out.String()), &info); err != nil {
		return "", 0, fmt.Errorf("keluaran ffprobe: %w", err)
	}
	for _, s := range info.Streams {
		if s.CodecType == "video" {
			video = s.CodecName
		}
	}
	if video == "" {
		return "", 0, fmt.Errorf("%w: tanpa video", errBadFile)
	}
	seconds, _ := strconv.ParseFloat(info.Format.Duration, 64)
	return video, int64(math.Round(seconds * 1000)), nil
}

// Gangguan mesin: file sumber harus tetap di tempat dan dicoba lagi.
var environmentErrors = []string{"No space left on device", "Read-only file system", "Disk quota exceeded", "Permission denied"}

func (f *Finalizer) run(ctx context.Context, stdout io.Writer, name string, args ...string) error {
	timeout := f.CmdTimeout
	if timeout <= 0 {
		timeout = defaultCmdTimeout
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, name, args...)
	var stderr strings.Builder
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cmdCtx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s: waktu habis: %w", filepath.Base(name), context.DeadlineExceeded)
	}
	msg := strings.TrimSpace(stderr.String())
	var exit *exec.ExitError
	if !errors.As(err, &exit) || !exit.Exited() {
		return fmt.Errorf("%s: %w", filepath.Base(name), err) // tidak bisa dijalankan atau dimatikan sistem
	}
	for _, e := range environmentErrors {
		if strings.Contains(msg, e) {
			return fmt.Errorf("%s: %s", filepath.Base(name), e)
		}
	}
	return fmt.Errorf("%w: %s", errBadFile, msg)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func syncAndHash(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	h := md5.New()
	n, err := io.Copy(h, file)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), file.Sync()
}

func writeSynced(path string, data []byte) error {
	tmp := path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
