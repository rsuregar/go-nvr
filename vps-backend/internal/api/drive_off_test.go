package api

import (
	"strings"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
)

func TestDriveOff(t *testing.T) {
	e := newEdgeEnv(t)
	me := func() string {
		t.Helper()
		w := e.do("GET", "/api/me", nil, cookie(e.session()))
		e.want(w, 200, "")
		return w.Body.String()
	}
	if body := me(); strings.Contains(body, `"storage_off":true`) {
		t.Fatalf("Drive tersambung: %s", body)
	}
	e.srv.Cfg.DriveOff, e.srv.Drive = true, drive.Off()
	if body := me(); !strings.Contains(body, `"storage_off":true`) {
		t.Fatalf("Drive dimatikan: %s", body)
	}
	// 502, bukan 4xx: STB menahan potongan di disknya dan mencoba lagi nanti.
	e.want(e.do("POST", "/api/edge/uploads", e.segment("a", "x").body, e.key), 502, "")
}
