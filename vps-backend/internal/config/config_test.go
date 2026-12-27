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
