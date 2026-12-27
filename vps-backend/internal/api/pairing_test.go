package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type pairReply struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	ExpiresIn  int    `json:"expires_in"`
	Interval   int    `json:"interval"`
}

func (e *env) startPairing(t *testing.T) pairReply {
	t.Helper()
	res := e.do("POST", "/api/auth/device", map[string]string{"device_name": "TV ruang guru"})
	var out pairReply
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &out) != nil {
		t.Fatalf("minta kode: %d %s", res.Code, res.Body)
	}
	return out
}

func (e *env) claim(code string) *httptest.ResponseRecorder {
	return e.do("POST", "/api/auth/device/token", map[string]string{"device_code": code})
}

func (w *world) approve(role, code string) *httptest.ResponseRecorder {
	return w.do("POST", "/api/auth/device/approve", map[string]string{"user_code": code}, w.as[role])
}

func TestPairTV(t *testing.T) {
	w := newWorld(t)
	p := w.startPairing(t)
	shape := regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`)
	if !shape.MatchString(p.UserCode) || len(p.DeviceCode) < 32 || p.ExpiresIn != 600 || p.Interval != 5 {
		t.Fatalf("%+v", p)
	}
	w.want(w.claim(p.DeviceCode), 202, `{"status":"pending"}`)
	w.want(w.approve("anonim", p.UserCode), 401, `{"error":"unauthenticated"}`)
	w.want(w.approve("tv", p.UserCode), 403, `{"error":"forbidden"}`)
	w.want(w.approve("viewerA", "BBBB-BBBB"), 404, `{"error":"invalid_pair_code"}`)
	// Diketik orang: huruf kecil, spasi, dan tanpa tanda hubung tetap diterima.
	typed := " " + strings.ToLower(strings.Replace(p.UserCode, "-", " ", 1))
	w.want(w.approve("viewerA", typed), 204, "")
	w.want(w.approve("super", p.UserCode), 404, `{"error":"invalid_pair_code"}`) // sekali pakai

	res := w.claim(p.DeviceCode)
	var out struct{ Token string }
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &out) != nil || out.Token == "" || len(res.Result().Cookies()) != 0 {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	w.want(w.claim(p.DeviceCode), 404, `{"error":"not_found"}`)

	// Sesi TV milik yang menyetujui, hanya menonton, dan tampil di daftar perangkatnya.
	tv := header("Authorization", "Bearer "+out.Token)
	w.want(w.do("GET", "/api/me", nil, tv), 200, `{"name":"viewerA","email":"viewera@contoh.id","is_super_admin":false,"can_manage":false}`)
	w.want(w.do("POST", "/api/auth/device/approve", map[string]string{"user_code": p.UserCode}, tv), 403, `{"error":"forbidden"}`)
	if got := w.do("GET", "/api/me/devices", nil, w.as["viewerA"]).Body.String(); !strings.Contains(got, `"kind":"tv","device_name":"TV ruang guru"`) {
		t.Errorf("daftar perangkat: %s", got)
	}
}

func TestPairingExpires(t *testing.T) {
	w := newWorld(t)
	waiting, approved := w.startPairing(t), w.startPairing(t)
	w.want(w.approve("super", approved.UserCode), 204, "")
	w.now = w.now.Add(11 * time.Minute)
	w.want(w.approve("super", waiting.UserCode), 404, `{"error":"invalid_pair_code"}`)
	w.want(w.claim(waiting.DeviceCode), 404, `{"error":"not_found"}`)
	w.want(w.claim(approved.DeviceCode), 404, `{"error":"not_found"}`)
}

// Memutus semua perangkat (ganti sandi, nonaktifkan) juga membatalkan TV yang belum mengambil token.
func TestPairingDroppedWithSessions(t *testing.T) {
	w := newWorld(t)
	for role, change := range map[string]map[string]any{"viewerA": {"password": "sandi-baru-panjang-1"}, "unduhA": {"disabled": true}} {
		p := w.startPairing(t)
		w.want(w.approve(role, p.UserCode), 204, "")
		w.want(w.do("PATCH", fmt.Sprintf("/api/users/%d", w.ids[role]), change, w.as["super"]), 204, "")
		w.want(w.claim(p.DeviceCode), 404, `{"error":"not_found"}`)
	}
	p := w.startPairing(t)
	w.want(w.approve("kameraA1", p.UserCode), 204, "")
	w.want(w.do("DELETE", fmt.Sprintf("/api/users/%d", w.ids["kameraA1"]), nil, w.as["super"]), 204, "")
	w.want(w.claim(p.DeviceCode), 404, `{"error":"not_found"}`)
}

func TestPairingLimits(t *testing.T) {
	w := newWorld(t)
	var last pairReply
	for range 10 {
		last = w.startPairing(t)
	}
	w.want(w.do("POST", "/api/auth/device", map[string]string{"device_name": "TV"}), 429, `{"error":"too_many_attempts"}`)
	// Menebak kode dibatasi per akun, termasuk kode yang benar sesudahnya.
	for range 10 {
		w.want(w.approve("viewerA", "BBBB-BBBB"), 404, `{"error":"invalid_pair_code"}`)
	}
	w.want(w.approve("viewerA", last.UserCode), 429, `{"error":"too_many_attempts"}`)
	w.want(w.approve("adminA", last.UserCode), 204, "") // akun lain tidak terkena
	w.now = w.now.Add(11 * time.Minute)
	w.startPairing(t)
}

// Layar TV menulis alamat /pair; halaman itu membuka formulir di dashboard.
func TestPairPage(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("ok"), 0o600))
	res := httptest.NewRecorder()
	WithWeb(http.NotFoundHandler(), dir).ServeHTTP(res, httptest.NewRequest("GET", "/pair", nil))
	if res.Code != http.StatusFound || res.Header().Get("Location") != "/#perangkat" {
		t.Errorf("%d %q", res.Code, res.Header().Get("Location"))
	}
}
