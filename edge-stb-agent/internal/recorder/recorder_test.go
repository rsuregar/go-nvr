package recorder

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestArgs(t *testing.T) {
	want := strings.Fields(`-nostdin -hide_banner -loglevel error -rtsp_transport tcp -timeout 10000000 -i rtsp://x/1
		-map 0:v:0 -map 0:a:0? -c:v copy -c:a aac -b:a 64k
		-f segment -segment_time 300 -segment_format mp4
		-segment_format_options movflags=+frag_keyframe+empty_moov+default_base_moof:flush_packets=1
		-reset_timestamps 1 -strftime 1 /d/%Y%m%dT%H%M%SZ.mp4`)
	if got := Args("rtsp://x/1", "/d", 300); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"rtsp://admin:KODE@1.2.3.4:554/ch1":             "rtsp://***@1.2.3.4:554/ch1",
		"rtsp://admin:pa@ss/w@1.2.3.4/ch1: refused":     "rtsp://***@1.2.3.4/ch1: refused",
		"a rtsp://u:p@h/1 b 'rtsps://u:q@h/2' c":        "a rtsp://***@h/1 b 'rtsps://***@h/2' c",
		"tanpa rahasia rtsp://1.2.3.4/ch1 surel a@b.id": "tanpa rahasia rtsp://1.2.3.4/ch1 surel a@b.id",
	} {
		if got := Redact(in); got != want {
			t.Errorf("%q -> %q", in, got)
		}
	}
}

// ---- alat bantu ----

type runs struct {
	mu   sync.Mutex
	list []string // "+dir" saat mulai, "-dir" saat selesai
}

func (r *runs) on(dir string, active bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if active {
		r.list = append(r.list, "+"+dir)
	} else {
		r.list = append(r.list, "-"+dir)
	}
}

func (r *runs) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list)
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func options(t *testing.T) Options {
	return Options{FFmpeg: "ffmpeg", RecDir: t.TempDir(), SegmentSeconds: 4, StallAfter: 8 * time.Second,
		RestartDelay: 300 * time.Millisecond, Log: slog.New(slog.NewTextHandler(t.Output(), nil))}
}

// start menjalankan perekam di latar; stop menunggu sampai benar-benar berhenti.
func start(t *testing.T, url string, o Options, r *runs) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, Camera{ID: 7, Code: "gerbang", RTSPURL: url}, o, r.on)
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("perekam tidak berhenti")
		}
	})
	t.Cleanup(stop)
	return stop
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func fakeCamera(t *testing.T, video, audio string, port int) (url string, stop func()) {
	t.Helper()
	cmd := exec.Command("bash", "../../../testkit/fakecam.sh", video, audio, fmt.Sprint(port))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop = sync.OnceFunc(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	t.Cleanup(stop)
	ready := make(chan bool, 1)
	go func() { ready <- bufio.NewScanner(out).Scan() }()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("kamera palsu gagal menyala")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("kamera palsu tidak siap")
	}
	return fmt.Sprintf("rtsp://127.0.0.1:%d/ch1/main", port), stop
}

func segments(t *testing.T, o Options) []string {
	files, err := filepath.Glob(filepath.Join(o.RecDir, "7", "*", "*.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func codecs(t *testing.T, file string) string {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name", "-of", "csv=p=0", file).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", file, err)
	}
	return strings.Join(strings.Fields(string(out)), ",")
}

func waitFor(t *testing.T, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("tidak terjadi: " + what)
}

// ---- perilaku ----

func TestRecordVariants(t *testing.T) {
	for _, v := range []struct{ video, audio, want string }{
		{"h264", "aac", "h264,aac"}, {"h264", "none", "h264"}, {"h265", "g711", "hevc,aac"},
	} {
		t.Run(v.video+"_"+v.audio, func(t *testing.T) {
			t.Parallel()
			url, _ := fakeCamera(t, v.video, v.audio, freePort(t))
			o, r := options(t), &runs{}
			stop := start(t, url, o, r)
			waitFor(t, 30*time.Second, "dua segmen", func() bool { return len(segments(t, o)) >= 2 })
			time.Sleep(time.Second)
			stop()
			files := segments(t, o)
			for _, f := range files {
				if got := codecs(t, f); got != v.want {
					t.Errorf("%s: %s, mau %s", filepath.Base(f), got, v.want)
				}
			}
			name := filepath.Base(files[0])
			at, err := time.Parse("20060102T150405Z", strings.TrimSuffix(name, ".mp4")) // "4" di ".mp4" berarti menit bagi Go
			if err != nil || time.Since(at).Abs() > 2*time.Minute {
				t.Errorf("nama %s bukan waktu UTC sekarang", name)
			}
			if got := r.snapshot(); len(got) != 2 || got[0][1:] != got[1][1:] || got[0][0] != '+' || got[1][0] != '-' {
				t.Errorf("onRun: %v", got)
			}
			if run := filepath.Base(filepath.Dir(files[0])); len(run) != 16 {
				t.Errorf("folder run %q", run)
			}
		})
	}
}

func TestRestartsAfterDrop(t *testing.T) {
	t.Parallel()
	port := freePort(t)
	url, stopCam := fakeCamera(t, "h264", "aac", port)
	o, r := options(t), &runs{}
	start(t, url, o, r)
	waitFor(t, 20*time.Second, "segmen pertama", func() bool { return len(segments(t, o)) >= 1 })
	stopCam()
	time.Sleep(2 * time.Second)
	before := segments(t, o)
	fakeCamera(t, "h264", "aac", port)
	firstRun := filepath.Dir(before[0])
	waitFor(t, 30*time.Second, "rekaman di folder run baru", func() bool {
		return slices.ContainsFunc(segments(t, o), func(f string) bool { return filepath.Dir(f) != firstRun })
	})
	for _, f := range before {
		if _, err := os.Stat(f); err != nil {
			t.Error("rekaman lama hilang:", err)
		}
	}
}

func script(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStallKillsFFmpeg(t *testing.T) {
	t.Parallel()
	o, r := options(t), &runs{}
	o.FFmpeg, o.StallAfter = script(t, "exec sleep 60"), time.Second
	start(t, "rtsp://x/1", o, r)
	waitFor(t, 10*time.Second, "diulang", func() bool { return len(r.snapshot()) >= 3 })
	got := r.snapshot()
	if got[0][0] != '+' || got[1] != "-"+got[0][1:] || got[2][0] != '+' || got[2][1:] == got[0][1:] {
		t.Errorf("onRun: %v", got)
	}
}

func TestLogsNeverContainPassword(t *testing.T) {
	t.Parallel()
	var logs syncBuffer
	o, r := options(t), &runs{}
	o.FFmpeg, o.Log = script(t, `echo "gagal membuka $*" >&2; printf 'tanpa baris baru rtsp://admin:KODE@h/2' >&2; exit 1`),
		slog.New(slog.NewTextHandler(&logs, nil))
	stop := start(t, "rtsp://admin:KODE@10.0.0.9/ch1", o, r)
	waitFor(t, 10*time.Second, "log ffmpeg", func() bool { return strings.Contains(logs.String(), "tanpa baris baru") })
	stop()
	if s := logs.String(); strings.Contains(s, "KODE") || !strings.Contains(s, "***@10.0.0.9") {
		t.Errorf("log: %s", s)
	}
}

// Gambar diam berbitrate rendah: tanpa flush, FFmpeg menahan ratusan KB di memori.
func TestLowBitrateReachesDisk(t *testing.T) {
	port := freePort(t)
	t.Setenv("FAKECAM_SOURCE", "color=c=black:")
	url, _ := fakeCamera(t, "h264", "none", port)
	o := options(t)
	o.SegmentSeconds = 300
	start(t, url, o, &runs{})
	waitFor(t, 20*time.Second, "file rekaman", func() bool { return len(segments(t, o)) == 1 })
	time.Sleep(8 * time.Second)
	file := segments(t, o)[0]
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", file).CombinedOutput()
	seconds, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds < 3 {
		t.Fatalf("yang sudah ada di disk hanya %.1f detik (%v: %s)", seconds, err, out)
	}
}

func TestOnErrorRedacted(t *testing.T) {
	t.Parallel()
	o, r := options(t), &runs{}
	o.FFmpeg = script(t, `echo "method DESCRIBE failed: 401 rtsp://admin:KODE@10.0.0.9/ch1" >&2; exit 1`)
	got := make(chan string, 100)
	o.OnError = func(id int64, msg string) {
		if id == 7 {
			got <- msg
		}
	}
	start(t, "rtsp://admin:KODE@10.0.0.9/ch1", o, r)
	select {
	case msg := <-got:
		if strings.Contains(msg, "KODE") || !strings.Contains(msg, "401 rtsp://***@10.0.0.9") {
			t.Errorf("pesan: %s", msg)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("tidak ada laporan error")
	}
}
