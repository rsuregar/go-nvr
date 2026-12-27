package config

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, body string, mode os.FileMode) (Config, error) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chmod(p, mode)
	return Load(p)
}

func TestConfigDefaults(t *testing.T) {
	c, err := load(t, `{"server_url":"https://cctv.contoh.id/","edge_key":"k","data_dir":"/d"}`, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{ServerURL: "https://cctv.contoh.id", EdgeKey: "k", DataDir: "/d", FFmpeg: "ffmpeg", FFprobe: "ffprobe", SegmentSeconds: 300}
	if c != want {
		t.Fatalf("%+v", c)
	}
}

func TestConfigRejects(t *testing.T) {
	ok := `{"server_url":"http://127.0.0.1:8080","edge_key":"k","data_dir":"/d","segment_seconds":10}`
	if _, err := load(t, ok, 0o400); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"http ke luar": `{"server_url":"http://cctv.contoh.id","edge_key":"k","data_dir":"/d"}`,
		"tanpa skema":  `{"server_url":"cctv.contoh.id","edge_key":"k","data_dir":"/d"}`,
		"tanpa kunci":  `{"server_url":"https://a.id","data_dir":"/d"}`,
		"tanpa folder": `{"server_url":"https://a.id","edge_key":"k"}`,
		"segmen 1 jam": `{"server_url":"https://a.id","edge_key":"k","data_dir":"/d","segment_seconds":3600}`,
		"segmen aneh":  `{"server_url":"https://a.id","edge_key":"k","data_dir":"/d","segment_seconds":-1}`,
		"salah ketik":  `{"server_url":"https://a.id","edge_key":"k","data_dir":"/d","segment_second":10}`,
		"bukan json":   `halo`,
	} {
		if _, err := load(t, body, 0o600); err == nil {
			t.Errorf("%s: harus ditolak", name)
		}
	}
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644} {
		if _, err := load(t, ok, mode); err == nil {
			t.Errorf("izin %o harus ditolak", mode)
		}
	}
}
