package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

func TestLiveAuth(t *testing.T) {
	w := newWorld(t)
	auth := func(role, uri string, code int) {
		t.Helper()
		got := w.do("GET", "/api/live/auth", nil, w.as[role], header("X-Forwarded-Uri", uri))
		if got.Code != code {
			t.Errorf("%s %q: %d, mau %d", role, uri, got.Code, code)
		}
	}
	const a1 = "/live/gedung-1/gerbang/index.m3u8"
	auth("anonim", a1, 401)
	for _, role := range []string{"super", "adminA", "viewerA", "unduhA", "kameraA1", "tv"} {
		auth(role, a1, 200)
	}
	auth("adminB", a1, 404)
	auth("viewerA", a1+"?_HLS_msn=3&_HLS_part=1", 200)
	auth("viewerA", "/live/gedung-1/gerbang/video1_stream.m3u8", 200)
	auth("viewerA", "/live/gedung-1/gerbang_h264/a1b2_seg7.mp4", 200)
	auth("viewerA", "/webrtc/gedung-1/gerbang/whep", 200)
	auth("viewerA", "/webrtc/gedung-1/gerbang_h264/whep/0b9d-11", 200)
	auth("kameraA1", "/live/gedung-1/a2/index.m3u8", 404)
	auth("viewerA", "/live/gedung-2/lobi/index.m3u8", 404)

	for _, uri := range []string{"", "/", "/api/users",
		"/live/gedung-1/gerbang", "/live/gedung-1/gerbang/", "/live/gedung-1/gerbang/x.html",
		"/live/gedung-1/gerbang/../a2/index.m3u8", "/live/gedung-1/gerbang%2F..%2Fa2/index.m3u8",
		"/live/gedung-1/gerbang/%2e%2e/index.m3u8", "/live//gedung-1/gerbang/index.m3u8",
		"/live/gedung-1/gerbang_h264_h264/index.m3u8", "/live/gedung-2/gerbang/index.m3u8",
		"/webrtc/gedung-1/gerbang/whip", "/webrtc/gedung-1/gerbang/publish", "/webrtc/gedung-1/gerbang/whep/a/b",
		"/webrtc/gedung-1/gerbang/index.m3u8"} {
		auth("super", uri, 404)
	}

	cam, err := w.srv.Store.CameraByID(ctx, w.a1)
	must(t, err)
	cam.IsActive = false
	must(t, w.srv.Store.UpdateCamera(ctx, cam))
	auth("super", a1, 404) // kamera nonaktif tidak disiarkan
}

func TestMediaMTXAuth(t *testing.T) {
	w := newWorld(t)
	w.srv.Cfg.LivePublishURL = "rtsp://10.10.0.1:8554"
	setIP := func(id int64, ip string) {
		ws, err := w.srv.Store.WorkspaceByID(ctx, id)
		must(t, err)
		ws.WireGuardIP = ip
		must(t, w.srv.Store.UpdateWorkspace(ctx, ws))
	}
	from := func(addr string) opt { return func(r *http.Request) { r.RemoteAddr = addr } }
	local := from("127.0.0.1:40000")
	ask := func(ip, action, path, protocol string, code int, opts ...opt) {
		t.Helper()
		if len(opts) == 0 {
			opts = []opt{local}
		}
		body := map[string]any{"ip": ip, "action": action, "path": path, "protocol": protocol}
		if got := w.do("POST", "/api/live/mediamtx-auth", body, opts...); got.Code != code {
			t.Errorf("%s %s %s %s: %d, mau %d", ip, action, path, protocol, got.Code, code)
		}
	}
	// Sebelum IP diisi tidak ada yang boleh menyiarkan.
	ask("10.10.0.11", "publish", "gedung-1/gerbang", "rtsp", 401)
	ask("", "publish", "gedung-1/gerbang", "rtsp", 401)
	setIP(w.a, "10.10.0.11")
	setIP(w.b, "10.10.0.12")

	ask("10.10.0.11", "publish", "gedung-1/gerbang", "rtsp", 200)
	ask("10.10.0.12", "publish", "gedung-2/lobi", "rtsp", 200)
	ask("10.10.0.11", "publish", "gedung-2/lobi", "rtsp", 401) // STB gedung lain
	ask("10.10.0.99", "publish", "gedung-1/gerbang", "rtsp", 401)
	ask("10.10.0.11", "publish", "gedung-1/tidak-ada", "rtsp", 401)
	ask("10.10.0.11", "publish", "gedung-1/gerbang", "webrtc", 401)
	ask("10.10.0.11", "publish", "gedung-1/gerbang_h264", "rtsp", 401)
	ask("127.0.0.1", "publish", "gedung-1/gerbang_h264", "rtsp", 200)
	ask("10.10.0.1", "publish", "gedung-1/gerbang_h264", "rtsp", 200)
	ask("127.0.0.1", "read", "gedung-1/gerbang", "hls", 200)
	ask("::1", "read", "gedung-1/gerbang", "webrtc", 200)
	ask("10.10.0.1", "read", "gedung-1/gerbang", "rtsp", 200)
	ask("10.10.0.11", "read", "gedung-1/gerbang", "rtsp", 401) // STB tidak boleh menonton
	ask("8.8.8.8", "playback", "gedung-1/gerbang", "hls", 401)
	ask("127.0.0.1", "api", "", "", 401)
	// Hanya MediaMTX di mesin ini yang boleh bertanya.
	ask("127.0.0.1", "read", "gedung-1/gerbang", "hls", 401, from("192.0.2.7:1"))
	ask("127.0.0.1", "read", "gedung-1/gerbang", "hls", 401, local, header("X-Forwarded-For", "8.8.8.8"))

	cam, err := w.srv.Store.CameraByID(ctx, w.a1)
	must(t, err)
	cam.IsActive = false
	must(t, w.srv.Store.UpdateCamera(ctx, cam))
	ask("10.10.0.11", "publish", "gedung-1/gerbang", "rtsp", 401)
}

// Setiap perubahan yang bisa mengurangi hak memutus penonton WebRTC.
func TestKickViewers(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	var kicked []string
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if id, ok := strings.CutPrefix(r.URL.Path, "/v3/webrtcsessions/kick/"); ok && r.Method == "POST" {
			kicked = append(kicked, id)
			return
		}
		page := r.URL.Query().Get("page")
		n, _ := strconv.Atoi(page)
		io.WriteString(rw, fmt.Sprintf(`{"pageCount":2,"items":[{"id":"s%d"}]}`, n+1))
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI = mtx.URL

	check := func(what, method, path string, body any, as opt) {
		t.Helper()
		mu.Lock()
		kicked = nil
		mu.Unlock()
		res := w.do(method, path, body, as)
		if res.Code >= 300 {
			t.Fatalf("%s: %d %s", what, res.Code, res.Body)
		}
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(kicked, []string{"s1", "s2"}) {
			t.Errorf("%s: diputus %v", what, kicked)
		}
	}
	super := w.as["super"]
	guest, err := w.srv.Store.CreateUser(ctx, store.User{Name: "Tamu", Email: "tamu@contoh.id", PasswordHash: "x"})
	must(t, err)
	check("beri izin", "PUT", "/api/permissions", map[string]any{"email": "tamu@contoh.id", "camera_id": w.a1}, super)
	check("cabut izin", "DELETE", fmt.Sprintf("/api/permissions?user_id=%d&camera_id=%d", guest, w.a1), nil, super)
	group := w.addGroup("Parkir", w.a1)
	path := fmt.Sprintf("/api/groups/%d", group)
	check("beri izin kelompok", "PUT", "/api/permissions", map[string]any{"email": "tamu@contoh.id", "group_id": group}, super)
	check("cabut izin kelompok", "DELETE", fmt.Sprintf("/api/permissions?user_id=%d&group_id=%d", guest, group), nil, super)
	check("ubah isi kelompok", "PATCH", path, map[string]any{"camera_ids": []int64{}}, super)
	check("hapus kelompok", "DELETE", path, nil, super)
	check("ubah user", "PATCH", fmt.Sprintf("/api/users/%d", guest), map[string]any{"disabled": true}, super)
	check("hapus user", "DELETE", fmt.Sprintf("/api/users/%d", guest), nil, super)

	sessionID := func(userID int64) int64 {
		w.newSession(userID, "tv")
		list, err := w.srv.Store.Sessions(ctx, userID, w.now)
		must(t, err)
		return list[0].ID
	}
	mine := sessionID(w.ids["viewerA"])
	check("cabut perangkat sendiri", "DELETE", fmt.Sprintf("/api/me/devices/%d", mine), nil, w.as["viewerA"])
	other := sessionID(w.ids["unduhA"])
	check("cabut perangkat user", "DELETE", fmt.Sprintf("/api/users/%d/devices/%d", w.ids["unduhA"], other), nil, super)
	check("logout", "POST", "/api/auth/logout", nil, w.newSession(w.ids["viewerA"], "web"))
	check("nonaktifkan kamera", "PATCH", fmt.Sprintf("/api/cameras/%d", w.a2), map[string]any{"is_active": false}, super)
	check("hapus kamera", "DELETE", fmt.Sprintf("/api/cameras/%d", w.a2), nil, super)

	var empty struct{ ID int64 }
	res := w.do("POST", "/api/workspaces", map[string]any{"slug": "kosong", "name": "K"}, super)
	must(t, json.Unmarshal(res.Body.Bytes(), &empty))
	check("hapus gedung", "DELETE", fmt.Sprintf("/api/workspaces/%d", empty.ID), nil, super)

	mtx.Close() // MediaMTX mati tidak menggagalkan perubahannya
	w.want(w.do("DELETE", fmt.Sprintf("/api/permissions?user_id=%d&camera_id=%d", w.ids["kameraA1"], w.a1), nil, super), 204, "")
}

func TestWorkspaceLiveSettings(t *testing.T) {
	w := newWorld(t)
	super := w.as["super"]
	url := fmt.Sprintf("/api/workspaces/%d", w.a)
	w.want(w.do("PATCH", url, map[string]any{"wireguard_ip": "10.10.0.300"}, super), 400, `{"error":"invalid_ip"}`)
	w.want(w.do("PATCH", url, map[string]any{"wireguard_ip": "abc"}, super), 400, `{"error":"invalid_ip"}`)
	w.want(w.do("PATCH", url, map[string]any{"wireguard_ip": "10.10.0.11"}, super), 204, "")
	if got := w.list("/api/workspaces", "super", "wireguard_ip"); !slices.Equal(got, []string{"10.10.0.11"}) {
		t.Errorf("super: %v", got)
	}
	if got := w.list("/api/workspaces", "adminA", "wireguard_ip"); len(got) != 0 {
		t.Errorf("adminA melihat IP: %v", got)
	}
	// Dua gedung tidak boleh berbagi IP: STB yang satu bisa menyiarkan ke yang lain.
	w.want(w.do("PATCH", fmt.Sprintf("/api/workspaces/%d", w.b), map[string]any{"wireguard_ip": "10.10.0.11"}, super), 409, `{"error":"ip_taken"}`)
	w.want(w.do("POST", "/api/workspaces", map[string]any{"slug": "c", "name": "C", "wireguard_ip": "10.10.0.11"}, super), 409, `{"error":"ip_taken"}`)

	config := func() string { return w.do("GET", "/api/edge/config", nil, w.key).Body.String() }
	if strings.Contains(config(), "live_url") {
		t.Errorf("live_url tanpa LIVE_PUBLISH_URL: %s", config())
	}
	w.srv.Cfg.LivePublishURL = "rtsp://10.10.0.1:8554"
	if !strings.Contains(config(), `"live_url":"rtsp://10.10.0.1:8554/gedung-1"`) {
		t.Errorf("config: %s", config())
	}
	w.want(w.do("PATCH", url, map[string]any{"wireguard_ip": ""}, super), 204, "")
	if got := w.list("/api/workspaces", "super", "wireguard_ip"); len(got) != 0 {
		t.Errorf("tidak terhapus: %v", got)
	}
}

// STB hanya menyiarkan kamera yang sedang ditonton.
func TestEdgeLive(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	sessions := `[]`
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/v3/paths/get/") {
			io.WriteString(rw, `{"ready":true}`)
			return
		}
		fmt.Fprintf(rw, `{"pageCount":1,"items":%s}`, sessions)
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI = mtx.URL

	wanted := func(what string, want ...int64) {
		t.Helper()
		res := w.do("GET", "/api/edge/live", nil, w.key)
		var out struct{ Cameras []int64 }
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", what, res.Code, res.Body)
		}
		if !slices.Equal(out.Cameras, want) {
			t.Errorf("%s: %v, mau %v", what, out.Cameras, want)
		}
	}
	watch := func(role, uri string) {
		w.do("GET", "/api/live/auth", nil, w.as[role], header("X-Forwarded-Uri", uri))
	}
	wanted("belum ada penonton")
	watch("anonim", "/live/gedung-1/gerbang/index.m3u8")
	watch("adminB", "/live/gedung-1/gerbang/index.m3u8")
	wanted("yang ditolak tidak menyalakan apa pun")

	watch("viewerA", "/live/gedung-1/gerbang/index.m3u8")
	wanted("sedang ditonton", w.a1)
	watch("viewerA", "/live/gedung-1/a2_h264/index.m3u8")
	wanted("dua kamera", w.a1, w.a2)
	watch("adminB", "/live/gedung-2/lobi/index.m3u8")
	wanted("gedung lain tidak ikut", w.a1, w.a2)

	w.now = w.now.Add(31 * time.Second)
	wanted("penonton sudah pergi")

	// WebRTC hanya diperiksa saat tersambung; selama sesinya ada, kamera tetap disiarkan.
	mu.Lock()
	sessions = `[{"id":"s1","path":"gedung-1/a2_h264","state":"read"},{"id":"s2","path":"gedung-1/gerbang","state":"publish"}]`
	mu.Unlock()
	w.now = w.now.Add(5 * time.Second)
	wanted("sesi WebRTC masih menonton", w.a2)

	// Daftar penonton tidak terbaca: STB diminta bertahan, bukan mematikan siaran.
	mtx.Close()
	w.want(w.do("GET", "/api/edge/live", nil, w.key), 503, `{"error":"media_unavailable"}`)
	w.want(w.do("GET", "/api/edge/live", nil, w.as["super"]), 401, "")
}

func TestCamerasLiveStatus(t *testing.T) {
	w := newWorld(t)
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v3/paths/list") {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(rw, `{"pageCount":1,"items":[{"name":"gedung-1/gerbang","ready":true},{"name":"gedung-1/a2_h264","ready":true},{"name":"gedung-2/lobi","ready":false}]}`)
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI = mtx.URL

	res := w.do("GET", fmt.Sprintf("/api/workspaces/%d/cameras", w.a), nil, w.as["viewerA"])
	if res.Code != 200 {
		t.Fatalf("cameras: %d %s", res.Code, res.Body.String())
	}
	var cams []struct {
		Code string `json:"code"`
		Live bool   `json:"live"`
	}
	must(t, json.Unmarshal(res.Body.Bytes(), &cams))
	got := map[string]bool{}
	for _, c := range cams {
		got[c.Code] = c.Live
	}
	if !got["gerbang"] || !got["a2"] {
		t.Fatalf("expected gerbang and a2 live=true, got %+v", got)
	}
}

func TestCamerasDirectLiveFlag(t *testing.T) {
	w := newWorld(t)
	w.want(w.do("PATCH", fmt.Sprintf("/api/workspaces/%d", w.a), map[string]any{"wireguard_ip": "10.10.0.11"}, w.as["super"]), 204, "")
	w.srv.Cfg.DirectLive = true

	res := w.do("GET", fmt.Sprintf("/api/workspaces/%d/cameras", w.a), nil, w.as["viewerA"])
	if res.Code != 200 {
		t.Fatalf("cameras: %d %s", res.Code, res.Body.String())
	}
	var cams []struct {
		Code       string `json:"code"`
		DirectLive bool   `json:"direct_live"`
	}
	must(t, json.Unmarshal(res.Body.Bytes(), &cams))
	if len(cams) == 0 || !cams[0].DirectLive {
		t.Fatalf("expected direct_live=true on WireGuard workspace without agent, got %+v", cams)
	}
}

func TestDirectLiveFFmpegArgs(t *testing.T) {
	copyArgs := directLiveFFmpegArgs("rtsp://in", "rtsp://out", true)
	if !slices.Contains(copyArgs, "copy") || slices.Contains(copyArgs, "libx264") {
		t.Fatalf("expected copy args without libx264, got %v", copyArgs)
	}
	txArgs := directLiveFFmpegArgs("rtsp://in", "rtsp://out", false)
	if !slices.Contains(txArgs, "libx264") || !slices.Contains(txArgs, "-threads") {
		t.Fatalf("expected transcode args with libx264 and -threads 1, got %v", txArgs)
	}
}

// Permintaan pertama ditahan sampai STB mulai menyiarkan, supaya pemutar tidak langsung gagal.
func TestLiveAuthWaitsForPublisher(t *testing.T) {
	w := newWorld(t)
	var asked atomic.Int32
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/paths/get/gedung-1/gerbang" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if asked.Add(1) < 3 {
			http.NotFound(rw, r)
			return
		}
		io.WriteString(rw, `{"ready":true}`)
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI = mtx.URL
	auth := func() int {
		return w.do("GET", "/api/live/auth", nil, w.as["super"], header("X-Forwarded-Uri", "/live/gedung-1/gerbang_h264/index.m3u8")).Code
	}
	if code := auth(); code != 200 || asked.Load() != 3 {
		t.Errorf("menunggu: %d sesudah %d tanya", code, asked.Load())
	}
	// STB mati: ditolak, supaya pemutar tidak meminta transcode untuk siaran yang tidak ada.
	w.srv.LiveWait = time.Second
	asked.Store(-1000)
	took := func() time.Duration {
		began := time.Now()
		if code := auth(); code != 503 {
			t.Errorf("STB mati: %d", code)
		}
		return time.Since(began)
	}
	if d := took(); d < time.Second || d > 3*time.Second {
		t.Errorf("permintaan pertama menunggu %v", d)
	}
	// Sumber lain yang dicoba pemutar sesudahnya tidak ikut menunggu, supaya gagalnya cepat terlihat.
	if d := took(); d > 500*time.Millisecond {
		t.Errorf("permintaan berikutnya menunggu %v", d)
	}
	w.now = w.now.Add(time.Minute)
	if d := took(); d < time.Second {
		t.Errorf("semenit kemudian harus menunggu lagi, hanya %v", d)
	}
	// MediaMTX tidak bisa ditanya: biar ia sendiri yang menjawab permintaannya.
	mtx.Close()
	if code := auth(); code != 200 {
		t.Errorf("API MediaMTX mati: %d", code)
	}
}

// Hak yang dicabut selagi menunggu siaran: sesi WebRTC belum ada, jadi tidak ada yang bisa diputus.
func TestLiveAuthRechecksAfterWaiting(t *testing.T) {
	w := newWorld(t)
	var asked atomic.Int32
	mtx := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v3/paths/get/") {
			io.WriteString(rw, `{"pageCount":1,"items":[]}`)
			return
		}
		if asked.Add(1) == 1 {
			w.want(w.do("POST", "/api/auth/logout", nil, w.as["viewerA"]), 204, "")
			http.NotFound(rw, r)
			return
		}
		io.WriteString(rw, `{"ready":true}`)
	}))
	defer mtx.Close()
	w.srv.Cfg.MediaMTXAPI = mtx.URL
	got := w.do("GET", "/api/live/auth", nil, w.as["viewerA"], header("X-Forwarded-Uri", "/webrtc/gedung-1/gerbang/whep"))
	if got.Code != 401 {
		t.Errorf("sudah keluar selama menunggu: %d, mau 401", got.Code)
	}
}
