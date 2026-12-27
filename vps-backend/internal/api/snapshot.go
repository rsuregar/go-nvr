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
	"sync"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	// Awal rekaman sudah cukup: segmen dari STB ber-faststart, jadi gambar pertama ada di depan.
	snapshotBytes = 4 << 20
	maxSnapshots  = 3 // pengambilan gambar bersamaan; layar kamera meminta puluhan sekaligus
)

// snapshots menyimpan satu gambar per kamera, sampai ada rekaman yang lebih baru.
type snapshots struct {
	mu       sync.Mutex
	byCamera map[int64]snapshotImage
}

type snapshotImage struct {
	recording int64
	jpeg      []byte // nil: rekaman ini tidak bisa dijadikan gambar
}

func (c *snapshots) get(camera, recording int64) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.byCamera[camera]
	return img.jpeg, ok && img.recording == recording
}

func (c *snapshots) put(camera, recording int64, jpeg []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byCamera == nil {
		c.byCamera = map[int64]snapshotImage{}
	}
	c.byCamera[camera] = snapshotImage{recording, jpeg}
}

// snapshot memberi gambar kecil kamera, diambil dari rekaman terbarunya.
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	var cam store.Camera
	if err == nil {
		cam, err = s.viewableCamera(r, id)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	rec, err := s.Store.LatestReadyRecording(r.Context(), cam.ID)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "no_recording")
		return
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	jpeg, err := s.snapshotOf(r.Context(), rec)
	switch {
	case r.Context().Err() != nil:
		return
	case err != nil:
		s.failDrive(w, r, err)
		return
	case jpeg == nil:
		fail(w, http.StatusNotFound, "no_recording")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("Content-Length", strconv.Itoa(len(jpeg)))
	h.Set("Cache-Control", "private, max-age=60")
	w.Write(jpeg)
}

// snapshotOf mengembalikan gambar pertama rekaman, atau nil bila tidak bisa digambar.
func (s *Server) snapshotOf(ctx context.Context, rec store.Recording) ([]byte, error) {
	if jpeg, ok := s.shots.get(rec.CameraID, rec.ID); ok {
		return jpeg, nil
	}
	select {
	case s.shotSlots <- struct{}{}:
		defer func() { <-s.shotSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Permintaan lain mungkin sudah membuatnya selagi menunggu giliran.
	if jpeg, ok := s.shots.get(rec.CameraID, rec.ID); ok {
		return jpeg, nil
	}
	jpeg, err := s.takeSnapshot(ctx, rec)
	if err == nil {
		s.shots.put(rec.CameraID, rec.ID, jpeg)
	}
	return jpeg, err
}

func (s *Server) takeSnapshot(ctx context.Context, rec store.Recording) ([]byte, error) {
	res, err := s.Drive.Open(ctx, rec.GDriveFileID, fmt.Sprintf("bytes=0-%d", snapshotBytes-1))
	if errors.Is(err, drive.ErrNotFound) {
		slog.Warn("file rekaman hilang di Drive", "recording", rec.ID)
		return nil, nil
	}
	if err != nil {
		return nil, driveError{err}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return nil, nil
	}

	dir, err := os.MkdirTemp(s.ClipDir, clipPrefix+"foto-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "in.mp4")
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if _, err := io.Copy(file, io.LimitReader(res.Body, snapshotBytes)); err != nil {
		return nil, driveError{err}
	}

	limited, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	jpeg, err := exec.CommandContext(limited, "ffmpeg", "-nostdin", "-v", "error",
		// Berkas berasal dari STB: hanya dibaca sebagai MP4, tanpa mengikuti isi yang menunjuk ke tempat lain.
		"-protocol_whitelist", "file", "-f", "mp4", "-i", path, "-frames:v", "1",
		"-vf", "scale='min(640,iw)':-2", "-pix_fmt", "yuvj420p", "-q:v", "5", "-f", "mjpeg", "pipe:1").Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(jpeg) == 0 {
		slog.Warn("gambar kamera tidak bisa dibuat", "recording", rec.ID, "err", err)
		return nil, nil
	}
	return jpeg, nil
}
