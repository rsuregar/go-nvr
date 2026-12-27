package config

import "testing"

func TestLiveSettings(t *testing.T) {
	load := func(publish, api string) error {
		t.Setenv("DB_DSN", "x")
		t.Setenv("LIVE_PUBLISH_URL", publish)
		t.Setenv("MEDIAMTX_API", api)
		_, err := Load()
		return err
	}
	if err := load("", ""); err != nil {
		t.Fatal(err)
	}
	if err := load("rtsp://10.10.0.1:8554", "http://127.0.0.1:9997"); err != nil {
		t.Fatal(err)
	}
	// Tanpa API, server tidak tahu siapa masih menonton lewat WebRTC.
	if load("rtsp://10.10.0.1:8554", "") == nil {
		t.Error("live tanpa MEDIAMTX_API diterima")
	}
	for _, bad := range []string{"http://10.10.0.1:8554", "rtsp://10.10.0.1", "rtsp://10.10.0.1:8554/x", "rtsp://u:p@10.10.0.1:8554", "10.10.0.1:8554"} {
		if load(bad, "") == nil {
			t.Errorf("LIVE_PUBLISH_URL %q diterima", bad)
		}
	}
	if load("", "http://8.8.8.8:9997") == nil {
		t.Error("MEDIAMTX_API luar diterima")
	}
}
