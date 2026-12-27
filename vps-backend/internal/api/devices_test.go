package api

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestDevices(t *testing.T) {
	w := newWorld(t)
	w.as["hp"] = w.newSession(w.ids["viewerA"], "mobile")
	if got := w.list("/api/me/devices", "viewerA", "kind"); !slices.Equal(got, []string{"web", "mobile"}) {
		t.Fatalf("perangkat: %v", got)
	}
	if got := w.list("/api/me/devices", "viewerA", "current"); !slices.Equal(got, []string{"true", "false"}) {
		t.Errorf("current: %v", got)
	}
	ids := w.list("/api/me/devices", "viewerA", "id")
	hp := "/api/me/devices/" + ids[1]

	w.want(w.do("DELETE", hp, nil, w.as["adminA"]), 404, "") // milik orang lain
	w.want(w.do("DELETE", "/api/me/devices/x", nil, w.as["viewerA"]), 404, "")
	own := w.list("/api/me/devices", "tv", "id")[0]
	w.want(w.do("DELETE", "/api/me/devices/"+own, nil, w.as["tv"]), 403, "")
	w.want(w.do("DELETE", hp, nil, w.as["viewerA"]), 204, "")
	w.want(w.do("GET", "/api/me", nil, w.as["hp"]), 401, "")

	theirs := fmt.Sprintf("/api/users/%d/devices", w.ids["viewerA"])
	w.want(w.do("GET", theirs, nil, w.as["adminA"]), 403, "")
	w.want(w.do("DELETE", theirs+"/"+ids[0], nil, w.as["adminA"]), 403, "")
	w.want(w.do("GET", "/api/users/999/devices", nil, w.as["super"]), 404, "")
	// nomor sesi harus milik user di URL
	w.want(w.do("DELETE", fmt.Sprintf("/api/users/%d/devices/%s", w.ids["adminA"], ids[0]), nil, w.as["super"]), 404, "")
	if got := w.list(theirs, "super", "id"); !slices.Equal(got, ids[:1]) {
		t.Errorf("perangkat viewerA menurut super: %v", got)
	}
	w.want(w.do("DELETE", theirs+"/"+ids[0], nil, w.as["super"]), 204, "")
	w.want(w.do("GET", "/api/me", nil, w.as["viewerA"]), 401, "")

	w.now = w.now.Add(8 * 24 * time.Hour) // sesi web lama kedaluwarsa
	w.as["baru"] = w.newSession(w.ids["adminA"], "web")
	if got := w.list("/api/me/devices", "baru", "id"); len(got) != 1 {
		t.Errorf("sesi kedaluwarsa masih tampil: %v", got)
	}
}
