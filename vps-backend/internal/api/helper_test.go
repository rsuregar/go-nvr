package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

var ctx = context.Background()

const (
	adminEmail = "admin@contoh.id"
	password   = "rahasia-sekali"
)

type env struct {
	t   *testing.T
	srv *Server
	h   http.Handler
	now time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	t.Parallel() // tiap tes punya database sendiri
	e := &env{t: t, now: time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)}
	e.srv = &Server{Store: storetest.New(t), Cfg: config.Config{CookieSecure: true, DriveRootName: "CCTV", RetentionDays: 30},
		Now: func() time.Time { return e.now }}
	e.h = e.srv.Handler()
	e.addUser(adminEmail, true)
	return e
}

func (e *env) addUser(email string, super bool) {
	e.t.Helper()
	h, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	_, err := e.srv.Store.CreateUser(ctx, store.User{Name: "Nama", Email: email, PasswordHash: string(h), IsSuperAdmin: super})
	must(e.t, err)
}

type opt func(*http.Request)

func header(k, v string) opt { return func(r *http.Request) { r.Header.Set(k, v) } }
func cookie(c *http.Cookie) opt {
	return func(r *http.Request) {
		if c != nil {
			r.AddCookie(c)
		}
	}
}

func (e *env) do(method, path string, body any, opts ...opt) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		must(e.t, err)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, path, rd)
	r.RemoteAddr = "127.0.0.1:5000"
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(r)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *env) login(email, pw string, opts ...opt) *httptest.ResponseRecorder {
	return e.do("POST", "/api/auth/login", map[string]string{"email": email, "password": pw}, opts...)
}

func (e *env) session() *http.Cookie {
	e.t.Helper()
	w := e.login(adminEmail, password)
	if w.Code != 200 || len(w.Result().Cookies()) != 1 {
		e.t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	return w.Result().Cookies()[0]
}

func (e *env) want(w *httptest.ResponseRecorder, code int, body string) {
	e.t.Helper()
	if w.Code != code || (body != "" && string(bytes.TrimSpace(w.Body.Bytes())) != body) {
		e.t.Errorf("dapat %d %s, mau %d %s", w.Code, w.Body, code, body)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
