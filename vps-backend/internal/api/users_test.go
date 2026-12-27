package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func (e *env) loginCookie(email, pw string) opt {
	e.t.Helper()
	w := e.login(email, pw)
	if w.Code != 200 {
		e.t.Fatalf("login %s: %d %s", email, w.Code, w.Body)
	}
	return cookie(w.Result().Cookies()[0])
}

func TestUsers(t *testing.T) {
	e := newEnv(t)
	admin := cookie(e.session())
	user := func(name, email, pw string) map[string]any {
		return map[string]any{"name": name, "email": email, "password": pw}
	}

	e.want(e.do("POST", "/api/users", user("Budi", " Budi@Contoh.ID ", "kata-sandi-budi"), admin), 201, `{"id":2}`)
	budi := e.loginCookie("budi@contoh.id", "kata-sandi-budi")

	e.want(e.do("POST", "/api/users", user("Lain", "BUDI@contoh.id", "kata-sandi-lain"), admin), 409, `{"error":"email_taken"}`)
	for _, bad := range []struct {
		body map[string]any
		kind string
	}{
		{user("A", "a@contoh.id", "sebelas-h11"), "invalid_password"},
		{user("A", "a@contoh.id", strings.Repeat("x", 73)), "invalid_password"},
		{user("A", "bukan-email", "kata-sandi-ok1"), "invalid_email"},
		{user("A", "A <a@contoh.id>", "kata-sandi-ok1"), "invalid_email"},
		{user("A", strings.Repeat("a", 190)+"@contoh.id", "kata-sandi-ok1"), "invalid_email"},
		{user("  ", "a@contoh.id", "kata-sandi-ok1"), "invalid_name"},
		{user(strings.Repeat("n", 121), "a@contoh.id", "kata-sandi-ok1"), "invalid_name"},
	} {
		e.want(e.do("POST", "/api/users", bad.body, admin), 400, fmt.Sprintf(`{"error":"%s"}`, bad.kind))
	}

	list := e.do("GET", "/api/users", nil, admin)
	e.want(list, 200, `[{"id":2,"name":"Budi","email":"budi@contoh.id","is_super_admin":false,"disabled":false},`+
		`{"id":1,"name":"Nama","email":"admin@contoh.id","is_super_admin":true,"disabled":false}]`)

	for _, req := range [][2]string{{"GET", "/api/users"}, {"POST", "/api/users"}, {"PATCH", "/api/users/1"}, {"DELETE", "/api/users/1"}} {
		var body any
		if req[0] == "POST" || req[0] == "PATCH" {
			body = map[string]any{}
		}
		e.want(e.do(req[0], req[1], body, budi), 403, `{"error":"forbidden"}`)
	}

	patch := func(id int, body map[string]any, as opt, code int) {
		t.Helper()
		e.want(e.do("PATCH", fmt.Sprintf("/api/users/%d", id), body, as), code, "")
	}
	me := func(as opt, code int) {
		t.Helper()
		e.want(e.do("GET", "/api/me", nil, as), code, "")
	}

	patch(2, map[string]any{"password": "sandi-baru-budi"}, admin, 204)
	me(budi, 401)
	budi = e.loginCookie("budi@contoh.id", "sandi-baru-budi")

	patch(2, map[string]any{"disabled": true}, admin, 204)
	me(budi, 401)
	e.want(e.login("budi@contoh.id", "sandi-baru-budi"), http.StatusUnauthorized, "")
	patch(2, map[string]any{"disabled": false}, admin, 204)
	me(budi, 401) // sesi lama tidak hidup lagi
	budi = e.loginCookie("budi@contoh.id", "sandi-baru-budi")

	patch(2, map[string]any{"name": "Budi S", "is_super_admin": true}, admin, 204)
	e.want(e.do("GET", "/api/me", nil, budi), 200, `{"name":"Budi S","email":"budi@contoh.id","is_super_admin":true,"can_manage":true}`)
	patch(2, map[string]any{"email": "admin@contoh.id"}, admin, 409)
	patch(999, map[string]any{"name": "x"}, admin, 404)

	// Super Admin tidak bisa mengunci dirinya sendiri.
	for _, body := range []map[string]any{{"disabled": true}, {"is_super_admin": false}} {
		e.want(e.do("PATCH", "/api/users/1", body, admin), 409, `{"error":"not_yourself"}`)
	}
	e.want(e.do("DELETE", "/api/users/1", nil, admin), 409, `{"error":"not_yourself"}`)

	// Ganti password sendiri: sesi ini tetap, sesi lain putus.
	other := e.loginCookie(adminEmail, password)
	patch(1, map[string]any{"password": "sandi-admin-baru"}, admin, 204)
	me(admin, 200)
	me(other, 401)

	e.want(e.do("DELETE", "/api/users/2", nil, admin), 204, "")
	me(budi, 401)
	e.want(e.do("DELETE", "/api/users/2", nil, admin), 404, "")
}
