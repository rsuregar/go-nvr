package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMobileLogin(t *testing.T) {
	e := newEnv(t)
	login := func(client, pw string) *httptest.ResponseRecorder {
		return e.do("POST", "/api/auth/login", map[string]string{"email": adminEmail, "password": pw, "client": client, "device_name": "HP Budi"},
			header("User-Agent", "okhttp/4"))
	}
	res := login("mobile", password)
	var out struct{ Token string }
	must(t, json.Unmarshal(res.Body.Bytes(), &out))
	if res.Code != 200 || out.Token == "" || len(res.Result().Cookies()) != 0 {
		t.Fatalf("%d %s %v", res.Code, res.Body, res.Result().Cookies())
	}
	app := header("Authorization", "Bearer "+out.Token)
	devices := e.do("GET", "/api/me/devices", nil, app)
	if !strings.Contains(devices.Body.String(), `"kind":"mobile","device_name":"HP Budi"`) {
		t.Errorf("daftar perangkat: %s", devices.Body)
	}
	// TV memasang lewat kode, bukan sandi; jenis lain tidak dikenal.
	e.want(login("tv", password), 400, `{"error":"invalid_request"}`)
	e.want(login("apa", password), 400, `{"error":"invalid_request"}`)
	e.want(login("mobile", "salah"), 401, `{"error":"invalid_login"}`)

	// Berlaku 90 hari sejak terakhir dipakai, bukan 7 hari seperti web.
	for _, step := range []time.Duration{60, 89} {
		e.now = e.now.Add(step * 24 * time.Hour)
		if got := e.do("GET", "/api/me", nil, app); got.Code != 200 {
			t.Fatalf("sesudah %d hari: %d", step, got.Code)
		}
	}
	e.now = e.now.Add(91 * 24 * time.Hour)
	e.want(e.do("GET", "/api/me", nil, app), 401, `{"error":"unauthenticated"}`)
}

func TestSnapshot(t *testing.T) {
	w := newWorld(t)
	old := mp4(t, 2, "libx264")
	w.recordingAt("1", "2026-12-27T01:00:00Z", 2000, old)
	snap := func(role string, cam int64) *httptest.ResponseRecorder {
		return w.do("GET", "/api/cameras/"+strconv.FormatInt(cam, 10)+"/snapshot", nil, w.as[role])
	}
	// w.rec (bukan video, lebih baru) dibuat oleh newWorld: tanpa gambar, bukan galat server.
	w.want(snap("super", w.a1), 404, `{"error":"no_recording"}`)
	w.recordingAt("2", "2026-12-27T18:00:00Z", 2000, mp4(t, 2, "libx265"))

	for role, code := range map[string]int{"super": 200, "viewerA": 200, "tv": 200, "kameraA1": 200, "adminB": 404, "anonim": 401} {
		res := snap(role, w.a1)
		if res.Code != code {
			t.Errorf("%s: %d %s, mau %d", role, res.Code, res.Body, code)
		}
		if code == 200 && (res.Header().Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(res.Body.String(), "\xff\xd8")) {
			t.Errorf("%s: bukan JPEG: %v", role, res.Header())
		}
	}
	w.want(snap("super", w.a2), 404, `{"error":"no_recording"}`)

	// Disimpan di memori: Drive tidak ditanya lagi selama rekaman terbarunya sama.
	w.fake.Fail(500)
	if res := snap("super", w.a1); res.Code != 200 {
		t.Errorf("tidak disimpan: %d %s", res.Code, res.Body)
	}
	w.fake.Fail(0)
	w.recordingAt("3", "2026-12-27T19:00:00Z", 2000, old)
	w.fake.Fail(500)
	w.want(snap("super", w.a1), 502, `{"error":"drive_unavailable"}`)
}

// Hanya awal rekaman yang diambil dari Drive; itu cukup karena STB menyimpan segmen ber-faststart.
func TestSnapshotReadsOnlyTheStart(t *testing.T) {
	w := newWorld(t)
	big := filepath.Join(t.TempDir(), "big.mp4")
	if msg, err := exec.Command("ffmpeg", "-nostdin", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x480:rate=10", "-vf", "noise=alls=80:allf=t", "-t", "3",
		"-c:v", "libx264", "-preset", "ultrafast", "-qp", "0", "-pix_fmt", "yuv420p", "-movflags", "+faststart", big).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, msg)
	}
	data, err := os.ReadFile(big)
	must(t, err)
	if len(data) <= snapshotBytes {
		t.Fatalf("rekaman uji terlalu kecil: %d", len(data))
	}
	w.recordingAt("1", "2026-12-27T18:00:00Z", 3000, string(data))
	res := w.do("GET", "/api/cameras/"+strconv.FormatInt(w.a1, 10)+"/snapshot", nil, w.as["super"])
	if res.Code != 200 || !strings.HasPrefix(res.Body.String(), "\xff\xd8") {
		t.Fatalf("%d %.80q", res.Code, res.Body.String())
	}
}
