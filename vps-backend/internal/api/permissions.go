package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

// permissionTarget adalah satu izin: seluruh gedung, atau satu kamera di dalamnya.
type permissionTarget struct{ workspace, camera int64 }

// managedTarget memastikan tepat satu sasaran diberikan dan pemanggil boleh mengurusnya.
// false berarti balasan sudah dikirim.
func (s *Server) managedTarget(w http.ResponseWriter, r *http.Request, workspace, camera int64) (permissionTarget, bool) {
	t := permissionTarget{workspace, camera}
	if (workspace > 0) == (camera > 0) {
		fail(w, http.StatusBadRequest, "invalid_request")
		return t, false
	}
	var err error
	if camera > 0 {
		var cam store.Camera
		cam, err = s.Store.CameraByID(r.Context(), camera)
		t.workspace = cam.WorkspaceID
	}
	g := current(r).grants
	if err == nil && !g.Sees(t.workspace) {
		err = store.ErrNotFound
	}
	if err == nil {
		_, err = s.Store.WorkspaceByID(r.Context(), t.workspace)
	}
	if err != nil {
		failErr(w, r, err)
		return t, false
	}
	if !g.Manage(t.workspace) {
		fail(w, http.StatusForbidden, "forbidden")
		return t, false
	}
	return t, true
}

// adminRow berarti user itu admin gedung tersebut; hanya Super Admin yang boleh mengubahnya.
func (s *Server) adminRow(r *http.Request, user int64, t permissionTarget) (bool, error) {
	if t.camera > 0 {
		return false, nil
	}
	g, err := s.Store.Grants(r.Context(), user)
	return g.Buildings[t.workspace].Admin, err
}

func (s *Server) permissions(w http.ResponseWriter, r *http.Request) {
	g := current(r).grants
	if !g.Admin() {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	list, err := s.Store.Permissions(r.Context())
	if err != nil {
		failErr(w, r, err)
		return
	}
	out := []store.Permission{}
	for _, p := range list {
		if g.Manage(p.WorkspaceID) {
			out = append(out, p)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) setPermission(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		WorkspaceID int64  `json:"workspace_id"`
		CameraID    int64  `json:"camera_id"`
		Role        string `json:"role"`
		CanDownload bool   `json:"can_download"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	t, ok := s.managedTarget(w, r, in.WorkspaceID, in.CameraID)
	if !ok {
		return
	}
	if t.camera == 0 && in.Role != "admin" && in.Role != "viewer" {
		fail(w, http.StatusBadRequest, "invalid_role")
		return
	}
	root := current(r).grants.Root()
	if t.camera == 0 && in.Role == "admin" && !root {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	// Email dicari setelah hak diperiksa, agar tidak bisa dipakai menebak siapa yang terdaftar.
	u, err := s.Store.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(in.Email)))
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "user_not_found")
		return
	}
	var admin bool
	if err == nil {
		admin, err = s.adminRow(r, u.ID, t)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	if admin && !root {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	if t.camera > 0 {
		err = s.Store.SetCameraPermission(r.Context(), u.ID, t.camera, in.CanDownload)
	} else {
		err = s.Store.SetWorkspacePermission(r.Context(), u.ID, t.workspace, in.Role, in.CanDownload)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deletePermission(w http.ResponseWriter, r *http.Request) {
	number := func(name string) int64 {
		n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
		return n
	}
	t, ok := s.managedTarget(w, r, number("workspace_id"), number("camera_id"))
	if !ok {
		return
	}
	user := number("user_id")
	admin, err := s.adminRow(r, user, t)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if admin && !current(r).grants.Root() {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	if t.camera > 0 {
		err = s.Store.DeleteCameraPermission(r.Context(), user, t.camera)
	} else {
		err = s.Store.DeleteWorkspacePermission(r.Context(), user, t.workspace)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}
