package config

import "testing"

func TestFakeDriveOnlyOnLoopback(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	for url, ok := range map[string]bool{
		"": true, "http://127.0.0.1:18090": true, "http://localhost:1": true, "http://[::1]:1": true,
		"http://example.com": false, "http://127.0.0.1.example.com": false, "http://127.0.0.1@example.com": false, "bukan url": false,
	} {
		t.Setenv("DRIVE_FAKE_URL", url)
		if _, err := Load(); (err == nil) != ok {
			t.Errorf("%q: %v", url, err)
		}
	}
}

func TestTunnelNeedsLocalMediaMTX(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	t.Setenv("MEDIAMTX_API", "http://127.0.0.1:9997")
	for url, ok := range map[string]bool{
		"rtsp://127.0.0.1:8554": true, "": false, "rtsp://10.10.0.1:8554": false,
	} {
		t.Setenv("LIVE_PUBLISH_URL", url)
		t.Setenv("LIVE_TUNNEL", "1")
		t.Setenv("LIVE_SECRET", "0123456789abcdef0123456789abcdef")
		if c, err := Load(); (err == nil) != ok || (ok && !c.LiveTunnel) {
			t.Errorf("%q: %v", url, err)
		}
	}
}

func TestAllowLoopbackRTSPRequiresInsecureCookie(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	t.Setenv("ALLOW_LOOPBACK_RTSP", "1")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when ALLOW_LOOPBACK_RTSP=1 with COOKIE_SECURE=true")
	}
	t.Setenv("COOKIE_SECURE", "false")
	c, err := Load()
	if err != nil || !c.AllowLoopbackRTSP {
		t.Fatalf("expected AllowLoopbackRTSP=true with COOKIE_SECURE=false, got %+v, err=%v", c, err)
	}
}
