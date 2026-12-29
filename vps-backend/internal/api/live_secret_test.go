package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
)

// Di server yang dipakai bersama, "datang dari mesin ini" tidak berarti boleh: akun lain di server
// yang sama juga bisa memanggil MediaMTX. Dengan LIVE_SECRET semua pintunya minta rahasia.
func TestMediaMTXAuthWithSecret(t *testing.T) {
	w := newWorld(t)
	secret := strings.Repeat("s", 32)
	w.srv.Cfg.LivePublishURL = "rtsp://127.0.0.1:8554"
	w.srv.Cfg.LiveTunnel = true
	w.srv.Cfg.LiveSecret = secret

	tunnel := func(key opt) (out struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Path     string `json:"path"`
		Address  string `json:"address"`
		Pin      string `json:"cert_sha256"`
	}) {
		t.Helper()
		res := w.do("GET", "/api/edge/config", nil, key)
		var body struct {
			LiveURL string          `json:"live_url"`
			Tunnel  json.RawMessage `json:"live_tunnel"`
		}
		must(t, json.Unmarshal(res.Body.Bytes(), &body))
		if body.LiveURL != "" {
			t.Errorf("live_url di mode terowongan: %q", body.LiveURL)
		}
		must(t, json.Unmarshal(body.Tunnel, &out))
		return out
	}
	one, two := tunnel(w.key), tunnel(w.otherKey)
	if one.User != "stb" || len(one.Password) < 32 || one.Path != "gedung-1" || one.Address != "" {
		t.Errorf("terowongan: %+v", one)
	}
	if one.Password == two.Password {
		t.Error("dua gedung memakai sandi siar yang sama")
	}
	w.srv.Cfg.LiveTunnelAddr, w.srv.Cfg.LiveTunnelPin = "203.0.113.7:443", strings.Repeat("a", 64)
	if got := tunnel(w.key); got.Address != "203.0.113.7:443" || got.Pin != strings.Repeat("a", 64) {
		t.Errorf("alamat langsung: %+v", got)
	}

	local := func(r *http.Request) { r.RemoteAddr = "127.0.0.1:40000" }
	ask := func(password, action, path, protocol string, code int) {
		t.Helper()
		body := map[string]any{"ip": "127.0.0.1", "user": "x", "password": password,
			"action": action, "path": path, "protocol": protocol}
		if got := w.do("POST", "/api/live/mediamtx-auth", body, local); got.Code != code {
			t.Errorf("%s %s %s: %d, mau %d", action, path, protocol, got.Code, code)
		}
	}
	for _, action := range []string{"read", "playback", "api"} {
		ask(secret, action, "gedung-1/gerbang", "hls", 200)
		ask("", action, "gedung-1/gerbang", "hls", 401)
		ask(one.Password, action, "gedung-1/gerbang", "hls", 401) // sandi siar tidak bisa menonton
	}
	ask(one.Password, "publish", "gedung-1/gerbang", "rtsp", 200)
	ask("", "publish", "gedung-1/gerbang", "rtsp", 401)
	ask(two.Password, "publish", "gedung-1/gerbang", "rtsp", 401) // STB gedung lain
	ask(secret, "publish", "gedung-1/gerbang", "rtsp", 401)
	ask(one.Password, "publish", "gedung-1/gerbang", "webrtc", 401)
	ask("", "publish", "gedung-1/gerbang_h264", "rtsp", 401)
	ask(secret, "publish", "gedung-1/gerbang_h264", "rtsp", 200)

	// Rotasi edge_key harus langsung mencabut publishToken lama.
	rot := w.do("POST", fmt.Sprintf("/api/workspaces/%d/edge-key", w.a), nil, w.as["super"])
	if rot.Code != 200 {
		t.Fatalf("rotasi edge_key: %d %s", rot.Code, rot.Body.String())
	}
	var rotated struct {
		EdgeKey string `json:"edge_key"`
	}
	must(t, json.Unmarshal(rot.Body.Bytes(), &rotated))
	ask(one.Password, "publish", "gedung-1/gerbang", "rtsp", 401)
	newOne := tunnel(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+rotated.EdgeKey) })
	if newOne.Password == one.Password {
		t.Error("publishToken tidak berubah setelah rotasi edge_key")
	}
	ask(newOne.Password, "publish", "gedung-1/gerbang", "rtsp", 200)
}

// MediaMTX yang minta rahasia tetap bisa ditanya server: daftar penonton dan pemutusan.
func TestMediaAPISendsSecret(t *testing.T) {
	w := newWorld(t)
	var asked []string
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		asked = append(asked, fmt.Sprintf("%s:%s", user, password))
		io.WriteString(rw, `{"pageCount":1,"items":[]}`)
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI, w.srv.Cfg.LiveSecret = mtx.URL, "rahasia"
	w.srv.kickViewers()
	if len(asked) != 1 || asked[0] != "netra:rahasia" {
		t.Errorf("API dipanggil: %v", asked)
	}
}

func TestLiveSecretSettings(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	t.Setenv("MEDIAMTX_API", "http://127.0.0.1:9997")
	t.Setenv("LIVE_PUBLISH_URL", "rtsp://127.0.0.1:8554")
	long, pin := strings.Repeat("s", 32), strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		secret, addr, pin string
		ok                bool
	}{
		"lengkap":            {long, "", "", true},
		"alamat dan sidik":   {long, "203.0.113.7:443", pin, true},
		"tanpa rahasia":      {"", "", "", false},
		"rahasia pendek":     {"pendek", "", "", false},
		"alamat tanpa sidik": {long, "203.0.113.7:443", "", false},
		"sidik tanpa alamat": {long, "", pin, false},
		"sidik ngawur":       {long, "203.0.113.7:443", "zz", false},
		"alamat tanpa port":  {long, "203.0.113.7", pin, false},
	} {
		t.Setenv("LIVE_TUNNEL", "1")
		t.Setenv("LIVE_SECRET", c.secret)
		t.Setenv("LIVE_TUNNEL_ADDR", c.addr)
		t.Setenv("LIVE_TUNNEL_PIN", c.pin)
		if _, err := config.Load(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
