package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/access"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

func TestGrantsFromDatabase(t *testing.T) {
	ctx, s := context.Background(), storetest.New(t)
	uid, err := s.CreateUser(ctx, store.User{Name: "N", Email: "n@contoh.id", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.CreateWorkspace(ctx, store.Workspace{Slug: "a", Name: "A", Timezone: "UTC"}, [32]byte{1})
	b, _ := s.CreateWorkspace(ctx, store.Workspace{Slug: "b", Name: "B", Timezone: "UTC"}, [32]byte{2})
	cam, _ := s.CreateCamera(ctx, store.Camera{WorkspaceID: b, Code: "k", Name: "K", RTSPURL: "rtsp://x/1", IsActive: true})

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SetWorkspacePermission(ctx, uid, a, "viewer", false))
	must(s.SetWorkspacePermission(ctx, uid, a, "admin", true)) // menimpa, bukan menambah
	must(s.SetCameraPermission(ctx, uid, cam, true))
	g, err := s.Grants(ctx, uid)
	must(err)
	want := access.Grants{Buildings: map[int64]access.Building{a: {Admin: true, Download: true}},
		Cameras: map[int64]access.Camera{cam: {Workspace: b, Download: true}}}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("dapat %+v", g)
	}
}
