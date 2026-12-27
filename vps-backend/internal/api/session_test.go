package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
)

func TestLogin(t *testing.T) {
	e := newEnv(t)
	c := e.session()
	if c.Name != "nvr_session" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 604800 {
		t.Errorf("cookie: %+v", c)
	}
	e.want(e.do("GET", "/api/me", nil), 401, `{"error":"unauthenticated"}`)
	e.want(e.do("GET", "/api/me", nil, cookie(c)), 200, `{"name":"Nama","email":"admin@contoh.id","is_super_admin":true,"can_manage":true}`)
	e.want(e.do("GET", "/api/me", nil, header("Authorization", "Bearer "+c.Value)), 200, "")

	e.want(e.login(adminEmail, "salah-sekali"), 401, `{"error":"invalid_login"}`)
	e.want(e.login("siapa@contoh.id", password), 401, `{"error":"invalid_login"}`)

	r := e.do("POST", "/api/auth/login", nil, header("Content-Type", "text/plain"))
	e.want(r, 415, "")

	e.want(e.do("POST", "/api/auth/logout", nil, cookie(c)), 204, "")
	e.want(e.do("GET", "/api/me", nil, cookie(c)), 401, "")
}

func TestLoginRemembersDevice(t *testing.T) {
	e := newEnv(t)
	e.addUser("biasa@contoh.id", false)
	w := e.login("biasa@contoh.id", password, header("User-Agent", "Peramban "+strings.Repeat("x", 300)))
	e.want(w, 200, "")
	c := w.Result().Cookies()[0]
	e.want(e.do("GET", "/api/me", nil, cookie(c)), 200, `{"name":"Nama","email":"biasa@contoh.id","is_super_admin":false,"can_manage":false}`)
	_, s, err := e.srv.Store.SessionUser(ctx, auth.HashToken(c.Value), e.now)
	must(t, err)
	if s.Kind != "web" || len(s.DeviceName) != 120 || !strings.HasPrefix(s.DeviceName, "Peramban x") {
		t.Errorf("sesi: %+v", s)
	}
}

func TestLoginRejectsHugeBody(t *testing.T) {
	e := newEnv(t)
	e.want(e.login(strings.Repeat("a", 70<<10), password), 400, "")
}

func TestLoginLimitPerEmail(t *testing.T) {
	e := newEnv(t)
	for i := range 5 {
		// huruf besar/kecil dan spasi tidak boleh menjadi jalan memutar
		e.want(e.login([]string{adminEmail, " ADMIN@contoh.id "}[i%2], "salah-sekali"), 401, "")
	}
	e.want(e.login(adminEmail, password), 429, `{"error":"too_many_attempts"}`)
	e.now = e.now.Add(15 * time.Minute)
	e.want(e.login(adminEmail, password), 200, "")
}

func TestLoginLimitPerIP(t *testing.T) {
	e := newEnv(t)
	// elemen terakhir ditulis Caddy; sisanya bisa dipalsukan klien
	from := func(fake int, ip string) opt {
		return header("X-Forwarded-For", fmt.Sprintf("10.9.9.%d, %s", fake, ip))
	}
	for i := range 20 {
		e.want(e.login(fmt.Sprintf("u%d@contoh.id", i), "salah-sekali", from(i, "198.51.100.7")), 401, "")
	}
	e.want(e.login(adminEmail, password, from(99, "198.51.100.7")), 429, "")
	e.want(e.login(adminEmail, password, from(99, "198.51.100.8")), 200, "")
}

// Orang lain yang salah menebak sandi tidak boleh mengunci pemilik akun di luar.
func TestLoginLimitDoesNotLockOwnerOut(t *testing.T) {
	e := newEnv(t)
	attacker, owner := header("X-Forwarded-For", "198.51.100.7"), header("X-Forwarded-For", "203.0.113.9")
	for range 5 {
		e.want(e.login(adminEmail, "salah-sekali", attacker), 401, "")
	}
	e.want(e.login(adminEmail, password, attacker), 429, "")
	e.want(e.login(adminEmail, password, owner), 200, "")
}

// Tebakan yang disebar ke banyak alamat tetap berbatas.
func TestLoginLimitAcrossAddresses(t *testing.T) {
	e := newEnv(t)
	for i := range 50 {
		e.want(e.login(adminEmail, "salah-sekali", header("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i/5))), 401, "")
	}
	e.want(e.login(adminEmail, password, header("X-Forwarded-For", "203.0.113.9")), 429, "")
}

// Satu pelanggan IPv6 memegang satu /64 penuh: berganti alamat di dalamnya bukan orang baru.
func TestLoginLimitPerIPv6Network(t *testing.T) {
	e := newEnv(t)
	for i := range 20 {
		e.want(e.login(fmt.Sprintf("u%d@contoh.id", i), "salah-sekali", header("X-Forwarded-For", fmt.Sprintf("2001:db8:1:2::%x", i+1))), 401, "")
	}
	e.want(e.login(adminEmail, password, header("X-Forwarded-For", "2001:db8:1:2:ffff::1")), 429, "")
	e.want(e.login(adminEmail, password, header("X-Forwarded-For", "2001:db8:1:3::1")), 200, "")
}

func TestSessionSlides(t *testing.T) {
	e := newEnv(t)
	c := e.session()
	day := 24 * time.Hour
	for range 2 {
		e.now = e.now.Add(6 * day)
		e.want(e.do("GET", "/api/me", nil, cookie(c)), 200, "")
	}
	e.now = e.now.Add(7*day + time.Second)
	e.want(e.do("GET", "/api/me", nil, cookie(c)), 401, "")
}
