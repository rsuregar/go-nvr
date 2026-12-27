package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

func (s *Server) myDevices(w http.ResponseWriter, r *http.Request) {
	s.listDevices(w, r, current(r).user.ID, current(r).session.ID)
}

func (s *Server) revokeMyDevice(w http.ResponseWriter, r *http.Request) {
	if current(r).grants.ReadOnly {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	s.revoke(w, r, current(r).user.ID, "id")
}

func (s *Server) userDevices(w http.ResponseWriter, r *http.Request) {
	u, err := s.userInPath(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.listDevices(w, r, u.ID, current(r).session.ID)
}

func (s *Server) revokeUserDevice(w http.ResponseWriter, r *http.Request) {
	u, err := s.userInPath(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.revoke(w, r, u.ID, "sid")
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, userID, currentSession int64) {
	list, err := s.Store.Sessions(r.Context(), userID, s.Now())
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID         int64     `json:"id"`
		Kind       string    `json:"kind"`
		DeviceName string    `json:"device_name"`
		LastUsedAt time.Time `json:"last_used_at"`
		Current    bool      `json:"current"`
	}
	out := make([]item, len(list))
	for i, v := range list {
		out[i] = item{v.ID, v.Kind, v.DeviceName, v.LastUsedAt, v.ID == currentSession}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request, userID int64, param string) {
	id, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil {
		err = store.ErrNotFound
	} else {
		err = s.Store.DeleteUserSession(r.Context(), userID, id)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}
