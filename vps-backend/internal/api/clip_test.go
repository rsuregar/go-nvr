package api

import (
	"crypto/md5"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// mp4 membuat segmen asli: keyframe tiap detik, bersuara AAC, seperti hasil agen.
func mp4(t *testing.T, seconds int, encoder string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "s.mp4")
	args := []string{"-nostdin", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=64x64:rate=10",
		"-f", "lavfi", "-i", "sine=sample_rate=16000",
		"-t", strconv.Itoa(seconds), "-c:v", encoder, "-preset", "ultrafast", "-g", "10", "-pix_fmt", "yuv420p", "-c:a", "aac"}
	if encoder == "libx265" {
		args = append(args, "-tag:v", "hvc1", "-x265-params", "log-level=error")
	}
	if msg, err := exec.Command("ffmpeg", append(args, out)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, msg)
	}
	data, err := os.ReadFile(out)
	must(t, err)
	return string(data)
}

func (e *edgeEnv) recordingAt(uid, startedAt string, ms int, data string) {
	e.t.Helper()
	sum := md5.Sum([]byte(data))
	e.upload(segment{[]byte(data), map[string]any{
		"segment_uid": strings.Repeat(uid, 32), "camera_id": e.cam, "started_at": startedAt,
		"duration_ms": ms, "size": len(data), "md5": hex.EncodeToString(sum[:]),
	}})
}

// probe membaca durasi, codec video, dan tag-nya dari balasan.
func probe(t *testing.T, res *httptest.ResponseRecorder) (seconds float64, codec string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "klip.mp4")
	must(t, os.WriteFile(path, res.Body.Bytes(), 0o600))
	read := func(args ...string) string {
		out, err := exec.Command("ffprobe", append(append([]string{"-v", "error", "-of", "csv=p=0"}, args...), path)...).Output()
		must(t, err)
		return strings.TrimSpace(string(out))
	}
	seconds, err := strconv.ParseFloat(read("-show_entries", "format=duration"), 64)
	must(t, err)
	return seconds, read("-select_streams", "v:0", "-show_entries", "stream=codec_name,codec_tag_string")
}

func TestClip(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	w.srv.ClipDir = dir
	four := mp4(t, 4, "libx264")
	// 00:00-00:04 dan 00:04-00:08 bersambung; 00:10-00:14 didahului dua detik kosong.
	w.recordingAt("1", "2026-12-27T01:00:00Z", 4000, four)
	w.recordingAt("2", "2026-12-27T01:00:04Z", 4000, four)
	w.recordingAt("3", "2026-12-27T01:00:10Z", 4000, four)

	clip := func(role, query string) *httptest.ResponseRecorder {
		t.Helper()
		res := w.do("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/clip?"+query, nil, w.as[role])
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: file sementara tertinggal: %v", query, left)
		}
		return res
	}
	length := func(what string, res *httptest.ResponseRecorder, want float64, gap string) {
		t.Helper()
		if res.Code != 200 {
			t.Fatalf("%s: %d %s", what, res.Code, res.Body)
		}
		if got, _ := probe(t, res); got < want-1 || got > want+1 {
			t.Errorf("%s: %.1f dtk, mau %.0f", what, got, want)
		}
		if got := res.Header().Get("X-Clip-Gap-Seconds"); got != gap {
			t.Errorf("%s: jeda %q, mau %q", what, got, gap)
		}
	}

	res := clip("unduhA", "start=2026-12-27T01:00:01Z&duration=5")
	length("lintas segmen", res, 5, "")
	if got := res.Header().Get("Content-Disposition"); got != `attachment; filename="gerbang-20261227-080001-klip.mp4"` {
		t.Errorf("nama file: %q", got)
	}
	if got := res.Header().Get("Content-Type"); got != "video/mp4" {
		t.Errorf("jenis: %q", got)
	}
	length("melewati jeda", clip("super", "start=2026-12-27T01:00:06Z&duration=6"), 4, "2")
	length("rekaman habis", clip("super", "start=2026-12-27T01:00:12Z&duration=60"), 2, "58")

	w.want(clip("super", "start=2026-12-27T03:00:00Z&duration=60"), 404, `{"error":"no_recording"}`)
	for _, bad := range []string{"", "start=kemarin&duration=60", "start=2026-12-27T01:00:00Z&duration=0",
		"start=2026-12-27T01:00:00Z&duration=301", "start=2026-12-27T01:00:00Z"} {
		w.want(clip("super", bad), 400, `{"error":"invalid_request"}`)
	}

	const ok = "start=2026-12-27T01:00:00Z&duration=2"
	for role, code := range map[string]int{"anonim": 401, "viewerA": 403, "kameraA1": 403, "tv": 403, "adminB": 404} {
		if got := clip(role, ok); got.Code != code {
			t.Errorf("%s: %d, mau %d", role, got.Code, code)
		}
	}

	w.srv.clips.Store(2) // dua klip lain sedang disusun
	w.want(clip("super", ok), 429, `{"error":"clip_busy"}`)
	w.srv.clips.Store(0)

	w.fake.Fail(500)
	w.want(clip("super", ok), 502, `{"error":"drive_unavailable"}`)
	w.fake.Fail(0)
	length("jatah kembali sesudah gagal", clip("super", ok), 2, "")
	if n := w.srv.clips.Load(); n != 0 {
		t.Errorf("jatah klip tidak kembali: %d", n)
	}
}

// Safari dan iPhone hanya memutar H.265 bertanda hvc1.
func TestClipHEVC(t *testing.T) {
	w := newWorld(t)
	two := mp4(t, 2, "libx265")
	w.recordingAt("4", time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC).Format(time.RFC3339), 2000, two)
	res := w.do("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/clip?start=2026-12-27T02:00:00Z&duration=2", nil, w.as["super"])
	if res.Code != 200 {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if _, codec := probe(t, res); codec != "hevc,hvc1" {
		t.Errorf("codec: %q", codec)
	}
}

// Waktu mulai segmen dibulatkan ke detik, jadi sambungan bisa bertumpuk atau renggang kurang
// dari satu detik. Itu rekaman yang bersambung: tidak boleh tersendat dan tidak dihitung jeda.
func TestClipSubSecondJoins(t *testing.T) {
	w := newWorld(t)
	four := mp4(t, 4, "libx264")
	w.recordingAt("1", "2026-12-27T01:00:00Z", 4000, four)
	w.recordingAt("2", "2026-12-27T01:00:03.500Z", 4000, four)
	w.recordingAt("3", "2026-12-27T01:00:08.700Z", 4000, four)
	res := w.do("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/clip?start=2026-12-27T01:00:00Z&duration=12", nil, w.as["super"])
	if res.Code != 200 {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if got := res.Header().Get("X-Clip-Gap-Seconds"); got != "" {
		t.Errorf("jeda palsu: %q", got)
	}
	path := filepath.Join(t.TempDir(), "klip.mp4")
	must(t, os.WriteFile(path, res.Body.Bytes(), 0o600))
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=dts_time", "-of", "csv=p=0", path).Output()
	must(t, err)
	var last float64
	lines := strings.Fields(string(out))
	for i, line := range lines {
		dts, err := strconv.ParseFloat(strings.TrimSuffix(line, ","), 64)
		must(t, err)
		if i > 0 && dts-last < 0.05 { // 10 gambar per detik: jarak wajarnya 0,1
			t.Fatalf("gambar %d berjarak %.3f dtk dari sebelumnya", i, dts-last)
		}
		last = dts
	}
	if len(lines) != 120 {
		t.Errorf("%d gambar, mau 120", len(lines))
	}
}

// slowClient menahan tulisan pertama, seperti unduhan di jaringan lambat.
type slowClient struct {
	*httptest.ResponseRecorder
	started, finish chan struct{}
	once            sync.Once
}

func (c *slowClient) Write(b []byte) (int, error) {
	c.once.Do(func() { close(c.started); <-c.finish })
	return c.ResponseRecorder.Write(b)
}

func TestClipFreesSlotWhileSending(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	w.srv.ClipDir = dir
	w.recordingAt("1", "2026-12-27T01:00:00Z", 4000, mp4(t, 4, "libx264"))
	req := httptest.NewRequest("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/clip?start=2026-12-27T01:00:00Z&duration=4", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	w.as["super"](req)
	slow := &slowClient{ResponseRecorder: httptest.NewRecorder(), started: make(chan struct{}), finish: make(chan struct{})}
	done := make(chan struct{})
	go func() { defer close(done); w.h.ServeHTTP(slow, req) }()
	select {
	case <-slow.started:
	case <-done:
		t.Fatalf("selesai tanpa mengirim: %d %s", slow.Code, slow.Body)
	}
	if n := w.srv.clips.Load(); n != 0 {
		t.Errorf("jatah masih dipegang selama mengirim: %d", n)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("file sementara masih ada selama mengirim: %v", left)
	}
	close(slow.finish)
	<-done
	if seconds, _ := probe(t, slow.ResponseRecorder); seconds < 3 {
		t.Errorf("isi terpotong: %.1f dtk", seconds)
	}
}

// Sisa folder klip dari server yang mati mendadak dibersihkan saat mulai.
func TestRemoveStaleClips(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "cctv-klip-123"), 0o700))
	must(t, os.WriteFile(filepath.Join(dir, "cctv-klip-123", "out.mp4"), []byte("x"), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "lain.txt"), []byte("x"), 0o600))
	RemoveStaleClips(dir)
	left, err := os.ReadDir(dir)
	must(t, err)
	if len(left) != 1 || left[0].Name() != "lain.txt" {
		t.Errorf("tersisa: %v", left)
	}
}

// Berkas dari STB yang bukan MP4 tidak diserahkan ke FFmpeg untuk ditebak jenisnya.
func TestClipIgnoresOtherFormats(t *testing.T) {
	w := newWorld(t)
	out := filepath.Join(t.TempDir(), "s.ts")
	if msg, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x64:rate=10",
		"-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-f", "mpegts", out).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, msg)
	}
	data, err := os.ReadFile(out)
	must(t, err)
	w.recordingAt("5", "2026-12-27T01:00:00Z", 2000, string(data))
	w.want(w.do("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/clip?start=2026-12-27T01:00:00Z&duration=2", nil, w.as["super"]),
		404, `{"error":"no_recording"}`)
}
