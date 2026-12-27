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
