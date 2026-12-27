package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const newPassword = "kata-sandi-baru-1"

// link membuat akun tanpa kata sandi beserta link-nya, seperti perintah "invite".
func (e *env) link(email string, life time.Duration) (string, int64) {
	e.t.Helper()
	id, err := e.srv.Store.CreateUser(ctx, store.User{Name: "Pemilik", Email: email, PasswordHash: "!", IsSuperAdmin: true})
	must(e.t, err)
	token, hash := auth.NewToken()
	must(e.t, e.srv.Store.SetPasswordLink(ctx, id, hash, e.now.Add(life)))
	return token, id
}

func (e *env) setPassword(token, password string) (int, string) {
	e.t.Helper()
	w := e.do("POST", "/api/auth/password-link", map[string]string{"token": token, "password": password})
	return w.Code, strings.TrimSpace(w.Body.String())
}

func TestPasswordLink(t *testing.T) {
	e := newEnv(t)
	token, _ := e.link("pemilik@contoh.id", time.Hour)

	if code, _ := e.setPassword("salah", newPassword); code != 404 {
		t.Errorf("token salah: %d", code)
	}
	if code, body := e.setPassword(token, "pendek"); code != 400 || !strings.Contains(body, "invalid_password") {
		t.Errorf("sandi pendek: %d %s", code, body)
	}
	e.want(e.login("pemilik@contoh.id", newPassword), 401, "") // belum dibuat

	// Sandi yang ditolak tidak menghanguskan link.
	if code, body := e.setPassword(token, newPassword); code != 204 {
		t.Fatalf("buat sandi: %d %s", code, body)
	}
	e.want(e.login("pemilik@contoh.id", newPassword), 200, "")

	// Sekali pakai.
	if code, _ := e.setPassword(token, newPassword+"x"); code != 404 {
		t.Errorf("dipakai dua kali: %d", code)
	}
}

func TestPasswordLinkExpiresAndIsReplaced(t *testing.T) {
	e := newEnv(t)
	token, id := e.link("pemilik@contoh.id", time.Hour)
	other, hash := auth.NewToken()
	must(t, e.srv.Store.SetPasswordLink(ctx, id, hash, e.now.Add(time.Hour)))

	if code, _ := e.setPassword(token, newPassword); code != 404 {
		t.Errorf("link lama masih berlaku: %d", code)
	}
	e.now = e.now.Add(time.Hour + time.Second)
	if code, _ := e.setPassword(other, newPassword); code != 404 {
		t.Errorf("link kedaluwarsa masih berlaku: %d", code)
	}
}

// Link juga dipakai saat lupa sandi: perangkat yang sudah masuk diputus.
func TestPasswordLinkEndsSessions(t *testing.T) {
	e := newEnv(t)
	session := e.session()
	u, err := e.srv.Store.UserByEmail(ctx, adminEmail)
	must(t, err)
	token, hash := auth.NewToken()
	must(t, e.srv.Store.SetPasswordLink(ctx, u.ID, hash, e.now.Add(time.Hour)))

	if code, body := e.setPassword(token, newPassword); code != 204 {
		t.Fatalf("buat sandi: %d %s", code, body)
	}
	e.want(e.do("GET", "/api/me", nil, cookie(session)), 401, "")
	e.want(e.login(adminEmail, password), 401, "")
}

func TestPasswordLinkDisabledUser(t *testing.T) {
	e := newEnv(t)
	token, id := e.link("pemilik@contoh.id", time.Hour)
	u, err := e.srv.Store.UserByID(ctx, id)
	must(t, err)
	u.Disabled = true
	must(t, e.srv.Store.UpdateUser(ctx, u, e.now))

	if code, _ := e.setPassword(token, newPassword); code != 404 {
		t.Errorf("akun nonaktif: %d", code)
	}
}

// Sandi yang diganti atau akun yang dinonaktifkan menghanguskan link yang belum dipakai.
func TestPasswordLinkDiesWhenAccountChanges(t *testing.T) {
	e := newEnv(t)
	session := e.session()
	for i, change := range []map[string]any{{"password": "diganti-admin-1"}, {"disabled": true}} {
		token, id := e.link(fmt.Sprintf("orang%d@contoh.id", i), time.Hour)
		user := fmt.Sprintf("/api/users/%d", id)
		e.want(e.do("PATCH", user, change, cookie(session)), 204, "")
		e.want(e.do("PATCH", user, map[string]any{"disabled": false}, cookie(session)), 204, "")
		if code, _ := e.setPassword(token, newPassword); code != 404 {
			t.Errorf("%v: link masih berlaku: %d", change, code)
		}
	}
}
