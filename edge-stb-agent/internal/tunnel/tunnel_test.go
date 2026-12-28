package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// echo meniru server NETRA: periksa kunci, naik ke terowongan, gemakan isinya.
func echo(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/edge/tunnel" || r.Header.Get("Authorization") != "Bearer kunci" || r.Header.Get("Upgrade") != "websocket" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	io.Copy(conn, buffered)
}

// through mengirim satu pesan lewat terowongan dan mengembalikan gemanya.
func through(t *testing.T, tn *Tunnel) (string, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	addr, err := tn.Listen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	const msg = "ANNOUNCE rtsp RTSP/1.0\r\n\r\n"
	io.WriteString(c, msg)
	got := make([]byte, len(msg))
	_, err = io.ReadFull(c, got)
	return string(got), err
}

func TestThroughServer(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(echo))
	defer s.Close()
	if got, err := through(t, &Tunnel{URL: s.URL, Key: "kunci"}); err != nil || got != "ANNOUNCE rtsp RTSP/1.0\r\n\r\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := through(t, &Tunnel{URL: s.URL, Key: "salah"}); err == nil {
		t.Error("kunci salah tetap tersambung")
	}
}

// Sambungan langsung ke alamat server (melewati CDN) hanya percaya sertifikat yang sidiknya cocok.
func TestDirectAddressPinned(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(echo))
	defer s.Close()
	sum := sha256.Sum256(s.Certificate().Raw)
	tn := &Tunnel{URL: "https://netra.invalid", Key: "kunci"}
	tn.Set(s.Listener.Addr().String(), hex.EncodeToString(sum[:]))
	if got, err := through(t, tn); err != nil || got == "" {
		t.Errorf("sidik cocok: %q %v", got, err)
	}
	tn = &Tunnel{URL: "https://netra.invalid", Key: "kunci"}
	tn.Set(s.Listener.Addr().String(), hex.EncodeToString(make([]byte, 32)))
	if _, err := through(t, tn); err == nil {
		t.Error("sidik salah tetap tersambung")
	}
}

func TestResolve(t *testing.T) {
	tn := &Tunnel{URL: "http://127.0.0.1:1", Key: "k"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addr, err := tn.Listen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tn.Resolve("rtsp://stb:sandi@"+Host+"/gedung-1/gerbang"), "rtsp://stb:sandi@"+addr+"/gedung-1/gerbang"; got != want {
		t.Errorf("%q, mau %q", got, want)
	}
	if got := tn.Resolve("rtsp://10.10.0.1:8554/gedung-1/gerbang"); got != "rtsp://10.10.0.1:8554/gedung-1/gerbang" {
		t.Errorf("alamat lain ikut diubah: %q", got)
	}
}
