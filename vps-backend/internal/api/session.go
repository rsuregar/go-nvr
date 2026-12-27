package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/access"
	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	sessionCookie = "nvr_session"
	touchEvery    = time.Hour
	maxDeviceName = 120
	// hash tiruan (cost 12) agar email yang tidak dikenal memakan waktu yang sama
	dummyHash = "$2a$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW"
)

// sessionLife adalah masa berlaku sejak sesi terakhir dipakai (PRD 6.1).
var sessionLife = map[string]time.Duration{"web": 7 * 24 * time.Hour, "mobile": 90 * 24 * time.Hour, "tv": 90 * 24 * time.Hour}

// caller adalah siapa yang meminta, dimuat ulang pada setiap permintaan agar pencabutan izin langsung berlaku.
type caller struct {
	user    store.User
	session store.Session
	grants  access.Grants
}

type callerKey struct{}

func current(r *http.Request) caller { return r.Context().Value(callerKey{}).(caller) }

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email, Password, Client string
		DeviceName              string `json:"device_name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	// Web memakai cookie. Aplikasi HP menerima token. TV dipasang lewat kode, bukan sandi.
	kind, device := "web", r.UserAgent()
	switch in.Client {
	case "", "web":
	case "mobile":
		kind, device = "mobile", strings.TrimSpace(in.DeviceName)
	default:
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	ip := limitKey(clientIP(r))
	account := email + "|" + ip

	// Satu per satu: percobaan paralel tidak bisa melewati batas dan bcrypt tidak menghabiskan CPU.
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.accountLimit.Blocked(account) || s.emailLimit.Blocked(email) || s.ipLimit.Blocked(ip) {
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
		s.accountLimit.Fail(account)
		s.emailLimit.Fail(email)
		s.ipLimit.Fail(ip)
		fail(w, http.StatusUnauthorized, "invalid_login")
		return
	}

	token, hash := auth.NewToken()
	now, life := s.Now(), sessionLife[kind]
	grants, err := s.grants(r.Context(), u, kind)
	if err == nil {
		err = s.Store.CreateSession(r.Context(), u.ID, hash, kind, clip(device, maxDeviceName), now, now.Add(life))
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	if kind == "mobile" {
		writeJSON(w, http.StatusOK, map[string]string{"token": token})
		return
	}
	s.setCookie(w, token, int(life.Seconds()))
	writeJSON(w, http.StatusOK, meJSON(u, grants, s.Cfg.DriveOff))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := requestToken(r); token != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(token)); err != nil {
			failErr(w, r, err)
			return
		}
		s.kickViewers()
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c := current(r)
	writeJSON(w, http.StatusOK, meJSON(c.user, c.grants, s.Cfg.DriveOff))
}

func meJSON(u store.User, g access.Grants, storageOff bool) any {
	return struct {
		Name         string `json:"name"`
		Email        string `json:"email"`
		IsSuperAdmin bool   `json:"is_super_admin"`
		CanManage    bool   `json:"can_manage"`
		StorageOff   bool   `json:"storage_off,omitempty"` // Drive belum disambungkan
	}{u.Name, u.Email, u.IsSuperAdmin, g.Admin(), storageOff}
}

func (s *Server) grants(ctx context.Context, u store.User, kind string) (access.Grants, error) {
	g, err := s.Store.Grants(ctx, u.ID)
	g.Super, g.ReadOnly = u.IsSuperAdmin, kind == "tv"
	return g, err
}

// requireUser meloloskan user aktif; boleh atau tidaknya diputuskan tiap handler.
func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := requestToken(r)
		if token == "" {
			fail(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		hash, now := auth.HashToken(token), s.Now()
		u, session, err := s.Store.SessionUser(r.Context(), hash, now)
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			failErr(w, r, err)
			return
		}
		// Pemeriksaan live tidak memperpanjang sesi: balasannya dibuang Caddy, jadi cookie tidak ikut diperbarui.
		if r.URL.Path != liveAuthPath && now.Sub(session.LastUsedAt) >= touchEvery {
			life := sessionLife[session.Kind]
			if err := s.Store.TouchSession(r.Context(), hash, now, now.Add(life)); err != nil {
				failErr(w, r, err)
				return
			}
			if _, err := r.Cookie(sessionCookie); err == nil {
				s.setCookie(w, token, int(life.Seconds()))
			}
		}
		grants, err := s.grants(r.Context(), u, session.Kind)
		if err != nil {
			failErr(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller{u, session, grants})))
	}
}

// requireRoot: user, gedung, dan kunci STB hanya diurus Super Admin, di luar sesi TV.
func (s *Server) requireRoot(next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if !current(r).grants.Root() {
			fail(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	})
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

// limitKey adalah "satu alamat" bagi pembatas percobaan. Satu pelanggan IPv6 memegang satu /64
// penuh, jadi alamat di dalamnya dihitung sama.
func limitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Unmap().Is4() {
		return ip
	}
	prefix, _ := addr.Prefix(64) // panjang 64 selalu sah untuk IPv6
	return prefix.String()
}
