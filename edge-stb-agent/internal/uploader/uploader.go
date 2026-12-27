// Package uploader mengirim segmen di outbox ke Drive dan menghapusnya setelah dipastikan sampai.
package uploader

import (
	"cmp"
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
	"sync/atomic"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/server"
)

type Uploader struct {
	API       *server.Client
	HTTP      *http.Client // tanpa kredensial apa pun
	OutboxDir string

	failures int
	failedAt map[string]int // urutan gagal terakhir per segmen; 0 berarti belum pernah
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

// ScanOnce mengunggah isi outbox, yang tertua lebih dulu. Segmen yang pernah menghentikan putaran
// diantrekan paling belakang, supaya satu segmen bermasalah tidak menahan yang lain selamanya.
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
			failed = append(failed, err)
			continue
		}
		if err := json.Unmarshal(b, &it.meta); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Or(cmp.Compare(u.failedAt[a.meta.SegmentUID], u.failedAt[b.meta.SegmentUID]),
			a.meta.StartedAt.Compare(b.meta.StartedAt))
	})

	for _, it := range items {
		err := u.one(ctx, it)
		switch {
		case err == nil:
			uploaded++
			delete(u.failedAt, it.meta.SegmentUID)
		case errors.Is(err, os.ErrNotExist): // video sudah dihapus, tinggal catatannya
			os.Remove(it.json)
		case perFile(err):
			failed = append(failed, fmt.Errorf("%s: %w", it.meta.SegmentUID, err))
		default: // server atau jaringan bermasalah: coba lagi nanti
			if u.failedAt == nil {
				u.failedAt = map[string]int{}
			}
			u.failures++
			u.failedAt[it.meta.SegmentUID] = u.failures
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
	if errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errFile, err)
	}
	defer file.Close()
	reply, err := u.API.StartUpload(ctx, it.meta)
	if err != nil {
		return err
	}
	if reply.Status != "ready" {
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() != it.meta.Size {
			return fmt.Errorf("%w: isi video di disk tidak lagi sesuai catatan", errFile)
		}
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
	source := &watched{r: file}
	req, err := http.NewRequestWithContext(ctx, "PUT", url, io.NopCloser(source))
	if err != nil {
		return fmt.Errorf("%w: alamat unggah tidak sah", errFile)
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "video/mp4")
	res, err := u.HTTP.Do(req)
	if err != nil {
		if source.broken.Load() {
			return fmt.Errorf("%w: video tidak terbaca dari disk", errFile)
		}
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

// watched mencatat bila kegagalan datang dari membaca disk, bukan dari jaringan.
type watched struct {
	r      io.Reader
	broken atomic.Bool
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err != nil && err != io.EOF {
		w.broken.Store(true)
	}
	return n, err
}
