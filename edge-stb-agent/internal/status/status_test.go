package status

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

func write(t *testing.T, path string, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	os.Chtimes(path, at, at)
}

func TestReport(t *testing.T) {
	d := t.TempDir()
	run := filepath.Join(d, "rec", "1", "aa")
	stale := filepath.Join(d, "rec", "2", "bb")
	write(t, filepath.Join(run, "s.mp4"), 0)
	write(t, filepath.Join(stale, "s.mp4"), time.Minute)
	write(t, filepath.Join(d, "outbox", "a.mp4"), 0)
	write(t, filepath.Join(d, "outbox", "a.json"), 0)
	write(t, filepath.Join(d, "outbox", "b.json"), 0)
	write(t, filepath.Join(d, "rusak", "c.mp4"), 0)
	write(t, filepath.Join(d, "dibuang"), 0)
	os.WriteFile(filepath.Join(d, "dibuang"), []byte("3"), 0o600)

	c := &Collector{RecDir: filepath.Join(d, "rec"), Outbox: filepath.Join(d, "outbox"), Bad: filepath.Join(d, "rusak"),
		CountFile: filepath.Join(d, "dibuang"), IsActive: func(dir string) bool { return dir == run || dir == stale }}
	c.SetCameras([]recorder.Camera{{ID: 1}, {ID: 2}, {ID: 3}})
	write(t, filepath.Join(d, "rec", "3", "cc", "s.mp4"), 0) // folder yang tidak aktif
	c.OnCodec(1, "h265", "h264")
	c.OnError(2, "401 rtsp://admin:KODE@10.0.0.2/x")
	c.OnError(1, "lama") // hilang karena kamera 1 sedang merekam

	r := c.Report()
	if r.Queue != 2 || r.Bad != 1 || r.Dropped != 3 || r.DiskTotal == 0 || r.DiskFree > r.DiskTotal {
		t.Errorf("%+v", r)
	}
	want := []Camera{
		{ID: 1, Recording: true, MainCodec: "h265", SubCodec: "h264"},
		{ID: 2, LastError: "401 rtsp://***@10.0.0.2/x"},
		{ID: 3},
	}
	if len(r.Cameras) != 3 || r.Cameras[0] != want[0] || r.Cameras[1] != want[1] || r.Cameras[2] != want[2] {
		t.Errorf("%+v", r.Cameras)
	}
	if r.LocalIPs == nil {
		t.Error("local_ips harus larik, bukan null")
	}
}
