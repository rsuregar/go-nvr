package api

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeRTSP menggemakan apa pun yang masuk, sebagai pengganti MediaMTX.
func fakeRTSP(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return l.Addr().String()
}

// STB di balik NAT menyiarkan lewat pintu HTTPS yang sama: tidak ada port baru yang dibuka.
func TestEdgeTunnel(t *testing.T) {
	e := newEdgeEnv(t)
	e.srv.Cfg.LivePublishURL = "rtsp://" + fakeRTSP(t)
	e.srv.Cfg.LiveTunnel = true
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)

	ask := func(key opt, upgrade bool) *http.Response {
		t.Helper()
		r, err := http.NewRequest("GET", srv.URL+"/api/edge/tunnel", nil)
		must(t, err)
		if upgrade {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
		}
		if key != nil {
			key(r)
		}
		res, err := http.DefaultTransport.RoundTrip(r)
		must(t, err)
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	want := func(what string, res *http.Response, code int) {
		t.Helper()
		if res.StatusCode != code {
			t.Errorf("%s: %d, mau %d", what, res.StatusCode, code)
		}
	}
	// 426 sebelum kunci diperiksa: dengan itu bisa dicek dari luar apakah proxy meneruskan Upgrade.
	want("tanpa upgrade", ask(e.key, false), 426)
	want("tanpa upgrade, tanpa kunci", ask(nil, false), 426)
	want("tanpa kunci", ask(nil, true), 401)
	want("kunci ngawur", ask(header("Authorization", "Bearer ngawur"), true), 401)

	res := ask(e.key, true)
	if res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("terowongan: %d, mau 101", res.StatusCode)
	}
	rw, ok := res.Body.(io.ReadWriteCloser)
	if !ok {
		t.Fatal("badan balasan tidak bisa ditulisi")
	}
	const msg = "OPTIONS * RTSP/1.0\r\n\r\n"
	_, err := io.WriteString(rw, msg)
	must(t, err)
	got := make([]byte, len(msg))
	_, err = io.ReadFull(rw, got)
	must(t, err)
	if string(got) != msg {
		t.Errorf("gema: %q", got)
	}

	e.srv.Cfg.LiveTunnel = false
	want("terowongan mati", ask(e.key, true), 503)

	// Proxy yang bicara HTTP/1.0 tidak bisa menyambung: harus ketahuan, bukan tampak berhasil.
	old := httptest.NewRequest("GET", "/api/edge/tunnel", strings.NewReader(""))
	old.Proto, old.ProtoMajor, old.ProtoMinor = "HTTP/1.0", 1, 0
	old.Header.Set("Connection", "Upgrade")
	old.Header.Set("Upgrade", "websocket")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, old)
	if rec.Code != 426 {
		t.Errorf("HTTP/1.0: %d, mau 426", rec.Code)
	}
}
