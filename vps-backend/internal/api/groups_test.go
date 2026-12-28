package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

// addGroup membuat kelompok sebagai Super Admin dan mengembalikan nomornya.
func (w *world) addGroup(name string, cameras ...int64) int64 {
	w.t.Helper()
	res := w.do("POST", "/api/groups", map[string]any{"name": name, "camera_ids": cameras}, w.as["super"])
	var out struct{ ID int64 }
	if res.Code != 201 || json.Unmarshal(res.Body.Bytes(), &out) != nil {
		w.t.Fatalf("kelompok %q: %d %s", name, res.Code, res.Body)
	}
	return out.ID
}

// guest adalah user tanpa izin apa pun.
func (w *world) guest() int64 {
	w.t.Helper()
	id, err := w.srv.Store.CreateUser(ctx, store.User{Name: "Satpam", Email: "satpam@contoh.id", PasswordHash: "x"})
	must(w.t, err)
	w.ids["satpam"], w.as["satpam"] = id, w.newSession(id, "web")
	return id
}

func (w *world) share(group int64, download bool) {
	w.t.Helper()
	w.want(w.do("PUT", "/api/permissions",
		map[string]any{"email": "satpam@contoh.id", "group_id": group, "can_download": download}, w.as["super"]), 204, "")
}

// groups mengembalikan "nama:[nomor kamera]" yang terlihat oleh satu peran.
func (w *world) groups(role string) []string {
	w.t.Helper()
	res := w.do("GET", "/api/groups", nil, w.as[role])
	var rows []struct {
		Name    string  `json:"name"`
		Cameras []int64 `json:"camera_ids"`
	}
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &rows) != nil {
		w.t.Fatalf("kelompok sebagai %s: %d %s", role, res.Code, res.Body)
	}
	out := []string{}
	for _, r := range rows {
		slices.Sort(r.Cameras)
		out = append(out, fmt.Sprintf("%s:%v", r.Name, r.Cameras))
	}
	return out
}

func TestGroupSharesCamerasAcrossBuildings(t *testing.T) {
	w := newWorld(t)
	w.guest()
	group := w.addGroup("Parkir", w.a1, w.b1)
	const day = "?from=2026-12-27T00:00:00Z&to=2026-12-28T00:00:00Z"
	cams := func(building int64) string { return fmt.Sprintf("/api/workspaces/%d/cameras", building) }
	recs := func(cam int64) string { return fmt.Sprintf("/api/cameras/%d/recordings%s", cam, day) }
	download := fmt.Sprintf("/api/recordings/%d/download", w.rec)

	w.want(w.do("GET", recs(w.a1), nil, w.as["satpam"]), 404, "")
	w.share(group, false)

	if got := w.list("/api/workspaces", "satpam", "slug"); !slices.Equal(got, []string{"gedung-1", "gedung-2"}) {
		t.Errorf("gedung: %v", got)
	}
	if got := w.list(cams(w.a), "satpam", "code"); !slices.Equal(got, []string{"gerbang"}) {
		t.Errorf("kamera gedung A: %v", got)
	}
	if got := w.list(cams(w.b), "satpam", "code"); !slices.Equal(got, []string{"lobi"}) {
		t.Errorf("kamera gedung B: %v", got)
	}
	w.want(w.do("GET", recs(w.a1), nil, w.as["satpam"]), 200, "")
	w.want(w.do("GET", recs(w.a2), nil, w.as["satpam"]), 404, "") // di luar kelompok
	w.want(w.do("GET", streamURL(w.rec), nil, w.as["satpam"]), 200, "")
	w.want(w.do("GET", download, nil, w.as["satpam"]), 403, "")
	w.share(group, true)
	w.want(w.do("GET", download, nil, w.as["satpam"]), 200, "")
}

func TestGroupChangesTakeEffectAtOnce(t *testing.T) {
	w := newWorld(t)
	w.guest()
	group := w.addGroup("Parkir", w.a1)
	w.share(group, false)
	path := fmt.Sprintf("/api/groups/%d", group)
	stream := func(code int) {
		t.Helper()
		w.want(w.do("GET", streamURL(w.rec), nil, w.as["satpam"]), code, "")
	}
	stream(200)
	w.want(w.do("PATCH", path, map[string]any{"camera_ids": []int64{w.b1}}, w.as["super"]), 204, "")
	stream(404)
	w.want(w.do("PATCH", path, map[string]any{"camera_ids": []int64{w.a1, w.b1}}, w.as["super"]), 204, "")
	stream(200)
	w.want(w.do("DELETE", fmt.Sprintf("/api/permissions?user_id=%d&group_id=%d", w.ids["satpam"], group), nil, w.as["super"]), 204, "")
	stream(404)
	w.share(group, false)
	w.want(w.do("DELETE", path, nil, w.as["super"]), 204, "")
	stream(404)
	w.want(w.do("DELETE", path, nil, w.as["super"]), 404, "")
}

// Izin kamera dan izin kelompok digabung: yang paling longgar berlaku.
func TestGroupAndCameraPermissionCombine(t *testing.T) {
	w := newWorld(t)
	id := w.guest()
	group := w.addGroup("Parkir", w.a1)
	download := fmt.Sprintf("/api/recordings/%d/download", w.rec)

	must(t, w.srv.Store.SetCameraPermission(ctx, id, w.a1, true))
	w.share(group, false)
	w.want(w.do("GET", download, nil, w.as["satpam"]), 200, "")

	must(t, w.srv.Store.SetCameraPermission(ctx, id, w.a1, false))
	w.want(w.do("GET", download, nil, w.as["satpam"]), 403, "")
	w.share(group, true)
	w.want(w.do("GET", download, nil, w.as["satpam"]), 200, "")
}

// Kelompok hanya memperlihatkan kamera yang memang boleh dilihat penanyanya.
func TestGroupList(t *testing.T) {
	w := newWorld(t)
	w.guest()
	w.addGroup("Parkir", w.a1, w.b1)
	w.addGroup("Kosong")
	both := fmt.Sprintf("Parkir:[%d %d]", w.a1, w.b1)
	for role, want := range map[string][]string{
		"super":   {"Kosong:[]", both},
		"tv":      {"Kosong:[]", both},
		"viewerA": {fmt.Sprintf("Parkir:[%d]", w.a1)},
		"adminB":  {fmt.Sprintf("Parkir:[%d]", w.b1)},
		"satpam":  {},
	} {
		if got := w.groups(role); !slices.Equal(got, want) {
			t.Errorf("kelompok untuk %s: %v, mau %v", role, got, want)
		}
	}
}

func TestGroupInput(t *testing.T) {
	w := newWorld(t)
	group := w.addGroup("Parkir", w.a1, w.a1) // ganda dibuang
	if got, want := w.groups("super"), []string{fmt.Sprintf("Parkir:[%d]", w.a1)}; !slices.Equal(got, want) {
		t.Errorf("kelompok: %v", got)
	}
	super := w.as["super"]
	post := func(body map[string]any, code int, reply string) {
		t.Helper()
		w.want(w.do("POST", "/api/groups", body, super), code, reply)
	}
	post(map[string]any{"name": "Parkir"}, 409, `{"error":"name_taken"}`)
	post(map[string]any{"name": ""}, 400, `{"error":"invalid_name"}`)
	post(map[string]any{"name": "Taman", "camera_ids": []int64{999999}}, 400, `{"error":"invalid_camera"}`)
	if got := len(w.groups("super")); got != 1 {
		t.Errorf("kelompok setelah masukan salah: %d", got)
	}
	path := fmt.Sprintf("/api/groups/%d", group)
	w.want(w.do("PATCH", path, map[string]any{"name": "Parkiran"}, super), 204, "") // isi tidak berubah
	if got, want := w.groups("super"), []string{fmt.Sprintf("Parkiran:[%d]", w.a1)}; !slices.Equal(got, want) {
		t.Errorf("sesudah ganti nama: %v", got)
	}
	w.want(w.do("PATCH", path, map[string]any{"camera_ids": []int64{}}, super), 204, "")
	if got := w.groups("super"); !slices.Equal(got, []string{"Parkiran:[]"}) {
		t.Errorf("sesudah dikosongkan: %v", got)
	}
}

// Membagikan kelompok lintas gedung, jadi hanya Super Admin yang boleh mengurus dan melihat izinnya.
func TestGroupPermissionsAreRootOnly(t *testing.T) {
	w := newWorld(t)
	id := w.guest()
	group := w.addGroup("Parkir", w.a1)
	body := map[string]any{"email": "satpam@contoh.id", "group_id": group}
	drop := fmt.Sprintf("/api/permissions?user_id=%d&group_id=%d", id, group)
	w.want(w.do("PUT", "/api/permissions", body, w.as["adminA"]), 403, "")
	w.want(w.do("PUT", "/api/permissions", body, w.as["tv"]), 403, "")
	w.share(group, true)
	w.want(w.do("DELETE", drop, nil, w.as["adminA"]), 403, "")
	w.want(w.do("PUT", "/api/permissions", map[string]any{"email": "satpam@contoh.id", "group_id": 999999}, w.as["super"]), 404, "")
	w.want(w.do("PUT", "/api/permissions", map[string]any{"email": "satpam@contoh.id", "group_id": group, "camera_id": w.a1}, w.as["super"]), 400, "")

	if got := w.list("/api/permissions", "super", "group_id"); !slices.Equal(got, []string{fmt.Sprint(group)}) {
		t.Errorf("izin kelompok bagi super: %v", got)
	}
	if got := w.list("/api/permissions", "adminA", "group_id"); len(got) != 0 {
		t.Errorf("izin kelompok bocor ke admin gedung: %v", got)
	}
}

// Satu orang bisa memegang beberapa kelompok; izin unduh dan pencabutan berlaku per kelompok.
func TestOneUserManyGroups(t *testing.T) {
	w := newWorld(t)
	id := w.guest()
	parking := w.addGroup("Parkir", w.a1)
	yard := w.addGroup("Taman", w.b1)
	download := fmt.Sprintf("/api/recordings/%d/download", w.rec) // rekaman kamera a1
	w.share(parking, false)
	w.share(yard, true)

	want := []string{fmt.Sprintf("Parkir:[%d]", w.a1), fmt.Sprintf("Taman:[%d]", w.b1)}
	if got := w.groups("satpam"); !slices.Equal(got, want) {
		t.Errorf("dua kelompok: %v, mau %v", got, want)
	}
	w.want(w.do("GET", download, nil, w.as["satpam"]), 403, "") // unduh di Taman tidak menular ke Parkir

	w.want(w.do("DELETE", fmt.Sprintf("/api/permissions?user_id=%d&group_id=%d", id, yard), nil, w.as["super"]), 204, "")
	if got := w.groups("satpam"); !slices.Equal(got, want[:1]) {
		t.Errorf("sesudah satu dicabut: %v, mau %v", got, want[:1])
	}
}
