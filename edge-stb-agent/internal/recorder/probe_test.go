package recorder

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCandidates(t *testing.T) {
	for _, c := range []struct {
		in   string
		sub  bool
		want []string
	}{
		{"rtsp://admin:pa@ss/w@10.0.0.2:554/ch1/main", false, []string{
			"rtsp://admin:pa@ss/w@10.0.0.2:554/ch1/main",
			"rtsp://admin:pa@ss/w@10.0.0.2:554/h264/ch1/main/av_stream"}},
		{"rtsp://10.0.0.2/lain", true, []string{
			"rtsp://10.0.0.2/lain", "rtsp://10.0.0.2/ch1/sub", "rtsp://10.0.0.2/h264/ch1/sub/av_stream"}},
		{"rtsp://10.0.0.2:554", false, []string{
			"rtsp://10.0.0.2:554", "rtsp://10.0.0.2:554/ch1/main", "rtsp://10.0.0.2:554/h264/ch1/main/av_stream"}},
		{"bukan url", false, []string{"bukan url"}},
	} {
		if got := Candidates(c.in, c.sub); !slices.Equal(got, c.want) {
			t.Errorf("%q -> %q", c.in, got)
		}
	}
}

func TestResolveFallbackPath(t *testing.T) {
	t.Parallel()
	right, _ := fakeCamera(t, "h264", "none", freePort(t))
	url, codec, err := Resolve(context.Background(), "ffprobe", strings.Replace(right, "/ch1/main", "/salah", 1), false)
	if err != nil || url != right || codec != "h264" {
		t.Fatalf("%q %q %v", url, codec, err)
	}
}

func TestProbeErrorRedacted(t *testing.T) {
	ffprobe := script(t, `echo "$*: Server returned 404 Not Found" >&2; exit 1`)
	_, err := Probe(context.Background(), ffprobe, "rtsp://admin:KODE@10.0.0.9/ch1")
	if err == nil || strings.Contains(err.Error(), "KODE") || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
}

// Kode yang salah tidak menjadi benar di alamat lain, dan kamera mengunci akun bila terus dicoba.
func TestResolveStopsOnBadPassword(t *testing.T) {
	count := filepath.Join(t.TempDir(), "n")
	ffprobe := script(t, `echo x >> `+count+`; echo "Server returned 401 Unauthorized" >&2; exit 1`)
	if _, _, err := Resolve(context.Background(), ffprobe, "rtsp://admin:KODE@10.0.0.9/x", false); err == nil {
		t.Fatal("harus gagal")
	}
	if b, _ := os.ReadFile(count); strings.Count(string(b), "x") != 1 {
		t.Fatalf("dicoba %q", b)
	}
}

func TestRunUsesResolvedURL(t *testing.T) {
	t.Parallel()
	right, _ := fakeCamera(t, "h264", "none", freePort(t))
	o, r := options(t), &runs{}
	o.FFprobe = "ffprobe"
	got := make(chan [2]string, 10)
	o.OnCodec = func(id int64, main, sub string) { got <- [2]string{main, sub} }
	start(t, strings.Replace(right, "/ch1/main", "/salah", 1), o, r)
	waitFor(t, 30*time.Second, "segmen", func() bool { return len(segments(t, o)) >= 1 })
	select {
	case c := <-got:
		if c != [2]string{"h264", ""} {
			t.Errorf("codec %v", c)
		}
	default:
		t.Error("codec tidak dilaporkan")
	}
}
