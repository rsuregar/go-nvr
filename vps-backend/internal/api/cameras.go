package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	maxRTSPURL     = 512
	maxBulkCameras = 500
	// Heartbeat datang tiap 60 detik: tiga kali terlewat berarti tidak merekam.
	recordingFresh = 3 * time.Minute
)

// validRTSP tidak memakai url.Parse: kode kamera boleh berisi '@' dan '/'.
// Alamat loopback, unspecified, link-local, dan localhost ditolak untuk mencegah SSRF.
func validRTSP(u string) bool {
	return validRTSPAddr(u, false)
}

func validRTSPAddr(u string, allowLoopback bool) bool {
	rest, ok := strings.CutPrefix(u, "rtsp://")
	if !ok || len(u) > maxRTSPURL || strings.ContainsFunc(u, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	hostport := rest[strings.LastIndex(rest, "@")+1:]
	if i := strings.IndexAny(hostport, "/?#"); i >= 0 {
		hostport = hostport[:i]
	}
	if hostport == "" {
		return false
	}
	host := hostport
	if strings.HasPrefix(hostport, "[") {
		if strings.HasSuffix(hostport, "]") {
			host = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
		} else {
			var port string
			var err error
			host, port, err = net.SplitHostPort(hostport)
			if err != nil || !validPort(port) {
				return false
			}
		}
	} else if strings.Contains(hostport, ":") {
		var port string
		var err error
		host, port, err = net.SplitHostPort(hostport)
		if err != nil || !validPort(port) {
			return false
		}
	}
	if host == "" {
		return false
	}
	lower := strings.TrimSuffix(strings.ToLower(host), ".")
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if (addr.IsLoopback() && !allowLoopback) || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
			return false
		}
	}
	return true
}

func validPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535
}

// viewableCamera: kamera tanpa izin dibalas seperti tidak ada (404, bukan 403).
func (s *Server) viewableCamera(r *http.Request, id int64) (store.Camera, error) {
	cam, err := s.Store.CameraByID(r.Context(), id)
	if err == nil && !current(r).grants.View(cam.WorkspaceID, cam.ID) {
		return store.Camera{}, store.ErrNotFound
	}
	return cam, err
}

// managedCamera memuat kamera di URL; false berarti balasan sudah dikirim.
func (s *Server) managedCamera(w http.ResponseWriter, r *http.Request) (store.Camera, bool) {
	id, err := pathID(r)
	var cam store.Camera
	if err == nil {
		cam, err = s.viewableCamera(r, id)
	}
	if err != nil {
		failErr(w, r, err)
		return cam, false
	}
	if !current(r).grants.Manage(cam.WorkspaceID) {
		fail(w, http.StatusForbidden, "forbidden")
		return cam, false
	}
	return cam, true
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
		ID              int64      `json:"id"`
		Code            string     `json:"code"`
		Name            string     `json:"name"`
		IsActive        bool       `json:"is_active"`
		CanDownload     bool       `json:"can_download"`
		Recording       bool       `json:"recording,omitempty"`
		LastRecordingAt *time.Time `json:"last_recording_at,omitempty"`
		MainCodec       string     `json:"main_codec,omitempty"`
		SubCodec        string     `json:"sub_codec,omitempty"`
		// hanya untuk pengelola
		RTSPURL    string `json:"rtsp_url,omitempty"`
		RTSPSubURL string `json:"rtsp_sub_url,omitempty"`
		LastError  string `json:"last_error,omitempty"`
	}
	g, now := current(r).grants, s.Now()
	out := []item{}
	for _, v := range list {
		if !g.View(ws.ID, v.ID) {
			continue
		}
		it := item{ID: v.ID, Code: v.Code, Name: v.Name, IsActive: v.IsActive, CanDownload: g.Download(ws.ID, v.ID),
			MainCodec: v.MainCodec, SubCodec: v.SubCodec}
		if !v.LastRecordingAt.IsZero() {
			it.LastRecordingAt = &v.LastRecordingAt
			it.Recording = now.Sub(v.LastRecordingAt) <= recordingFresh
		}
		if g.Manage(ws.ID) {
			it.RTSPURL, it.RTSPSubURL, it.LastError = v.RTSPURL, v.RTSPSubURL, v.LastError
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

type cameraInput struct {
	Name     *string `json:"name"`
	RTSPURL  *string `json:"rtsp_url"`
	SubURL   *string `json:"rtsp_sub_url"`
	IsActive *bool   `json:"is_active"`
}

// apply menyalin masukan yang sah ke c; hasil bukan kosong adalah jenis kesalahannya.
func (in cameraInput) apply(c *store.Camera, allowLoopback bool) string {
	if in.Name != nil {
		if c.Name = strings.TrimSpace(*in.Name); !validName(c.Name) {
			return "invalid_name"
		}
	}
	if in.RTSPURL != nil {
		if c.RTSPURL = *in.RTSPURL; !validRTSPAddr(c.RTSPURL, allowLoopback) {
			return "invalid_rtsp_url"
		}
	}
	if in.SubURL != nil {
		if c.RTSPSubURL = *in.SubURL; c.RTSPSubURL != "" && !validRTSPAddr(c.RTSPSubURL, allowLoopback) {
			return "invalid_rtsp_url"
		}
	}
	if in.IsActive != nil {
		c.IsActive = *in.IsActive
	}
	return ""
}

func (s *Server) createCamera(w http.ResponseWriter, r *http.Request) {
	ws, err := s.seenWorkspace(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !current(r).grants.Manage(ws.ID) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	var in struct {
		cameraInput
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !code.MatchString(in.Code) {
		fail(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if in.Name == nil || in.RTSPURL == nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cam := store.Camera{WorkspaceID: ws.ID, Code: in.Code, IsActive: true}
	in.IsActive = nil // kamera baru selalu aktif
	if kind := in.apply(&cam, s.Cfg.AllowLoopbackRTSP); kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	id, err := s.Store.CreateCamera(r.Context(), cam)
	if err != nil {
		failDuplicate(w, r, err, "code_taken")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) updateCamera(w http.ResponseWriter, r *http.Request) {
	cam, ok := s.managedCamera(w, r)
	if !ok {
		return
	}
	var in cameraInput
	if !readJSON(w, r, &in) {
		return
	}
	if kind := in.apply(&cam, s.Cfg.AllowLoopbackRTSP); kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	if err := s.Store.UpdateCamera(r.Context(), cam); err != nil {
		failErr(w, r, err)
		return
	}
	if !cam.IsActive {
		s.kickViewers()
	}
	w.WriteHeader(http.StatusNoContent)
}

// stbEmpty hanya benar bila pasti STB tidak memegang rekaman yang belum terunggah: belum pernah
// melapor, atau sedang hidup dengan antrean kosong. STB yang diam tetap merekam dari config tersimpan.
func (s *Server) stbEmpty(ctx context.Context, workspaceID int64) (bool, error) {
	n, err := s.Store.Node(ctx, workspaceID)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	return err == nil && s.Now().Sub(n.LastSeenAt) <= nodeOnline && n.Data.Queue == 0, err
}

// deleteCamera tidak pernah membuang rekaman: kamera yang masih punya rekaman, di Drive atau
// mungkin di STB, hanya dinonaktifkan. Unggahan dari kamera nonaktif tetap diterima.
func (s *Server) deleteCamera(w http.ResponseWriter, r *http.Request) {
	cam, ok := s.managedCamera(w, r)
	if !ok {
		return
	}
	empty, err := s.stbEmpty(r.Context(), cam.WorkspaceID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	keep := time.Duration(s.Cfg.RetentionDays) * 24 * time.Hour
	err = store.ErrInUse
	if empty && (cam.LastRecordingAt.IsZero() || s.Now().Sub(cam.LastRecordingAt) > keep) {
		err = s.Store.DeleteCamera(r.Context(), cam.ID)
	}
	switch {
	case errors.Is(err, store.ErrInUse):
		cam.IsActive = false
		if err := s.Store.UpdateCamera(r.Context(), cam); err != nil {
			failErr(w, r, err)
			return
		}
		s.kickViewers()
		writeJSON(w, http.StatusOK, map[string]bool{"deactivated": true})
	case err != nil:
		failErr(w, r, err)
	default:
		s.kickViewers()
		w.WriteHeader(http.StatusNoContent)
	}
}

// setCamerasActive menjeda atau mengaktifkan kamera sekaligus menurut gedung, kelompok,
// daftar kamera pilihan, atau seluruh gedung (khusus Super Admin).
func (s *Server) setCamerasActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IsActive    *bool   `json:"is_active"`
		WorkspaceID *int64  `json:"workspace_id"`
		GroupID     *int64  `json:"group_id"`
		CameraIDs   []int64 `json:"camera_ids"`
		All         bool    `json:"all"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	targets := 0
	if in.All {
		targets++
	}
	if in.WorkspaceID != nil {
		targets++
	}
	if in.GroupID != nil {
		targets++
	}
	if in.CameraIDs != nil {
		targets++
	}
	if targets != 1 {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}

	ctx, g := r.Context(), current(r).grants
	var apply func() (int64, error)
	switch {
	case in.All:
		if !g.Super {
			fail(w, http.StatusForbidden, "forbidden")
			return
		}
		apply = func() (int64, error) {
			return s.Store.SetAllCamerasActive(ctx, *in.IsActive)
		}
	case in.WorkspaceID != nil:
		ws, err := s.Store.WorkspaceByID(ctx, *in.WorkspaceID)
		if err == nil && !g.Sees(ws.ID) {
			err = store.ErrNotFound
		}
		if err != nil {
			failErr(w, r, err)
			return
		}
		if !g.Manage(ws.ID) {
			fail(w, http.StatusForbidden, "forbidden")
			return
		}
		apply = func() (int64, error) {
			return s.Store.SetWorkspaceCamerasActive(ctx, ws.ID, *in.IsActive)
		}
	case in.GroupID != nil:
		members, err := s.Store.GroupCameras(ctx, *in.GroupID)
		if err != nil {
			failErr(w, r, err)
			return
		}
		ids := make([]int64, 0, len(members))
		if !g.Super {
			seenAny := false
			for _, m := range members {
				if g.View(m.WorkspaceID, m.ID) {
					seenAny = true
				}
			}
			if len(members) > 0 && !seenAny {
				fail(w, http.StatusNotFound, "not_found")
				return
			}
			if len(members) == 0 {
				fail(w, http.StatusForbidden, "forbidden")
				return
			}
			for _, m := range members {
				if !g.Manage(m.WorkspaceID) {
					fail(w, http.StatusForbidden, "forbidden")
					return
				}
			}
		}
		for _, m := range members {
			ids = append(ids, m.ID)
		}
		apply = func() (int64, error) {
			return s.Store.SetCamerasActive(ctx, ids, *in.IsActive)
		}
	default:
		if len(in.CameraIDs) == 0 || len(in.CameraIDs) > maxBulkCameras {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		ids := slices.Clone(in.CameraIDs)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		owners, err := s.Store.CameraWorkspaces(ctx, ids)
		if err != nil {
			failErr(w, r, err)
			return
		}
		for _, id := range ids {
			wsID, ok := owners[id]
			if !ok || !g.View(wsID, id) {
				fail(w, http.StatusNotFound, "not_found")
				return
			}
			if !g.Manage(wsID) {
				fail(w, http.StatusForbidden, "forbidden")
				return
			}
		}
		apply = func() (int64, error) {
			return s.Store.SetCamerasActive(ctx, ids, *in.IsActive)
		}
	}

	if in.IsActive == nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	updated, err := apply()
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !*in.IsActive && updated > 0 {
		s.kickViewers()
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated, "is_active": *in.IsActive})
}
