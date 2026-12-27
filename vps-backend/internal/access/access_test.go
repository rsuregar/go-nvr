package access

import "testing"

// Gedung 1 berisi kamera 11 dan 12; gedung 2 berisi kamera 21.
func TestGrants(t *testing.T) {
	admin := Grants{Buildings: map[int64]Building{1: {Admin: true}}}
	viewer := Grants{Buildings: map[int64]Building{1: {}}}
	downloader := Grants{Buildings: map[int64]Building{1: {Download: true}}}
	oneCam := Grants{Cameras: map[int64]Camera{11: {Workspace: 1}}}
	mixed := Grants{Buildings: map[int64]Building{1: {}}, Cameras: map[int64]Camera{11: {Workspace: 1, Download: true}}}
	super := Grants{Super: true}
	tv := Grants{Super: true, ReadOnly: true}

	for _, c := range []struct {
		name                                 string
		g                                    Grants
		ws, cam                              int64
		view, download, manage, sees, admins bool
	}{
		{"super", super, 2, 21, true, true, true, true, true},
		{"admin gedung", admin, 1, 11, true, true, true, true, true},
		{"admin gedung, gedung lain", admin, 2, 21, false, false, false, false, true},
		{"viewer", viewer, 1, 11, true, false, false, true, false},
		{"viewer boleh unduh", downloader, 1, 12, true, true, false, true, false},
		{"izin satu kamera", oneCam, 1, 11, true, false, false, true, false},
		{"izin satu kamera, kamera sebelah", oneCam, 1, 12, false, false, false, true, false},
		{"gabungan: yang paling longgar", mixed, 1, 11, true, true, false, true, false},
		{"gabungan, kamera lain", mixed, 1, 12, true, false, false, true, false},
		{"tanpa izin", Grants{}, 1, 11, false, false, false, false, false},
		{"TV milik super", tv, 1, 11, true, false, false, true, false},
	} {
		got := []bool{c.g.View(c.ws, c.cam), c.g.Download(c.ws, c.cam), c.g.Manage(c.ws), c.g.Sees(c.ws), c.g.Admin()}
		want := []bool{c.view, c.download, c.manage, c.sees, c.admins}
		for i, name := range []string{"View", "Download", "Manage", "Sees", "Admin"} {
			if got[i] != want[i] {
				t.Errorf("%s: %s = %v", c.name, name, got[i])
			}
		}
	}
	if !super.Root() || tv.Root() || admin.Root() {
		t.Error("Root hanya untuk super di luar TV")
	}
}
