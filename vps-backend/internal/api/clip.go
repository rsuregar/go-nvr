package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	maxClipSeconds = 300
	maxClips       = 2 // tiap klip mengunduh beberapa segmen dan menjalankan FFmpeg (PRD 6.5)
	clipPrefix     = "cctv-klip-"
	clipSendLimit  = 30 * time.Minute
	// Waktu mulai segmen dibulatkan ke detik; selisih sambungan di bawah ini berarti bersambung.
	joinSlack = 1500 * time.Millisecond
)

// clip menyusun potongan kejadian dari segmen di Drive, tanpa encode ulang.
func (s *Server) clip(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	var cam store.Camera
	if err == nil {
		cam, err = s.viewableCamera(r, id)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !current(r).grants.Download(cam.WorkspaceID, cam.ID) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	start, errStart := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
	seconds, errLength := strconv.Atoi(r.URL.Query().Get("duration"))
	if errStart != nil || errLength != nil || seconds < 1 || seconds > maxClipSeconds {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	length := time.Duration(seconds) * time.Second
	list, err := s.Store.ReadyRecordings(r.Context(), cam.ID, start, start.Add(length))
	if err != nil {
		failErr(w, r, err)
		return
	}
	if len(list) == 0 {
		fail(w, http.StatusNotFound, "no_recording")
		return
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), cam.WorkspaceID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	release := sync.OnceFunc(func() { s.clips.Add(-1) })
	defer release()
	if s.clips.Add(1) > maxClips {
		fail(w, http.StatusTooManyRequests, "clip_busy")
		return
	}

	dir, err := os.MkdirTemp(s.ClipDir, clipPrefix)
	if err != nil {
		failErr(w, r, err)
		return
	}
	defer os.RemoveAll(dir)
	out, covered, err := s.buildClip(r.Context(), dir, list, start, start.Add(length))
	switch {
	case r.Context().Err() != nil:
		return
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "no_recording")
		return
	case err != nil:
		s.failDrive(w, r, err)
		return
	}
	file, err := os.Open(out)
	if err != nil {
		failErr(w, r, err)
		return
	}
	defer file.Close()
	// Hasilnya tetap terbaca lewat file yang terbuka. Jatah dilepas sekarang, supaya unduhan
	// yang lambat tidak menahan klip orang lain.
	os.RemoveAll(dir)
	release()
	// Penulis tanpa tenggat (tes) membalas ErrNotSupported; tidak apa-apa.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(clipSendLimit))

	zone, err := time.LoadLocation(ws.Timezone)
	if err != nil {
		zone = time.UTC
	}
	h := w.Header()
	h.Set("Content-Type", "video/mp4")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-klip.mp4"`, cam.Code, start.In(zone).Format("20060102-150405")))
	if gap := (length - covered).Round(time.Second); gap >= time.Second {
		h.Set("X-Clip-Gap-Seconds", strconv.Itoa(int(gap/time.Second)))
	}
	http.ServeContent(w, r, "", time.Time{}, file)
}

// buildClip mengambil segmen yang beririsan dengan [start, end) dan menyambungnya.
// covered adalah lamanya bagian yang benar-benar ada rekamannya; store.ErrNotFound bila tidak ada.
func (s *Server) buildClip(ctx context.Context, dir string, list []store.Recording, start, end time.Time) (string, time.Duration, error) {
	var concat strings.Builder
	var covered time.Duration
	var first string
	cursor := start // segmen yang bertumpuk tidak diulang
	for i, rec := range list {
		began := rec.StartedAt
		// Lanjutan langsung segmen sebelumnya disambung pas, tanpa memotong awalnya.
		if first != "" && began.Sub(cursor).Abs() < joinSlack {
			began = cursor
		}
		from, to := later(cursor, began), earlier(end, began.Add(time.Duration(rec.DurationMS)*time.Millisecond))
		if !to.After(from) {
			continue
		}
		name := fmt.Sprintf("seg%d.mp4", i)
		err := s.fetch(ctx, rec, filepath.Join(dir, name))
		if errors.Is(err, drive.ErrNotFound) {
			slog.Warn("file rekaman hilang di Drive", "recording", rec.ID)
			continue
		}
		if err != nil {
			return "", 0, err
		}
		// Berkas dari STB hanya boleh dibaca sebagai MP4: FFmpeg yang menebak jenis bisa mengikuti
		// isi yang menunjuk ke tempat lain.
		if !isMP4(filepath.Join(dir, name)) {
			slog.Warn("file rekaman bukan MP4", "recording", rec.ID)
			continue
		}
		if first == "" {
			first = name
		}
		fmt.Fprintf(&concat, "file '%s'\ninpoint %.3f\noutpoint %.3f\n", name, from.Sub(began).Seconds(), to.Sub(began).Seconds())
		covered += to.Sub(from)
		cursor = to
	}
	if first == "" {
		return "", 0, store.ErrNotFound
	}
	if err := os.WriteFile(filepath.Join(dir, "list.txt"), []byte(concat.String()), 0o600); err != nil {
		return "", 0, err
	}
	args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "file", "-f", "concat", "-safe", "1", "-i", "list.txt", "-c", "copy", "-movflags", "+faststart"}
	limited, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	codec, err := exec.CommandContext(limited, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", filepath.Join(dir, first)).Output()
	if err != nil {
		return "", 0, fmt.Errorf("ffprobe: %w", err)
	}
	// Tanpa tanda hvc1, Safari dan iPhone tidak memutar H.265.
	if strings.TrimSpace(string(codec)) == "hevc" {
		args = append(args, "-tag:v", "hvc1")
	}
	cmd := exec.CommandContext(limited, "ffmpeg", append(args, "out.mp4")...)
	cmd.Dir = dir
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", 0, fmt.Errorf("ffmpeg: %w: %s", err, msg)
	}
	return filepath.Join(dir, "out.mp4"), covered, nil
}

// isMP4 memeriksa kotak "ftyp" di awal berkas, seperti semua segmen buatan agen.
func isMP4(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var head [8]byte
	_, err = io.ReadFull(file, head[:])
	return err == nil && string(head[4:]) == "ftyp"
}

// fetch menyalin satu rekaman dari Drive ke path.
func (s *Server) fetch(ctx context.Context, rec store.Recording, path string) error {
	res, err := s.Drive.Open(ctx, rec.GDriveFileID, "")
	if errors.Is(err, drive.ErrNotFound) {
		return err
	}
	if err != nil {
		return driveError{err}
	}
	defer res.Body.Close()
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	n, err := io.Copy(file, io.LimitReader(res.Body, maxSegmentSize+1))
	if err != nil {
		return driveError{err}
	}
	if n > maxSegmentSize {
		return fmt.Errorf("file rekaman melebihi batas ukuran")
	}
	return file.Close()
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// RemoveStaleClips membersihkan folder klip yang tertinggal saat server mati di tengah penyusunan.
// dir kosong berarti folder sementara sistem.
func RemoveStaleClips(dir string) {
	if dir == "" {
		dir = os.TempDir()
	}
	stale, err := filepath.Glob(filepath.Join(dir, clipPrefix+"*"))
	if err != nil {
		return
	}
	for _, path := range stale {
		if err := os.RemoveAll(path); err != nil {
			slog.Warn("sisa klip tidak bisa dihapus", "err", err)
		}
	}
}
