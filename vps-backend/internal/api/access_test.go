package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

// Peran dalam tes izin. Urutan ini dipakai semua tabel harapan.
var roles = []string{"anonim", "super", "adminA", "viewerA", "unduhA", "kameraA1", "adminB", "tv"}

// world: gedung A (gedung-1) berisi kamera a1 (gerbang) dan a2; gedung B (gedung-2) berisi lobi.
type world struct {
	*edgeEnv
	a, b, a1, a2, b1 int64
	rec              int64 // rekaman siap milik a1
	ids              map[string]int64
	as               map[string]opt
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{edgeEnv: newEdgeEnv(t), ids: map[string]int64{}, as: map[string]opt{"anonim": func(*http.Request) {}}}
	w.a1, w.b1 = w.cam, w.otherCam
	camera := func(id int64) store.Camera {
		c, err := w.srv.Store.CameraByID(ctx, id)
		must(t, err)
		return c
	}
	w.a, w.b = camera(w.a1).WorkspaceID, camera(w.b1).WorkspaceID
	var err error
	w.a2, err = w.srv.Store.CreateCamera(ctx, store.Camera{WorkspaceID: w.a, Code: "a2", Name: "ZZ", RTSPURL: "rtsp://admin:KODE2@10.0.0.3/a2", IsActive: true})
	must(t, err)
	w.rec = w.upload(w.segment("a", "video"))

	admin, err := w.srv.Store.UserByEmail(ctx, adminEmail)
	must(t, err)
	w.ids["super"] = admin.ID
	for _, name := range []string{"adminA", "viewerA", "unduhA", "kameraA1", "adminB"} {
		w.ids[name], err = w.srv.Store.CreateUser(ctx, store.User{Name: name, Email: strings.ToLower(name) + "@contoh.id", PasswordHash: "x"})
		must(t, err)
		w.as[name] = w.newSession(w.ids[name], "web")
	}
	w.as["super"] = w.newSession(admin.ID, "web")
	w.as["tv"] = w.newSession(admin.ID, "tv")
	must(t, w.srv.Store.SetWorkspacePermission(ctx, w.ids["adminA"], w.a, "admin", false))
	must(t, w.srv.Store.SetWorkspacePermission(ctx, w.ids["viewerA"], w.a, "viewer", false))
	must(t, w.srv.Store.SetWorkspacePermission(ctx, w.ids["unduhA"], w.a, "viewer", true))
	must(t, w.srv.Store.SetCameraPermission(ctx, w.ids["kameraA1"], w.a1, false))
	must(t, w.srv.Store.SetWorkspacePermission(ctx, w.ids["adminB"], w.b, "admin", false))
	return w
}

func (w *world) newSession(userID int64, kind string) opt {
	token, hash := auth.NewToken()
	must(w.t, w.srv.Store.CreateSession(ctx, userID, hash, kind, "tes", w.now, w.now.Add(sessionLife[kind])))
	return header("Authorization", "Bearer "+token)
}

// matrix memeriksa status satu permintaan untuk setiap peran, urut seperti roles.
func (w *world) matrix(method, path string, body any, codes ...int) {
	w.t.Helper()
	if len(codes) != len(roles) {
		w.t.Fatalf("%s %s: %d harapan untuk %d peran", method, path, len(codes), len(roles))
	}
	for i, role := range roles {
		if got := w.do(method, path, body, w.as[role]); got.Code != codes[i] {
			w.t.Errorf("%s %s sebagai %s: %d %s, mau %d", method, path, role, got.Code, got.Body, codes[i])
		}
	}
}

func (w *world) list(path, role, field string) []string {
	w.t.Helper()
	res := w.do("GET", path, nil, w.as[role])
	var rows []map[string]any
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &rows) != nil {
		w.t.Fatalf("%s sebagai %s: %d %s", path, role, res.Code, res.Body)
	}
	out := []string{}
	for _, r := range rows {
		if v, ok := r[field]; ok {
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

func TestAccessRead(t *testing.T) {
	w := newWorld(t)
	const day = "?from=2026-12-27T00:00:00Z&to=2026-12-28T00:00:00Z"
	cameras := fmt.Sprintf("/api/workspaces/%d/cameras", w.a)
	recs := func(cam int64) string { return fmt.Sprintf("/api/cameras/%d/recordings%s", cam, day) }
	download := fmt.Sprintf("/api/recordings/%d/download", w.rec)
	//                                    anonim super adminA viewerA unduhA kameraA1 adminB tv
	w.matrix("GET", "/api/me", nil, 401, 200, 200, 200, 200, 200, 200, 200)
	w.matrix("GET", "/api/workspaces", nil, 401, 200, 200, 200, 200, 200, 200, 200)
	w.matrix("GET", cameras, nil, 401, 200, 200, 200, 200, 200, 404, 200)
	w.matrix("GET", "/api/workspaces/999/cameras", nil, 401, 404, 404, 404, 404, 404, 404, 404)
	w.matrix("GET", recs(w.a1), nil, 401, 200, 200, 200, 200, 200, 404, 200)
	w.matrix("GET", recs(w.a2), nil, 401, 200, 200, 200, 200, 404, 404, 200)
	w.matrix("GET", streamURL(w.rec), nil, 401, 200, 200, 200, 200, 200, 404, 200)
	w.matrix("GET", download, nil, 401, 200, 200, 403, 200, 403, 404, 403)

	for role, want := range map[string][]string{"super": {"gedung-1", "gedung-2"}, "kameraA1": {"gedung-1"}, "adminB": {"gedung-2"}} {
		if got := w.list("/api/workspaces", role, "slug"); !slices.Equal(got, want) {
			t.Errorf("gedung untuk %s: %v", role, got)
		}
	}
	if got := w.list("/api/workspaces", "adminA", "can_manage"); !slices.Equal(got, []string{"true"}) {
		t.Errorf("can_manage adminA: %v", got)
	}
	if got := w.list(cameras, "kameraA1", "code"); !slices.Equal(got, []string{"gerbang"}) {
		t.Errorf("kamera untuk kameraA1: %v", got)
	}
	// URL RTSP (berisi kode kamera) hanya untuk pengelola, tidak pernah lewat TV.
	for role, n := range map[string]int{"super": 2, "adminA": 2, "viewerA": 0, "unduhA": 0, "kameraA1": 0, "tv": 0} {
		if got := w.list(cameras, role, "rtsp_url"); len(got) != n {
			t.Errorf("rtsp_url untuk %s: %v", role, got)
		}
	}
	if got := w.list(cameras, "unduhA", "can_download"); !slices.Equal(got, []string{"true", "true"}) {
		t.Errorf("can_download unduhA: %v", got)
	}

	res := w.do("GET", download, nil, w.as["super"])
	if got := res.Header().Get("Content-Disposition"); got != `attachment; filename="gerbang-20261228-003000.mp4"` || res.Body.String() != "video" {
		t.Errorf("unduh: %q %q", got, res.Body)
	}
	w.want(w.do("GET", "/api/me", nil, w.as["adminA"]), 200, `{"name":"adminA","email":"admina@contoh.id","is_super_admin":false,"can_manage":true}`)
	w.want(w.do("GET", "/api/me", nil, w.as["viewerA"]), 200, `{"name":"viewerA","email":"viewera@contoh.id","is_super_admin":false,"can_manage":false}`)
	w.want(w.do("GET", "/api/me", nil, w.as["tv"]), 200, `{"name":"Nama","email":"admin@contoh.id","is_super_admin":true,"can_manage":false}`)
}

func TestRevokedAccessStopsAtOnce(t *testing.T) {
	w := newWorld(t)
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["viewerA"]), 200, "")
	must(t, w.srv.Store.DeleteWorkspacePermission(ctx, w.ids["viewerA"], w.a))
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["viewerA"]), 404, "")
	must(t, w.srv.Store.DeleteCameraPermission(ctx, w.ids["kameraA1"], w.a1))
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["kameraA1"]), 404, "")
}

func TestTVSessionKeepsLongLife(t *testing.T) {
	w := newWorld(t)
	w.now = w.now.Add(2 * time.Hour)
	w.want(w.do("GET", "/api/me", nil, w.as["tv"]), 200, "") // dipakai: masa berlaku digeser
	w.now = w.now.Add(30 * 24 * time.Hour)
	w.want(w.do("GET", "/api/me", nil, w.as["tv"]), 200, "")
	w.want(w.do("GET", "/api/me", nil, w.as["super"]), 401, "") // web: 7 hari
}

func TestCrossSiteRequestsRejected(t *testing.T) {
	w := newWorld(t)
	res := w.do("POST", "/api/auth/logout", nil, w.as["super"], header("Sec-Fetch-Site", "cross-site"))
	w.want(res, 403, `{"error":"cross_origin"}`)
	w.want(w.do("GET", "/api/me", nil, w.as["super"]), 200, "") // sesi masih ada
	res = w.do("POST", "/api/auth/logout", nil, header("Origin", "https://jahat.example"))
	w.want(res, 403, "")
	w.want(w.do("POST", "/api/auth/logout", nil, w.as["super"], header("Sec-Fetch-Site", "same-origin")), 204, "")
}

// TestEveryRouteGuarded adalah tabel PRD 6.2 untuk setiap rute. Permintaan yang diizinkan sengaja
// dibuat tidak mengubah apa pun (isi tidak sah atau nomor yang tidak ada), jadi satu dunia cukup:
// 400, 404, atau 409 di sini berarti penjaga izin sudah dilewati.
func TestEveryRouteGuarded(t *testing.T) {
	w := newWorld(t)
	const day = "?from=2026-12-27T00:00:00Z&to=2026-12-28T00:00:00Z"
	empty := map[string]any{}
	noName := map[string]any{"name": ""}
	id := func(format string, v int64) string { return fmt.Sprintf(format, v) }
	type row struct {
		path  string
		body  any
		codes [8]int // urut seperti roles
	}
	//                        anonim super adminA viewerA unduhA kameraA1 adminB tv
	everyone := [8]int{401, 200, 200, 200, 200, 200, 200, 200}
	rootOnly := func(code int) [8]int { return [8]int{401, code, 403, 403, 403, 403, 403, 403} }
	table := map[string]row{
		"GET /api/me":                          {"/api/me", nil, everyone},
		"POST /api/auth/device/approve":        {"/api/auth/device/approve", map[string]any{"user_code": "BBBB-BBBB"}, [8]int{401, 404, 404, 404, 404, 404, 404, 403}},
		"GET /api/me/devices":                  {"/api/me/devices", nil, everyone},
		"DELETE /api/me/devices/{id}":          {"/api/me/devices/999999", nil, [8]int{401, 404, 404, 404, 404, 404, 404, 403}},
		"GET /api/users":                         {"/api/users", nil, rootOnly(200)},
		"GET /api/system/status":                 {"/api/system/status", nil, rootOnly(200)},
		"POST /api/users":                      {"/api/users", empty, rootOnly(400)},
		"PATCH /api/users/{id}":                {"/api/users/999999", empty, rootOnly(404)},
		"DELETE /api/users/{id}":               {"/api/users/999999", nil, rootOnly(404)},
		"GET /api/users/{id}/devices":          {"/api/users/999999/devices", nil, rootOnly(404)},
		"DELETE /api/users/{id}/devices/{sid}": {"/api/users/999999/devices/1", nil, rootOnly(404)},
		"GET /api/workspaces":                  {"/api/workspaces", nil, everyone},
		"POST /api/workspaces":                 {"/api/workspaces", empty, rootOnly(400)},
		"PATCH /api/workspaces/{id}":           {id("/api/workspaces/%d", w.a), noName, rootOnly(400)},
		"DELETE /api/workspaces/{id}":          {id("/api/workspaces/%d", w.a), nil, rootOnly(409)},
		"POST /api/workspaces/{id}/edge-key":   {id("/api/workspaces/%d/edge-key", w.a), empty, rootOnly(200)},
		"POST /api/workspaces/{id}/scan":         {id("/api/workspaces/%d/scan", w.a), empty, [8]int{401, 400, 400, 403, 403, 403, 404, 403}},
		"GET /api/workspaces/{id}/scan":          {id("/api/workspaces/%d/scan", w.a), nil, [8]int{401, 200, 200, 403, 403, 403, 404, 403}},
		"POST /api/workspaces/{id}/scan/preview": {id("/api/workspaces/%d/scan/preview", w.a), empty, [8]int{401, 400, 400, 403, 403, 403, 404, 403}},
		"GET /api/workspaces/{id}/cameras":     {id("/api/workspaces/%d/cameras", w.a), nil, [8]int{401, 200, 200, 200, 200, 200, 404, 200}},
		"POST /api/workspaces/{id}/cameras":    {id("/api/workspaces/%d/cameras", w.a), empty, [8]int{401, 400, 400, 403, 403, 403, 404, 403}},
		"PATCH /api/cameras/{id}":              {id("/api/cameras/%d", w.a1), noName, [8]int{401, 400, 400, 403, 403, 403, 404, 403}},
		"DELETE /api/cameras/{id}":             {id("/api/cameras/%d", w.a1), nil, [8]int{401, 200, 200, 403, 403, 403, 404, 403}}, // punya rekaman: nonaktif saja
		"GET /api/groups":                      {"/api/groups", nil, everyone},
		"POST /api/groups":                     {"/api/groups", empty, rootOnly(400)},
		"PATCH /api/groups/{id}":               {"/api/groups/999999", empty, rootOnly(404)},
		"DELETE /api/groups/{id}":              {"/api/groups/999999", nil, rootOnly(404)},
		"GET /api/permissions":                 {"/api/permissions", nil, [8]int{401, 200, 200, 403, 403, 403, 200, 403}},
		"PUT /api/permissions":                 {"/api/permissions", map[string]any{"email": "tidak-ada@contoh.id", "workspace_id": w.a, "role": "viewer"}, [8]int{401, 404, 404, 403, 403, 403, 404, 403}},
		"DELETE /api/permissions":              {id("/api/permissions?user_id=999999&workspace_id=%d", w.a), nil, [8]int{401, 404, 404, 403, 403, 403, 404, 403}},
		"GET /api/cameras/{id}/recordings":     {id("/api/cameras/%d/recordings", w.a1) + day, nil, [8]int{401, 200, 200, 200, 200, 200, 404, 200}},
		"GET /api/cameras/{id}/recording-days": {id("/api/cameras/%d/recording-days", w.a1), nil, [8]int{401, 200, 200, 200, 200, 200, 404, 200}},
		"GET /api/recordings/{id}/stream":      {streamURL(w.rec), nil, [8]int{401, 200, 200, 200, 200, 200, 404, 200}},
		"GET /api/recordings/{id}/download":    {id("/api/recordings/%d/download", w.rec), nil, [8]int{401, 200, 200, 403, 200, 403, 404, 403}},
		"GET /api/cameras/{id}/clip":           {id("/api/cameras/%d/clip", w.a1), nil, [8]int{401, 400, 400, 403, 400, 403, 404, 403}},     // tanpa jam: 400
		"GET /api/cameras/{id}/snapshot":       {id("/api/cameras/%d/snapshot", w.a2), nil, [8]int{401, 404, 404, 404, 404, 404, 404, 404}}, // tanpa rekaman; izin di TestSnapshot
		"GET /api/live/auth":                   {"/api/live/auth", nil, [8]int{401, 404, 404, 404, 404, 404, 404, 404}},                     // tanpa alamat asal
		"GET /live/":                           {"/live/x", nil, [8]int{401, 404, 404, 404, 404, 404, 404, 404}},                            // isi izinnya di TestLiveProxy
		"POST /webrtc/":                        {"/webrtc/x", empty, [8]int{401, 404, 404, 404, 404, 404, 404, 404}},
	}
	// Login dan logout terbuka; /api/edge memakai kunci STB, diuji terpisah.
	open := map[string]bool{"POST /api/auth/login": true, "POST /api/auth/logout": true,
		"POST /api/auth/device": true, "POST /api/auth/device/token": true, // TV belum punya sesi: TestPairTV
		"POST /api/live/mediamtx-auth": true, // hanya dari mesin ini: TestMediaMTXAuth
		"POST /api/auth/password-link": true, // pemegang link belum punya sesi: TestPasswordLink*
		"GET /healthz":                 true}
	for _, r := range w.srv.routes() {
		if open[r.pattern] || strings.Contains(r.pattern, " /api/edge/") {
			continue
		}
		c, ok := table[r.pattern]
		if !ok {
			t.Errorf("rute %q belum punya baris izin", r.pattern)
			continue
		}
		delete(table, r.pattern)
		method, _, _ := strings.Cut(r.pattern, " ")
		w.matrix(method, c.path, c.body, c.codes[:]...)
	}
	for pattern := range table {
		t.Errorf("baris %q tidak punya rute", pattern)
	}
	// Kunci STB tidak membuka API user, dan sesi user tidak membuka API STB.
	w.want(w.do("GET", "/api/workspaces", nil, w.key), 401, "")
	w.want(w.do("GET", "/api/edge/config", nil, w.as["super"]), 401, "")
}
