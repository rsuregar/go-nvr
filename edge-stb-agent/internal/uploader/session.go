package uploader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
)

// session menyimpan sesi unggah Drive di samping video, supaya unggahan yang putus bisa dilanjutkan.
// Alamatnya rahasia: berkas hanya boleh dibaca agen.
type session struct {
	RecordingID int64  `json:"recording_id"`
	UploadURL   string `json:"upload_url"`
	// Waktu yang didaftarkan ke server. Bila catatan sudah dikoreksi, sesi ini tidak dipakai lagi.
	StartedAt     time.Time `json:"started_at"`
	TimeUncertain bool      `json:"time_uncertain,omitempty"`
}

func (s session) registered(m finalize.Meta) bool {
	return s.StartedAt.Equal(m.StartedAt) && s.TimeUncertain == m.TimeUncertain
}

// errSession berarti sesi tidak bisa dipakai lagi dan harus diminta ulang.
var errSession = errors.New("sesi unggah tidak berlaku")

func readSession(path string) (s session, ok bool) {
	b, err := os.ReadFile(path)
	return s, err == nil && json.Unmarshal(b, &s) == nil && s.UploadURL != ""
}

func writeSession(path string, s session) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// received menanyakan berapa byte yang sudah sampai. done berarti file sudah lengkap di Drive.
func (u *Uploader) received(ctx context.Context, url string, size int64) (offset int64, done bool, err error) {
	req, err := http.NewRequestWithContext(ctx, "PUT", url, http.NoBody)
	if err != nil {
		return 0, false, errSession
	}
	req.Header.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
	res, err := u.HTTP.Do(req)
	if err != nil {
		return 0, false, fmt.Errorf("tanya sesi unggah gagal: %w", errors.Unwrap(err))
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	switch code := res.StatusCode; {
	case code == http.StatusOK || code == http.StatusCreated || code == http.StatusConflict:
		return 0, true, nil
	case code == http.StatusPermanentRedirect: // 308: belum lengkap
		have := res.Header.Get("Range")
		if have == "" {
			return 0, false, nil
		}
		last, err := strconv.ParseInt(strings.TrimPrefix(have, "bytes=0-"), 10, 64)
		if err != nil || last < 0 || last >= size {
			return 0, false, errSession
		}
		return last + 1, false, nil
	case code >= 400 && code < 500 && code != http.StatusTooManyRequests:
		return 0, false, errSession
	default:
		return 0, false, fmt.Errorf("tanya sesi unggah dibalas %d", code)
	}
}
