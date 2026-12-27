// Package uploader mengirim segmen di outbox ke Drive dan menghapusnya setelah dipastikan sampai.
package uploader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/server"
)

type Uploader struct {
	API       *server.Client
	HTTP      *http.Client // tanpa kredensial apa pun
	OutboxDir string
}

// NewHTTPClient untuk mengirim isi file: tidak mengikuti redirect.
func NewHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// errFile menandai masalah yang hanya mengenai satu segmen; yang lain tetap dicoba.
var errFile = errors.New("segmen ditolak")

type item struct {
	meta      finalize.Meta
	mp4, json string
}

// ScanOnce mengunggah isi outbox, yang tertua lebih dulu.
func (u *Uploader) ScanOnce(ctx context.Context) (uploaded int, err error) {
	paths, err := filepath.Glob(filepath.Join(u.OutboxDir, "*.json"))
	if err != nil {
		return 0, err
	}
	var items []item
	var failed []error
	for _, p := range paths {
		it := item{json: p, mp4: strings.TrimSuffix(p, ".json") + ".mp4"}
		b, err := os.ReadFile(p)
		if err != nil {
			return 0, err
		}
		if err := json.Unmarshal(b, &it.meta); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(a, b item) int { return a.meta.StartedAt.Compare(b.meta.StartedAt) })

	for _, it := range items {
		err := u.one(ctx, it)
		switch {
		case err == nil:
			uploaded++
		case errors.Is(err, os.ErrNotExist): // video sudah dihapus, tinggal catatannya
			os.Remove(it.json)
		case perFile(err):
			failed = append(failed, fmt.Errorf("%s: %w", it.meta.SegmentUID, err))
		default: // server atau jaringan bermasalah: coba lagi nanti
			return uploaded, errors.Join(append(failed, err)...)
		}
	}
	return uploaded, errors.Join(failed...)
}

func perFile(err error) bool {
	var se *server.StatusError
	if errors.As(err, &se) {
		return se.Code >= 400 && se.Code < 500 && se.Code != http.StatusUnauthorized && se.Code != http.StatusTooManyRequests
	}
	return errors.Is(err, errFile)
}

func (u *Uploader) one(ctx context.Context, it item) error {
	file, err := os.Open(it.mp4)
	if err != nil {
		return err
	}
	defer file.Close()
	reply, err := u.API.StartUpload(ctx, it.meta)
	if err != nil {
		return err
	}
	if reply.Status != "ready" {
		if err := u.put(ctx, reply.UploadURL, file, it.meta.Size); err != nil {
			return err
		}
		if err := u.API.Complete(ctx, reply.RecordingID); err != nil {
			return err
		}
	}
	// Video dulu, catatannya belakangan: bila mati di antaranya, sisa catatan dibersihkan putaran berikutnya.
	if err := os.Remove(it.mp4); err != nil {
		return err
	}
	return os.Remove(it.json)
}

func (u *Uploader) put(ctx context.Context, url string, file io.Reader, size int64) error {
	req, err := http.NewRequestWithContext(ctx, "PUT", url, io.NopCloser(file))
	if err != nil {
		return fmt.Errorf("%w: alamat unggah tidak sah", errFile)
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "video/mp4")
	res, err := u.HTTP.Do(req)
	if err != nil {
		// Alamat unggah berisi rahasia sesi: jangan sampai masuk log.
		return fmt.Errorf("unggah gagal: %w", errors.Unwrap(err))
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusConflict: // 409: sudah pernah sampai, biar complete yang memutuskan
		return nil
	}
	if res.StatusCode >= 500 {
		return fmt.Errorf("unggah ditolak: %d", res.StatusCode)
	}
	return fmt.Errorf("%w: unggah dibalas %d", errFile, res.StatusCode)
}
