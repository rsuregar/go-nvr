package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestConfigLiveURL(t *testing.T) {
	reply := `{"workspace":"gedung-1","live_url":"rtsp://10.10.0.1:8554/gedung-1","cameras":[{"id":1,"code":"gerbang","rtsp_url":"rtsp://x/1"}]}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, reply) }))
	defer s.Close()
	cams, err := New(s.URL, "kunci").Config(context.Background())
	if err != nil || len(cams) != 1 || cams[0].LiveURL != "rtsp://10.10.0.1:8554/gedung-1/gerbang" {
		t.Fatalf("%+v %v", cams, err)
	}
	reply = `{"workspace":"gedung-1","cameras":[{"id":1,"code":"gerbang","rtsp_url":"rtsp://x/1"}]}`
	cams, err = New(s.URL, "kunci").Config(context.Background())
	if err != nil || len(cams) != 1 || cams[0].LiveURL != "" {
		t.Fatalf("live dimatikan: %+v %v", cams, err)
	}
}

func TestLive(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/edge/live" || r.Header.Get("Authorization") != "Bearer kunci" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"cameras":[4,7]}`)
	}))
	defer s.Close()
	ids, err := New(s.URL, "kunci").Live(context.Background())
	if err != nil || !slices.Equal(ids, []int64{4, 7}) {
		t.Fatalf("%v %v", ids, err)
	}
}

// Tanpa WireGuard: tujuan siarnya terowongan milik agen, bersandi per gedung.
func TestConfigWithTunnel(t *testing.T) {
	reply := `{"workspace":"gedung-1","live_tunnel":{"user":"stb","password":"sandi","path":"gedung-1"},"cameras":[{"id":1,"code":"gerbang","rtsp_url":"rtsp://x/1"}]}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, reply) }))
	defer s.Close()
	cams, err := New(s.URL, "kunci").Config(context.Background())
	if err != nil || len(cams) != 1 || cams[0].LiveURL != "rtsp://stb:sandi@tunnel.netra/gedung-1/gerbang" {
		t.Fatalf("%+v %v", cams, err)
	}
}
