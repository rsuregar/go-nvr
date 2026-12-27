package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const maxListRange = 31 * 24 * time.Hour

// Satu rentang saja. Bentuk lain diabaikan, sesuai izin RFC 9110, dan dibalas 200 utuh.
var singleRange = regexp.MustCompile(`^bytes=(\d+-\d*|-\d+)$`)

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func (s *Server) workspaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Workspaces(r.Context())
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID       int64  `json:"id"`
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Timezone string `json:"timezone"`
	}
	out := make([]item, len(list))
	for i, v := range list {
		out[i] = item(v)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) cameras(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	list, err := s.Store.CamerasByWorkspace(r.Context(), id)
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID       int64  `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		IsActive bool   `json:"is_active"`
	}
	out := make([]item, len(list))
	for i, v := range list {
		out[i] = item{v.ID, v.Code, v.Name, v.IsActive}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) recordings(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		_, err = s.Store.CameraByID(r.Context(), id)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	from, errFrom := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, errTo := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil || !to.After(from) || to.Sub(from) > maxListRange {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	list, err := s.Store.ReadyRecordings(r.Context(), id, from, to)
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID         int64     `json:"id"`
		StartedAt  time.Time `json:"started_at"`
		DurationMS int64     `json:"duration_ms"`

		TimeUncertain bool  `json:"time_uncertain,omitempty"`
		FileSize      int64 `json:"file_size"`
	}
	out := make([]item, len(list))
	for i, v := range list {
		out[i] = item{v.ID, v.StartedAt, v.DurationMS, v.TimeUncertain, v.FileSize}
	}
	writeJSON(w, http.StatusOK, out)
}

// stream meneruskan video dari Drive. Token dan ID file Drive tidak pernah sampai ke penonton.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	rec, err := s.Store.RecordingByID(r.Context(), id)
	if err == nil && rec.Status != store.StatusReady {
		err = store.ErrNotFound
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	setHeaders := func() {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "no-store")
	}
	if r.Method == http.MethodHead {
		setHeaders()
		w.Header().Set("Content-Length", strconv.FormatInt(rec.FileSize, 10))
		return
	}

	rng := r.Header.Get("Range")
	if !singleRange.MatchString(rng) {
		rng = ""
	}
	res, err := s.Drive.Open(r.Context(), rec.GDriveFileID, rng)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if errors.Is(err, drive.ErrNotFound) {
			slog.Warn("file rekaman hilang di Drive", "recording", rec.ID)
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		s.failDrive(w, r, driveError{err})
		return
	}
	defer res.Body.Close()
	setHeaders()
	if v := res.Header.Get("Content-Range"); v != "" {
		w.Header().Set("Content-Range", v)
	}
	if res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		w.WriteHeader(res.StatusCode)
		return
	}
	if v := res.Header.Get("Content-Length"); v != "" {
		w.Header().Set("Content-Length", v)
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body) // gagal di tengah: koneksi terputus dan pemutar meminta lagi
}

// WithWeb menyajikan file dashboard di samping API, untuk pengembangan tanpa Caddy.
func WithWeb(api http.Handler, dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; media-src 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		files.ServeHTTP(w, r)
	})
}
