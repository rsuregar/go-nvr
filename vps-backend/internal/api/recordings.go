package api

import (
	"errors"
	"fmt"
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
		ID        int64  `json:"id"`
		Slug      string `json:"slug"`
		Name      string `json:"name"`
		Timezone  string `json:"timezone"`
		CanManage bool   `json:"can_manage"`
	}
	g := current(r).grants
	out := []item{}
	for _, v := range list {
		if g.Sees(v.ID) {
			out = append(out, item{v.ID, v.Slug, v.Name, v.Timezone, g.Manage(v.ID)})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// seenWorkspace memuat gedung di URL. Gedung yang tidak boleh dilihat dibalas seperti tidak ada.
func (s *Server) seenWorkspace(r *http.Request) (store.Workspace, error) {
	id, err := pathID(r)
	if err != nil {
		return store.Workspace{}, err
	}
	if !current(r).grants.Sees(id) {
		return store.Workspace{}, store.ErrNotFound
	}
	return s.Store.WorkspaceByID(r.Context(), id)
}

// viewableCamera: kamera tanpa izin dibalas seperti tidak ada (404, bukan 403).
func (s *Server) viewableCamera(r *http.Request, id int64) (store.Camera, error) {
	cam, err := s.Store.CameraByID(r.Context(), id)
	if err == nil && !current(r).grants.View(cam.WorkspaceID, cam.ID) {
		return store.Camera{}, store.ErrNotFound
	}
	return cam, err
}

func (s *Server) cameras(w http.ResponseWriter, r *http.Request) {
	ws, err := s.seenWorkspace(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	list, err := s.Store.CamerasByWorkspace(r.Context(), ws.ID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID          int64  `json:"id"`
		Code        string `json:"code"`
		Name        string `json:"name"`
		IsActive    bool   `json:"is_active"`
		CanDownload bool   `json:"can_download"`
		RTSPURL     string `json:"rtsp_url,omitempty"` // hanya untuk pengelola
		RTSPSubURL  string `json:"rtsp_sub_url,omitempty"`
	}
	g := current(r).grants
	out := []item{}
	for _, v := range list {
		if !g.View(ws.ID, v.ID) {
			continue
		}
		it := item{ID: v.ID, Code: v.Code, Name: v.Name, IsActive: v.IsActive, CanDownload: g.Download(ws.ID, v.ID)}
		if g.Manage(ws.ID) {
			it.RTSPURL, it.RTSPSubURL = v.RTSPURL, v.RTSPSubURL
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) recordings(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		_, err = s.viewableCamera(r, id)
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

// viewableRecording memuat rekaman siap dari kamera yang boleh dilihat.
func (s *Server) viewableRecording(r *http.Request) (store.Recording, store.Camera, error) {
	id, err := pathID(r)
	if err != nil {
		return store.Recording{}, store.Camera{}, err
	}
	rec, err := s.Store.RecordingByID(r.Context(), id)
	if err == nil && rec.Status != store.StatusReady {
		err = store.ErrNotFound
	}
	if err != nil {
		return rec, store.Camera{}, err
	}
	cam, err := s.viewableCamera(r, rec.CameraID)
	return rec, cam, err
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	rec, _, err := s.viewableRecording(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.send(w, r, rec, "")
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	rec, cam, err := s.viewableRecording(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !current(r).grants.Download(cam.WorkspaceID, cam.ID) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), cam.WorkspaceID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	zone, err := time.LoadLocation(ws.Timezone)
	if err != nil {
		zone = time.UTC
	}
	// Kode kamera hanya a-z 0-9 -, jadi aman di dalam header.
	s.send(w, r, rec, fmt.Sprintf("%s-%s.mp4", cam.Code, rec.StartedAt.In(zone).Format("20060102-150405")))
}

// send meneruskan video dari Drive. Token dan ID file Drive tidak pernah sampai ke penonton.
func (s *Server) send(w http.ResponseWriter, r *http.Request, rec store.Recording, filename string) {
	setHeaders := func() {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "no-store")
		if filename != "" {
			w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
		}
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
