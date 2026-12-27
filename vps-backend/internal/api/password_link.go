package api

import (
	"net/http"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
)

// usePasswordLink: pemegang link sekali pakai membuat kata sandinya sendiri. Tanpa sesi.
func (s *Server) usePasswordLink(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	hash := auth.HashToken(in.Token)
	// Diperiksa dulu: token asal-asalan tidak boleh membuat server menghitung bcrypt.
	if _, err := s.Store.PasswordLinkUser(r.Context(), hash, s.Now()); err != nil {
		failErr(w, r, err)
		return
	}
	password, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid_password")
		return
	}
	if err := s.Store.UsePasswordLink(r.Context(), hash, s.Now(), password); err != nil {
		failErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
