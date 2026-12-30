package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

func (e *env) created(path string, body any, as opt) (out struct {
	ID      int64  `json:"id"`
	EdgeKey string `json:"edge_key"`
}) {
	e.t.Helper()
	w := e.do("POST", path, body, as)
	if w.Code/100 != 2 {
		e.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	must(e.t, json.Unmarshal(w.Body.Bytes(), &out))
	return out
}

func TestWorkspaces(t *testing.T) {
	e := newEnv(t)
	admin := cookie(e.session())
	body := func(slug, name, zone string) map[string]any {
		return map[string]any{"slug": slug, "name": name, "timezone": zone}
	}
	config := func(key string) int {
		return e.do("GET", "/api/edge/config", nil, header("Authorization", "Bearer "+key)).Code
	}

	a := e.created("/api/workspaces", body("gedung-a", " Gedung A ", ""), admin)
	if a.ID == 0 || config(a.EdgeKey) != 200 {
		t.Fatalf("gedung baru: %+v", a)
	}
	for _, bad := range []struct {
		body map[string]any
		code int
		kind string
	}{
		{body("Gedung B", "B", ""), 400, "invalid_slug"},
		{body("b_c", "B", ""), 400, "invalid_slug"},
		{body("", "B", ""), 400, "invalid_slug"},
		{body("b", " ", ""), 400, "invalid_name"},
		{body("b", strings.Repeat("n", 151), ""), 400, "invalid_name"},
		{body("b", "B", "Mars/Olympus"), 400, "invalid_timezone"},
		{body("b", "B", "Local"), 400, "invalid_timezone"},
		{body("b", "B", "Factory"), 400, "invalid_timezone"},
		{body("b", "B", "posixrules"), 400, "invalid_timezone"},
		{body("b", "B", "localtime"), 400, "invalid_timezone"},
		{body("b", "B", "posix/Asia/Jakarta"), 400, "invalid_timezone"},
		{body("gedung-a", "B", ""), 409, "slug_taken"},
	} {
		e.want(e.do("POST", "/api/workspaces", bad.body, admin), bad.code, fmt.Sprintf(`{"error":"%s"}`, bad.kind))
	}

	url := fmt.Sprintf("/api/workspaces/%d", a.ID)
	fresh := e.created(url+"/edge-key", map[string]any{}, admin)
	if config(a.EdgeKey) != 401 || config(fresh.EdgeKey) != 200 {
		t.Error("kunci lama harus mati, kunci baru hidup")
	}
	e.want(e.do("POST", "/api/workspaces/999/edge-key", map[string]any{}, admin), 404, "")

	// slug tidak bisa diubah, kolom yang tidak dikirim tetap
	e.want(e.do("PATCH", url, map[string]any{"slug": "lain", "name": "Kantor"}, admin), 204, "")
	e.want(e.do("GET", "/api/workspaces", nil, admin), 200,
		fmt.Sprintf(`[{"id":%d,"slug":"gedung-a","name":"Kantor","timezone":"Asia/Jakarta","can_manage":true}]`, a.ID))
	e.want(e.do("PATCH", url, map[string]any{"timezone": "Mars/Olympus"}, admin), 400, "")
	e.want(e.do("PATCH", "/api/workspaces/999", map[string]any{"name": "x"}, admin), 404, "")

	beat := map[string]any{"disk_free": 5, "disk_total": 10, "queue": 2, "dropped": 1, "local_ips": []string{"10.0.0.9"}}
	e.want(e.do("POST", "/api/edge/heartbeat", beat, header("Authorization", "Bearer "+fresh.EdgeKey)), 200, "")
	node := func(online bool) {
		t.Helper()
		got := e.do("GET", "/api/workspaces", nil, admin).Body.String()
		want := fmt.Sprintf(`"node":{"online":%v,"last_seen_at":"2026-12-27T03:00:00Z","local_ips":["10.0.0.9"],"wireguard_ip":"","disk_free":5,"disk_total":10,"queue":2,"dropped":1,"bad":0}`, online)
		if !strings.Contains(got, want) {
			t.Errorf("node: %s", got)
		}
	}
	node(true)
	e.now = e.now.Add(151 * time.Second)
	node(false)

	cam := e.created(url+"/cameras", map[string]any{"code": "k1", "name": "K", "rtsp_url": "rtsp://10.0.0.2/x"}, admin)
	e.want(e.do("DELETE", url, nil, admin), 409, `{"error":"has_cameras"}`)
	node(false)       // penolakan tidak menghapus apa pun
	beat["queue"] = 0 // STB hidup lagi dan antreannya kosong: kamera tanpa rekaman boleh dihapus
	e.want(e.do("POST", "/api/edge/heartbeat", beat, header("Authorization", "Bearer "+fresh.EdgeKey)), 200, "")
	e.want(e.do("DELETE", fmt.Sprintf("/api/cameras/%d", cam.ID), nil, admin), 204, "")
	e.want(e.do("DELETE", url, nil, admin), 204, "")
	e.want(e.do("DELETE", url, nil, admin), 404, "")
}

func TestCameras(t *testing.T) {
	w := newWorld(t)
	admin := w.as["adminA"]
	url := fmt.Sprintf("/api/workspaces/%d/cameras", w.a)
	body := func(code, name, rtsp, sub string) map[string]any {
		return map[string]any{"code": code, "name": name, "rtsp_url": rtsp, "rtsp_sub_url": sub}
	}
	const rtsp = "rtsp://admin:K@DE/x@192.168.1.20:554/h264/ch1/main/av_stream"

	cam := w.created(url, body("pintu-1", " Pintu ", rtsp, ""), admin)
	path := fmt.Sprintf("/api/cameras/%d", cam.ID)
	for _, bad := range []struct {
		body map[string]any
		kind string
	}{
		{body("A_1", "n", rtsp, ""), "invalid_code"},
		{body("", "n", rtsp, ""), "invalid_code"},
		{body("x", "", rtsp, ""), "invalid_name"},
		{body("x", "n", "http://10.0.0.2/a", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp:///tanpa-host", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://user@", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://10.0.0.2/a b", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://10.0.0.2/a\n", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://10.0.0.2/"+strings.Repeat("a", 500), ""), "invalid_rtsp_url"},
		{body("x", "n", rtsp, "ftp://x"), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://127.0.0.1:554/ch1/main", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://[::1]:554/ch1/main", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://localhost:554/ch1/main", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://169.254.169.254/latest/meta-data", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://0.0.0.0:554/ch1/main", ""), "invalid_rtsp_url"},
		{body("x", "n", "rtsp://192.168.1.20:99999/ch1/main", ""), "invalid_rtsp_url"},
	} {
		w.want(w.do("POST", url, bad.body, admin), 400, fmt.Sprintf(`{"error":"%s"}`, bad.kind))
	}
	w.want(w.do("POST", url, body("pintu-1", "Dobel", rtsp, ""), admin), 409, `{"error":"code_taken"}`)

	w.want(w.do("PATCH", path, map[string]any{"code": "ganti", "name": "Lobi", "rtsp_sub_url": "rtsp://10.0.0.9/sub", "is_active": false}, admin), 204, "")
	got, err := w.srv.Store.CameraByID(ctx, cam.ID)
	must(t, err)
	if got.Code != "pintu-1" || got.Name != "Lobi" || got.RTSPURL != rtsp || got.RTSPSubURL != "rtsp://10.0.0.9/sub" || got.IsActive {
		t.Errorf("ubah: %+v", got)
	}
	w.want(w.do("PATCH", path, map[string]any{"rtsp_url": ""}, admin), 400, "")

	// status dari heartbeat: codec untuk semua yang boleh melihat, error hanya untuk pengelola
	must(t, w.srv.Store.SaveCameraStatus(ctx, w.a, w.a1, store.CameraStatus{MainCodec: "hevc", LastError: "putus", LastRecordingAt: w.now}))
	for role, lastError := range map[string]int{"adminA": 1, "viewerA": 0} {
		if got := w.list(url, role, "last_error"); len(got) != lastError {
			t.Errorf("last_error untuk %s: %v", role, got)
		}
		if got := w.list(url, role, "recording"); !slices.Equal(got, []string{"true"}) {
			t.Errorf("recording untuk %s: %v", role, got)
		}
		if got := w.list(url, role, "main_codec"); !slices.Equal(got, []string{"hevc"}) {
			t.Errorf("codec untuk %s: %v", role, got)
		}
	}
	w.now = w.now.Add(4 * time.Minute)
	if got := w.list(url, "adminA", "recording"); len(got) != 0 {
		t.Errorf("masih dianggap merekam: %v", got)
	}

	// hapus: punya rekaman -> nonaktif; STB pernah merekam dalam masa simpan -> nonaktif; selain itu hapus
	del := func(id int64, code int, body string) {
		t.Helper()
		w.want(w.do("DELETE", fmt.Sprintf("/api/cameras/%d", id), nil, w.as["super"]), code, body)
	}
	del(w.a1, 200, `{"deactivated":true}`)
	if v, err := w.srv.Store.CameraByID(ctx, w.a1); err != nil || v.IsActive {
		t.Errorf("a1: %+v %v", v, err)
	}
	must(t, w.srv.Store.SaveCameraStatus(ctx, w.a, w.a2, store.CameraStatus{LastRecordingAt: w.now}))
	w.now = w.now.Add(29 * 24 * time.Hour)
	w.as["super"] = w.newSession(w.ids["super"], "web")
	del(w.a2, 200, `{"deactivated":true}`) // rekaman bisa masih ada di STB
	w.now = w.now.Add(2 * 24 * time.Hour)
	del(w.a2, 204, "")
	del(cam.ID, 204, "")
	del(cam.ID, 404, "")
}

// STB yang mati atau masih mengantre bisa memegang rekaman yang belum dikenal server.
func TestDeleteCameraKeepsFootageOnSTB(t *testing.T) {
	w := newWorld(t)
	for i, c := range []struct {
		name  string
		seen  time.Duration
		queue int
		code  int
		body  string
	}{
		{"mati lama", 31 * 24 * time.Hour, 0, 200, `{"deactivated":true}`},
		{"baru putus", 3 * time.Minute, 0, 200, `{"deactivated":true}`},
		{"masih mengantre", 0, 3, 200, `{"deactivated":true}`},
		{"hidup dan kosong", 0, 0, 204, ""},
	} {
		cam := w.created(fmt.Sprintf("/api/workspaces/%d/cameras", w.a),
			map[string]any{"code": fmt.Sprintf("c%d", i), "name": c.name, "rtsp_url": "rtsp://10.0.0.2/a"}, w.as["adminA"])
		must(t, w.srv.Store.SaveNode(ctx, w.a, w.now.Add(-c.seen), store.NodeData{Queue: c.queue}))
		t.Log(c.name)
		w.want(w.do("DELETE", fmt.Sprintf("/api/cameras/%d", cam.ID), nil, w.as["adminA"]), c.code, c.body)
	}
}

func TestPermissions(t *testing.T) {
	w := newWorld(t)
	guest, err := w.srv.Store.CreateUser(ctx, store.User{Name: "Tamu", Email: "tamu@contoh.id", PasswordHash: "x"})
	must(t, err)
	w.as["tamu"] = w.newSession(guest, "web")
	put := func(role string, body map[string]any, code int) {
		t.Helper()
		w.want(w.do("PUT", "/api/permissions", body, w.as[role]), code, "")
	}
	remove := func(role string, user int64, target string, id int64, code int) {
		t.Helper()
		w.want(w.do("DELETE", fmt.Sprintf("/api/permissions?user_id=%d&%s=%d", user, target, id), nil, w.as[role]), code, "")
	}
	building := func(email string, ws int64, role string) map[string]any {
		return map[string]any{"email": email, "workspace_id": ws, "role": role, "can_download": true}
	}
	camera := func(email string, id int64) map[string]any {
		return map[string]any{"email": email, "camera_id": id}
	}

	put("adminA", camera("tamu@contoh.id", w.a1), 204)
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["tamu"]), 200, "")
	w.want(w.do("GET", fmt.Sprintf("/api/recordings/%d/download", w.rec), nil, w.as["tamu"]), 403, "")
	put("adminA", building(" Tamu@Contoh.ID ", w.a, "viewer"), 204)
	w.want(w.do("GET", fmt.Sprintf("/api/recordings/%d/download", w.rec), nil, w.as["tamu"]), 200, "")

	// admin gedung hanya boleh memberi viewer, dan tidak menyentuh baris admin
	put("adminA", building("tamu@contoh.id", w.a, "admin"), 403)
	put("adminA", building("admina@contoh.id", w.a, "viewer"), 403)
	remove("adminA", w.ids["adminA"], "workspace_id", w.a, 403)
	// gedung lain seperti tidak ada
	put("adminA", building("tamu@contoh.id", w.b, "viewer"), 404)
	put("adminA", camera("tamu@contoh.id", w.b1), 404)
	remove("adminA", w.ids["adminB"], "workspace_id", w.b, 404)
	put("viewerA", building("tamu@contoh.id", w.a, "viewer"), 403)
	put("viewerA", building("tidak-ada@contoh.id", w.a, "viewer"), 403) // tidak bisa menebak email

	put("super", map[string]any{"email": "tamu@contoh.id", "workspace_id": w.a, "camera_id": w.a1, "role": "viewer"}, 400)
	put("super", map[string]any{"email": "tamu@contoh.id", "role": "viewer"}, 400)
	put("super", building("tamu@contoh.id", w.a, "bos"), 400)
	put("super", building("tamu@contoh.id", 999, "viewer"), 404)
	put("super", camera("tamu@contoh.id", 999), 404)
	w.want(w.do("PUT", "/api/permissions", building("tidak-ada@contoh.id", w.a, "viewer"), w.as["adminA"]), 404, `{"error":"user_not_found"}`)

	if got := w.list("/api/permissions", "adminA", "email"); !slices.Equal(got,
		[]string{"admina@contoh.id", "kameraa1@contoh.id", "tamu@contoh.id", "tamu@contoh.id", "unduha@contoh.id", "viewera@contoh.id"}) {
		t.Errorf("daftar adminA: %v", got)
	}
	if got := w.list("/api/permissions", "super", "email"); !slices.Contains(got, "adminb@contoh.id") {
		t.Errorf("daftar super: %v", got)
	}
	w.want(w.do("GET", "/api/permissions", nil, w.as["viewerA"]), 403, "")

	remove("adminA", guest, "camera_id", w.a1, 204)
	remove("adminA", guest, "camera_id", w.a1, 404)
	remove("adminA", guest, "workspace_id", w.a, 204)
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["tamu"]), 404, "")
	put("super", building("tamu@contoh.id", w.b, "admin"), 204)
	remove("super", w.ids["adminA"], "workspace_id", w.a, 204)
}

func TestBulkSetCamerasActive(t *testing.T) {
	w := newWorld(t)
	post := func(role string, body map[string]any, code int, want string) {
		t.Helper()
		w.want(w.do("POST", "/api/cameras/active", body, w.as[role]), code, want)
	}
	isActive := func(id int64) bool {
		t.Helper()
		c, err := w.srv.Store.CameraByID(ctx, id)
		must(t, err)
		return c.IsActive
	}
	edgeCount := func() int {
		t.Helper()
		var out struct {
			Cameras []struct{ ID int64 } `json:"cameras"`
		}
		res := w.do("GET", "/api/edge/config", nil, w.key)
		w.want(res, 200, "")
		must(t, json.Unmarshal(res.Body.Bytes(), &out))
		return len(out.Cameras)
	}

	// Validasi sasaran: wajib tepat satu.
	post("super", map[string]any{"is_active": false}, 400, `{"error":"invalid_request"}`)
	post("super", map[string]any{"workspace_id": w.a, "all": true, "is_active": false}, 400, `{"error":"invalid_request"}`)
	post("super", map[string]any{"camera_ids": []int64{}, "is_active": false}, 400, `{"error":"invalid_request"}`)
	post("super", map[string]any{"workspace_id": w.a}, 400, `{"error":"invalid_request"}`)

	// Per gedung: admin gedung boleh menjeda/mengaktifkan gedungnya sendiri; edgeConfig berhenti mengirim kamera.
	if edgeCount() != 2 {
		t.Fatalf("awal edgeCount: %d, mau 2", edgeCount())
	}
	post("adminA", map[string]any{"workspace_id": w.a, "is_active": false}, 200, `{"is_active":false,"updated":2}`)
	if isActive(w.a1) || isActive(w.a2) || !isActive(w.b1) {
		t.Fatalf("state sesudah jeda gedung A salah: a1=%v a2=%v b1=%v", isActive(w.a1), isActive(w.a2), isActive(w.b1))
	}
	if edgeCount() != 0 {
		t.Fatalf("sesudah jeda gedung A edgeCount: %d, mau 0", edgeCount())
	}
	// Mengulangi jeda tidak mengubah apa-apa (updated 0).
	post("adminA", map[string]any{"workspace_id": w.a, "is_active": false}, 200, `{"is_active":false,"updated":0}`)
	// admin gedung lain ditolak 404.
	post("adminB", map[string]any{"workspace_id": w.a, "is_active": true}, 404, "")
	post("adminA", map[string]any{"workspace_id": w.a, "is_active": true}, 200, `{"is_active":true,"updated":2}`)
	if edgeCount() != 2 {
		t.Fatalf("sesudah aktifkan gedung A edgeCount: %d, mau 2", edgeCount())
	}

	// Kamera pilihan: duplikat dirapikan, beda gedung ditolak 403 untuk adminA.
	post("adminA", map[string]any{"camera_ids": []int64{w.a1, w.a1}, "is_active": false}, 200, `{"is_active":false,"updated":1}`)
	if isActive(w.a1) || !isActive(w.a2) {
		t.Fatalf("state sesudah jeda pilihan salah: a1=%v a2=%v", isActive(w.a1), isActive(w.a2))
	}
	post("adminA", map[string]any{"camera_ids": []int64{w.a1, w.b1}, "is_active": false}, 404, "")
	post("super", map[string]any{"camera_ids": []int64{w.a1, 999999}, "is_active": true}, 404, "")

	// Kelompok: lintas gedung boleh oleh Super Admin, ditolak oleh admin gedung.
	gCross, err := w.srv.Store.CreateGroup(ctx, "Gabungan", []int64{w.a1, w.b1})
	must(t, err)
	gOnlyA, err := w.srv.Store.CreateGroup(ctx, "Khusus A", []int64{w.a1, w.a2})
	must(t, err)
	post("adminA", map[string]any{"group_id": gCross, "is_active": false}, 403, "")
	post("super", map[string]any{"group_id": gCross, "is_active": true}, 200, `{"is_active":true,"updated":1}`) // hanya a1 berubah
	if !isActive(w.a1) || !isActive(w.b1) {
		t.Fatalf("sesudah aktifkan kelompok gabungan: a1=%v b1=%v", isActive(w.a1), isActive(w.b1))
	}
	post("adminA", map[string]any{"group_id": gOnlyA, "is_active": false}, 200, `{"is_active":false,"updated":2}`)
	post("adminB", map[string]any{"group_id": gOnlyA, "is_active": true}, 404, "")

	// Kelompok kosong: admin gedung ditolak 403, super ok updated 0.
	gEmpty, err := w.srv.Store.CreateGroup(ctx, "Kosong", nil)
	must(t, err)
	post("adminA", map[string]any{"group_id": gEmpty, "is_active": false}, 403, "")
	post("super", map[string]any{"group_id": gEmpty, "is_active": false}, 200, `{"is_active":false,"updated":0}`)

	// Semua gedung: hanya Super Admin.
	post("adminA", map[string]any{"all": true, "is_active": false}, 403, "")
	post("super", map[string]any{"all": true, "is_active": false}, 200, `{"is_active":false,"updated":1}`) // tinggal b1
	if isActive(w.a1) || isActive(w.a2) || isActive(w.b1) {
		t.Fatalf("semua gedung harus dijeda: a1=%v a2=%v b1=%v", isActive(w.a1), isActive(w.a2), isActive(w.b1))
	}
	post("super", map[string]any{"all": true, "is_active": true}, 200, `{"is_active":true,"updated":3}`)
	if !isActive(w.a1) || !isActive(w.a2) || !isActive(w.b1) {
		t.Fatalf("semua gedung harus aktif kembali")
	}
}
