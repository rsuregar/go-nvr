package api

import (
	"net"
	"strings"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

func TestValidRTSP(t *testing.T) {
	ok := []string{
		"rtsp://192.168.1.20:554/ch1/main",
		"rtsp://admin:K@DE/x@192.168.1.20:554/h264/ch1/main/av_stream",
		"rtsp://10.0.0.2/x",
		"rtsp://cam.sekolah.internal:8554/sub",
		"rtsp://[fd00::1]:554/ch1/main",
		"rtsp://[fd00::1]/ch1/main",
	}
	for _, u := range ok {
		if !validRTSP(u) {
			t.Errorf("validRTSP(%q) = false, want true", u)
		}
	}
	bad := []string{
		"http://10.0.0.2/a",
		"rtsp:///tanpa-host",
		"rtsp://user@",
		"rtsp://10.0.0.2/a b",
		"rtsp://10.0.0.2/a\n",
		"rtsp://10.0.0.2/" + strings.Repeat("a", 500),
		"rtsp://127.0.0.1:554/ch1/main",
		"rtsp://127.1.2.3/ch1/main",
		"rtsp://[::1]:554/ch1/main",
		"rtsp://[::ffff:127.0.0.1]:554/ch1/main",
		"rtsp://localhost:554/ch1/main",
		"rtsp://localhost./ch1/main",
		"rtsp://foo.localhost/ch1/main",
		"rtsp://169.254.169.254/latest/meta-data",
		"rtsp://[fe80::1]/ch1/main",
		"rtsp://0.0.0.0:554/ch1/main",
		"rtsp://[::]/ch1/main",
		"rtsp://192.168.1.20:0/ch1/main",
		"rtsp://192.168.1.20:99999/ch1/main",
		"rtsp://192.168.1.20:abc/ch1/main",
	}
	for _, u := range bad {
		if validRTSP(u) {
			t.Errorf("validRTSP(%q) = true, want false", u)
		}
	}
}

func TestPublishTokenBindsEdgeKey(t *testing.T) {
	s := &Server{Cfg: config.Config{LiveSecret: strings.Repeat("s", 32)}}
	ws1 := store.Workspace{ID: 1, EdgeKeyHash: [32]byte{1}}
	ws1Rotated := store.Workspace{ID: 1, EdgeKeyHash: [32]byte{2}}
	ws2 := store.Workspace{ID: 2, EdgeKeyHash: [32]byte{1}}

	if s.publishToken(ws1) == s.publishToken(ws1Rotated) {
		t.Error("publishToken must change when edge_key_hash changes")
	}
	if s.publishToken(ws1) == s.publishToken(ws2) {
		t.Error("publishToken must differ across workspaces")
	}
}

func TestEdgeTunnelsCloseAll(t *testing.T) {
	var tr edgeTunnels
	c1, c2 := net.Pipe()
	defer c2.Close()
	c3, c4 := net.Pipe()
	defer c4.Close()

	tr.add(1, c1)
	tr.add(2, c3)
	tr.closeAll(1)

	buf := make([]byte, 1)
	if _, err := c1.Read(buf); err == nil {
		t.Error("expected workspace 1 tunnel to be closed")
	}
	if err := c3.Close(); err != nil {
		t.Errorf("expected workspace 2 tunnel to remain open: %v", err)
	}
}

func TestValidRTSPAllowLoopback(t *testing.T) {
	if validRTSP("rtsp://127.0.0.1:18554/ch1/main") {
		t.Fatal("default validRTSP must reject loopback")
	}
	if !validRTSPAddr("rtsp://127.0.0.1:18554/ch1/main", true) {
		t.Fatal("validRTSPAddr(..., true) must allow loopback IP for local E2E")
	}
	if validRTSPAddr("rtsp://169.254.169.254/latest/meta-data", true) {
		t.Fatal("validRTSPAddr(..., true) must still reject link-local")
	}
	if validRTSPAddr("rtsp://0.0.0.0:554/ch1/main", true) {
		t.Fatal("validRTSPAddr(..., true) must still reject unspecified")
	}
}
