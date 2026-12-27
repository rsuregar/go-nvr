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
		if it.meta, err = readMeta(p); err != nil {
			failed = append(failed, err)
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
			os.Remove(it.sessionPath())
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

func readMeta(path string) (m finalize.Meta, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return m, nil
}

func perFile(err error) bool {
	var se *server.StatusError
	if errors.As(err, &se) {
		return se.Code >= 400 && se.Code < 500 && se.Code != http.StatusUnauthorized && se.Code != http.StatusTooManyRequests
	}
	return errors.Is(err, errFile)
}

func (u *Uploader) one(ctx context.Context, it item) (err error) {
	// Dibaca ulang: satu putaran bisa berlangsung berjam-jam, dan koreksi jam menulis ulang catatan.
	if it.meta, err = readMeta(it.json); errors.Is(err, os.ErrNotExist) {
		return err
	} else if err != nil {
		return fmt.Errorf("%w: %w", errFile, err)
	}
	file, err := os.Open(it.mp4)
	if errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errFile, err)
	}
	defer file.Close()

	path := it.sessionPath()
	s, resume := readSession(path)
	if resume && !s.registered(it.meta) {
		os.Remove(path)
		resume = false
	}
	if resume {
		offset, done, err := u.received(ctx, s.UploadURL, it.meta.Size)
		if err == nil && !done {
			err = u.send(ctx, s.UploadURL, file, offset, it.meta.Size)
		}
		switch {
		case errors.Is(err, errSession):
			os.Remove(path)
			resume = false // minta sesi baru di putaran ini juga
		case err != nil:
			return err
		}
	}
	if !resume {
		reply, err := u.API.StartUpload(ctx, it.meta)
		if err != nil {
			return err
		}
		if reply.Status == "ready" {
			return it.discard()
		}
		s = session{RecordingID: reply.RecordingID, UploadURL: reply.UploadURL,
			StartedAt: it.meta.StartedAt, TimeUncertain: it.meta.TimeUncertain}
		if err := writeSession(path, s); err != nil {
			return err
		}
		if err := u.send(ctx, s.UploadURL, file, 0, it.meta.Size); err != nil {
			if errors.Is(err, errSession) {
				os.Remove(path)
				return fmt.Errorf("%w: %w", errFile, err)
			}
			return err
		}
	}
	// Jangan sahkan waktu yang baru saja dikoreksi: putaran berikutnya mendaftar ulang.
	if now, err := readMeta(it.json); err == nil && !s.registered(now) {
		os.Remove(path)
		return fmt.Errorf("%w: waktu dikoreksi saat diunggah", errFile)
	}
	if err := u.API.Complete(ctx, s.RecordingID); err != nil {
		if perFile(err) { // isi tidak cocok atau catatan sudah tidak ada: mulai dari awal
			os.Remove(path)
		}
		return err
	}
	return it.discard()
}

// discard menghapus salinan lokal. Video dulu, catatannya belakangan: bila mati di antaranya,
// sisa catatan dibersihkan putaran berikutnya.
func (it item) discard() error {
	if err := os.Remove(it.mp4); err != nil {
		return err
	}
	os.Remove(it.sessionPath())
	return os.Remove(it.json)
}

func (it item) sessionPath() string { return strings.TrimSuffix(it.json, ".json") + ".session" }

// send mengirim isi file mulai dari offset.
func (u *Uploader) send(ctx context.Context, url string, file *os.File, offset, size int64) error {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return fmt.Errorf("%w: isi video di disk tidak lagi sesuai catatan", errFile)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return fmt.Errorf("%w: %w", errFile, err)
	}
	return u.put(ctx, url, file, offset, size)
}

func (u *Uploader) put(ctx context.Context, url string, file io.Reader, offset, size int64) error {
	source := &watched{r: file}
	req, err := http.NewRequestWithContext(ctx, "PUT", url, io.NopCloser(source))
	if err != nil {
		return errSession
	}
	req.ContentLength = size - offset
	req.Header.Set("Content-Type", "video/mp4")
	if offset > 0 {
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size))
	}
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
	switch code := res.StatusCode; {
	case code == http.StatusOK || code == http.StatusCreated || code == http.StatusConflict: // 409: sudah pernah sampai
		return nil
	case code >= 400 && code < 500 && code != http.StatusTooManyRequests:
		return errSession
	default: // termasuk 308: baru sebagian, dilanjutkan putaran berikutnya
		return fmt.Errorf("unggah dibalas %d", code)
	}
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
