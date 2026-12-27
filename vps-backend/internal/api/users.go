package api

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const maxUserName, maxEmail = 120, 191

// userInput: kolom yang tidak dikirim tidak diubah.
type userInput struct {
	Name         *string `json:"name"`
	Email        *string `json:"email"`
	Password     *string `json:"password"`
	IsSuperAdmin *bool   `json:"is_super_admin"`
	Disabled     *bool   `json:"disabled"`
}

// apply menyalin masukan yang sah ke u; hasil bukan kosong adalah jenis kesalahannya.
func (in userInput) apply(u *store.User) string {
	if in.Name != nil {
		if u.Name = strings.TrimSpace(*in.Name); u.Name == "" || utf8.RuneCountInString(u.Name) > maxUserName {
			return "invalid_name"
		}
	}
	if in.Email != nil {
		u.Email = strings.ToLower(strings.TrimSpace(*in.Email))
		if a, err := mail.ParseAddress(u.Email); err != nil || a.Address != u.Email || len(u.Email) > maxEmail {
			return "invalid_email"
		}
	}
	if in.Password != nil {
		hash, err := auth.HashPassword(*in.Password)
		if err != nil {
			return "invalid_password"
		}
		u.PasswordHash = hash
	}
	if in.IsSuperAdmin != nil {
		u.IsSuperAdmin = *in.IsSuperAdmin
	}
	if in.Disabled != nil {
		u.Disabled = *in.Disabled
	}
	return ""
}

// UserFields memeriksa nama dan email dengan aturan halaman Akun; nil berarti tidak diisi.
func UserFields(u *store.User, name, email *string) (kind string) {
	return userInput{Name: name, Email: email}.apply(u)
}

func (s *Server) userInPath(r *http.Request) (store.User, error) {
	id, err := pathID(r)
	if err != nil {
		return store.User{}, err
	}
	return s.Store.UserByID(r.Context(), id)
}

// failDuplicate memetakan nilai unik yang bentrok ke 409 dengan jenis yang jelas.
func failDuplicate(w http.ResponseWriter, r *http.Request, err error, kind string) {
	if errors.Is(err, store.ErrDuplicate) {
		fail(w, http.StatusConflict, kind)
		return
	}
	failErr(w, r, err)
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Users(r.Context())
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Email        string `json:"email"`
		IsSuperAdmin bool   `json:"is_super_admin"`
		Disabled     bool   `json:"disabled"`
	}
	out := make([]item, len(list))
	for i, v := range list {
		out[i] = item{v.ID, v.Name, v.Email, v.IsSuperAdmin, v.Disabled}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name == nil || in.Email == nil || in.Password == nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var u store.User
	in.Disabled = nil // user baru selalu aktif
	if kind := in.apply(&u); kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	id, err := s.Store.CreateUser(r.Context(), u)
	if err != nil {
		failDuplicate(w, r, err, "email_taken")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.userInPath(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	var in userInput
	if !readJSON(w, r, &in) {
		return
	}
	c, wasDisabled := current(r), u.Disabled
	if kind := in.apply(&u); kind != "" {
		fail(w, http.StatusBadRequest, kind)
		return
	}
	self := u.ID == c.user.ID
	if self && (u.Disabled || !u.IsSuperAdmin) {
		fail(w, http.StatusConflict, "not_yourself")
		return
	}
	if err := s.Store.UpdateUser(r.Context(), u, s.Now()); err != nil {
		failDuplicate(w, r, err, "email_taken")
		return
	}
	defer s.kickViewers() // setelah sesinya dicabut di bawah
	// Ganti password atau nonaktif memutus perangkat lain; sesi yang sedang dipakai tetap.
	// Link "buat kata sandi" yang belum dipakai ikut hangus.
	if in.Password != nil || (u.Disabled && !wasDisabled) {
		if err := s.Store.DeletePasswordLink(r.Context(), u.ID); err != nil {
			failErr(w, r, err)
			return
		}
		var keep int64
		if self {
			keep = c.session.ID
		}
		s.pairs.forget(u.ID)
		if err := s.Store.DeleteUserSessions(r.Context(), u.ID, keep); err != nil {
			failErr(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.userInPath(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if u.ID == current(r).user.ID {
		fail(w, http.StatusConflict, "not_yourself")
		return
	}
	if err := s.Store.DeleteUser(r.Context(), u.ID); err != nil {
		failErr(w, r, err)
		return
	}
	s.pairs.forget(u.ID)
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}
