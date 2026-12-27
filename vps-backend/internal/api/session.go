package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	sessionCookie = "nvr_session"
	webSession    = 7 * 24 * time.Hour
	touchEvery    = time.Hour
	// hash tiruan (cost 12) agar email yang tidak dikenal memakan waktu yang sama
	dummyHash = "$2a$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW"
)

type userKey struct{}

func currentUser(r *http.Request) store.User { return r.Context().Value(userKey{}).(store.User) }

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	ip := clientIP(r)

	// Satu per satu: percobaan paralel tidak bisa melewati batas dan bcrypt tidak menghabiskan CPU.
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.emailLimit.Blocked(email) || s.ipLimit.Blocked(ip) {
		fail(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	u, err := s.Store.UserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		u.PasswordHash = dummyHash
	} else if err != nil {
		failErr(w, r, err)
		return
	}
	if !auth.CheckPassword(u.PasswordHash, in.Password) || u.ID == 0 {
		s.emailLimit.Fail(email)
		s.ipLimit.Fail(ip)
		fail(w, http.StatusUnauthorized, "invalid_login")
		return
	}

	token, hash := auth.NewToken()
	now := s.Now()
	if err := s.Store.CreateSession(r.Context(), u.ID, hash, "web", now, now.Add(webSession)); err != nil {
		failErr(w, r, err)
		return
	}
	s.setCookie(w, token, int(webSession.Seconds()))
	writeJSON(w, http.StatusOK, meJSON(u))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := requestToken(r); token != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(token)); err != nil {
			failErr(w, r, err)
			return
		}
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, meJSON(currentUser(r)))
}

func meJSON(u store.User) any {
	return struct {
		Name         string `json:"name"`
		Email        string `json:"email"`
		IsSuperAdmin bool   `json:"is_super_admin"`
	}{u.Name, u.Email, u.IsSuperAdmin}
}

// requireUser hanya meloloskan Super Admin sampai izin per gedung dibuat di Tahap 3.
func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := requestToken(r)
		if token == "" {
			fail(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		hash, now := auth.HashToken(token), s.Now()
		u, lastUsed, err := s.Store.SessionUser(r.Context(), hash, now)
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			failErr(w, r, err)
			return
		}
		if now.Sub(lastUsed) >= touchEvery {
			if err := s.Store.TouchSession(r.Context(), hash, now, now.Add(webSession)); err != nil {
				failErr(w, r, err)
				return
			}
			if _, err := r.Cookie(sessionCookie); err == nil {
				s.setCookie(w, token, int(webSession.Seconds()))
			}
		}
		if !u.IsSuperAdmin {
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	}
}

func (s *Server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteStrictMode})
}

func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

func requestToken(r *http.Request) string {
	if t := bearer(r); t != "" {
		return t
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

// clientIP memercayai X-Forwarded-For hanya dari Caddy di mesin yang sama,
// dan hanya elemen terakhir, yaitu yang ditulis Caddy sendiri.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff[len(xff)-1], ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return host
}
