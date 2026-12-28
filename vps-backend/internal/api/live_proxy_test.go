package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
)

// Tanpa Caddy (server bersama) server sendiri yang meneruskan gambar, sesudah memeriksa orangnya.
func TestLiveProxy(t *testing.T) {
	w := newWorld(t)
	var calls atomic.Int32
	media := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if user, password, _ := r.BasicAuth(); user != "netra" || password != "rahasia" {
			t.Errorf("izin ke MediaMTX: %q %q", user, password)
		}
		if c := r.Header.Get("Cookie"); strings.Contains(c, sessionCookie) {
			t.Errorf("cookie sesi ikut diteruskan: %q", c)
		}
		rw.Header().Set("Access-Control-Allow-Origin", "*")
		switch {
		case r.Method == "POST":
			rw.Header().Set("Location", r.URL.Path+"/abc")
			rw.WriteHeader(http.StatusCreated)
			io.Copy(rw, r.Body)
		case r.URL.Query().Get("cookieCheck") == "":
			rw.Header().Set("Location", r.URL.Path+"?cookieCheck=1")
			rw.Header().Set("Set-Cookie", "cookieCheck=1")
			rw.WriteHeader(http.StatusFound)
		default:
			io.WriteString(rw, "#EXTM3U "+r.URL.Path+" "+r.Header.Get("Cookie"))
		}
	}))
	defer media.Close()
	w.srv.Cfg.MediaMTXHLS, w.srv.Cfg.MediaMTXWebRTC, w.srv.Cfg.LiveSecret = media.URL, media.URL, "rahasia"

	const list = "/live/gedung-1/gerbang/index.m3u8"
	cookies := header("Cookie", "cookieCheck=1; "+sessionCookie+"=bocor")

	res := w.do("GET", list, nil, w.as["viewerA"], cookies)
	if res.Code != 302 || res.Header().Get("Location") != list+"?cookieCheck=1" || res.Header().Get("Set-Cookie") == "" {
		t.Errorf("alihan: %d %v", res.Code, res.Header())
	}
	res = w.do("GET", list+"?cookieCheck=1", nil, w.as["viewerA"], cookies)
	if want := "#EXTM3U /gedung-1/gerbang/index.m3u8 cookieCheck=1"; res.Code != 200 || res.Body.String() != want {
		t.Errorf("daftar: %d %q", res.Code, res.Body)
	}
	// Cloudflare tidak boleh menyimpan potongan video, lalu memberikannya ke orang tanpa izin.
	if got := res.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control: %q", got)
	}
	if res.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("izin lintas situs dari MediaMTX ikut diteruskan")
	}

	offer := w.do("POST", "/webrtc/gedung-1/gerbang/whep", map[string]any{"sdp": "v=0"}, w.as["viewerA"])
	if offer.Code != 201 || offer.Header().Get("Location") != "/webrtc/gedung-1/gerbang/whep/abc" || !strings.Contains(offer.Body.String(), "v=0") {
		t.Errorf("WHEP: %d %v %q", offer.Code, offer.Header(), offer.Body)
	}

	before := calls.Load()
	w.want(w.do("GET", list, nil), 401, "")
	w.want(w.do("GET", list, nil, w.as["adminB"]), 404, "")
	w.want(w.do("GET", "/live/gedung-1/a2/index.m3u8", nil, w.as["kameraA1"]), 404, "")
	w.want(w.do("GET", "/live/gedung-1/gerbang/x.html", nil, w.as["super"]), 404, "")
	w.want(w.do("POST", "/webrtc/gedung-1/gerbang/whip", map[string]any{}, w.as["super"]), 404, "")
	if calls.Load() != before {
		t.Error("yang tidak berhak sampai ke MediaMTX")
	}

	w.srv.Cfg.MediaMTXHLS = ""
	w.want(w.do("GET", list, nil, w.as["super"]), 503, `{"error":"live_off"}`)

	web := WithWeb(w.h, t.TempDir())
	rec := httptest.NewRecorder()
	web.ServeHTTP(rec, httptest.NewRequest("GET", list, nil))
	if rec.Code != 401 {
		t.Errorf("lewat WithWeb: %d, mau 401 (diteruskan ke API)", rec.Code)
	}
}

func TestLiveProxyOnlyToThisMachine(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	for _, name := range []string{"MEDIAMTX_HLS", "MEDIAMTX_WEBRTC"} {
		for url, ok := range map[string]bool{"": true, "http://127.0.0.1:8885": true, "http://example.com": false} {
			t.Setenv(name, url)
			if _, err := config.Load(); (err == nil) != ok {
				t.Errorf("%s=%q: %v", name, url, err)
			}
		}
		t.Setenv(name, "")
	}
}
