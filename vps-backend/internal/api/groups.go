package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

type groupInput struct {
	Name    *string `json:"name"`
	Cameras []int64 `json:"camera_ids"`
}

// clean merapikan masukan; hasil bukan kosong adalah jenis kesalahannya.
func (in *groupInput) clean() string {
	if in.Name != nil {
		if *in.Name = strings.TrimSpace(*in.Name); !validName(*in.Name) {
			return "invalid_name"
		}
	}
	slices.Sort(in.Cameras)
	in.Cameras = slices.Compact(in.Cameras)
	return ""
}

func failGroup(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNoCamera) {
		fail(w, http.StatusBadRequest, "invalid_camera")
		return
	}
	failDuplicate(w, r, err, "name_taken")
}

// groups: tiap orang hanya melihat isi kelompok yang memang boleh ia tonton.
func (s *Server) groups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Groups(r.Context())
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID      int64   `json:"id"`
		Name    string  `json:"name"`
		Cameras []int64 `json:"camera_ids"`
	}
	g := current(r).grants
	out := []item{}
	for _, v := range list {
		it := item{ID: v.ID, Name: v.Name, Cameras: []int64{}}
		for _, c := range v.Cameras {
			if g.View(c.WorkspaceID, c.ID) {
				it.Cameras = append(it.Cameras, c.ID)
			}
		}
		if len(it.Cameras) > 0 || g.Super {
			out = append(out, it)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var in groupInput
	if !readJSON(w, r, &in) {
		return
	}
	kind := in.clean()
	if in.Name == nil {
		kind = "invalid_name"
	}
	if kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	id, err := s.Store.CreateGroup(r.Context(), *in.Name, in.Cameras)
	if err != nil {
		failGroup(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	var in groupInput
	if !readJSON(w, r, &in) {
		return
	}
	if kind := in.clean(); kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	if err := s.Store.UpdateGroup(r.Context(), id, in.Name, in.Cameras); err != nil {
		failGroup(w, r, err)
		return
	}
	if in.Cameras != nil {
		s.kickViewers()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if err := s.Store.DeleteGroup(r.Context(), id); err != nil {
		failErr(w, r, err)
		return
	}
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}
