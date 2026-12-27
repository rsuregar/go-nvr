package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

var (
	ctx = context.Background()
	t0  = time.Date(2026, 12, 27, 3, 4, 5, 678e6, time.UTC)
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func seedCamera(t *testing.T, s *store.Store) int64 {
	t.Helper()
	ws, err := s.CreateWorkspace(ctx, store.Workspace{Slug: "gedung-1", Name: "Gedung 1", Timezone: "Asia/Jakarta"}, [32]byte{1})
	must(t, err)
	cam, err := s.CreateCamera(ctx, store.Camera{WorkspaceID: ws, Code: "gerbang", Name: "Gerbang", RTSPURL: "rtsp://x/1", IsActive: true})
	must(t, err)
	return cam
}

func rec(uid string, cam int64, start time.Time) store.Recording {
	return store.Recording{SegmentUID: strings.Repeat(uid, 32), CameraID: cam, StartedAt: start,
		DurationMS: 300000, FileSize: 10, MD5: strings.Repeat("b", 32)}
}

func TestInsertRecordingIsIdempotent(t *testing.T) {
	s := storetest.New(t)
	r := rec("a", seedCamera(t, s), t0)
	a, err := s.InsertRecording(ctx, r)
	must(t, err)
	r.FileSize = 99
	b, err := s.InsertRecording(ctx, r)
	must(t, err)
	if a.ID == 0 || a.ID != b.ID || b.FileSize != 10 || b.Status != "uploading" || b.GDriveFileID != "" {
		t.Fatalf("a=%+v b=%+v", a, b)
	}
}

func TestReadyRecordingsOverlap(t *testing.T) {
	s := storetest.New(t)
	cam := seedCamera(t, s)
	midnight := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	r, err := s.InsertRecording(ctx, rec("a", cam, midnight.Add(-2*time.Minute)))
	must(t, err)
	must(t, s.MarkReady(ctx, r.ID))
	_, err = s.InsertRecording(ctx, rec("c", cam, midnight.Add(time.Hour)))
	must(t, err)

	day := 24 * time.Hour
	for _, c := range []struct {
		name     string
		from, to time.Time
		want     int
	}{
		{"hari berikutnya", midnight, midnight.Add(day), 1},
		{"hari sebelumnya", midnight.Add(-day), midnight, 1},
		{"mulai tepat di akhir rekaman", midnight.Add(3 * time.Minute), midnight.Add(day), 0},
		{"berakhir tepat di awal rekaman", midnight.Add(-day), midnight.Add(-2 * time.Minute), 0},
	} {
		got, err := s.ReadyRecordings(ctx, cam, c.from, c.to)
		must(t, err)
		if len(got) != c.want {
			t.Errorf("%s: %d baris, mau %d", c.name, len(got), c.want)
		}
	}
}

func TestTimesAreUTC(t *testing.T) {
	s := storetest.New(t)
	r, err := s.InsertRecording(ctx, rec("a", seedCamera(t, s), t0.In(time.FixedZone("WIB", 7*3600))))
	must(t, err)
	got, err := s.RecordingByID(ctx, r.ID)
	must(t, err)
	if !got.StartedAt.Equal(t0) || got.StartedAt.Location() != time.UTC {
		t.Fatalf("dapat %v", got.StartedAt)
	}
}

func TestLookups(t *testing.T) {
	s := storetest.New(t)
	cam := seedCamera(t, s)

	ws, err := s.WorkspaceByEdgeKey(ctx, [32]byte{1})
	must(t, err)
	if ws.Slug != "gedung-1" || ws.Timezone != "Asia/Jakarta" {
		t.Fatalf("%+v", ws)
	}
	if _, err := s.WorkspaceByEdgeKey(ctx, [32]byte{2}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("kunci salah: %v", err)
	}
	cams, err := s.CamerasByWorkspace(ctx, ws.ID)
	must(t, err)
	if len(cams) != 1 || cams[0].ID != cam || cams[0].RTSPURL != "rtsp://x/1" || !cams[0].IsActive || cams[0].RTSPSubURL != "" {
		t.Fatalf("%+v", cams)
	}
	all, err := s.Workspaces(ctx)
	must(t, err)
	if len(all) != 1 {
		t.Fatalf("%+v", all)
	}

	_, err = s.CreateUser(ctx, store.User{Name: "Admin", Email: "a@x.id", PasswordHash: "h", IsSuperAdmin: true})
	must(t, err)
	u, err := s.UserByEmail(ctx, "A@X.ID")
	must(t, err)
	if !u.IsSuperAdmin || u.Name != "Admin" || u.PasswordHash != "h" {
		t.Fatalf("%+v", u)
	}
	for _, err := range []error{
		second(s.UserByEmail(ctx, "b@x.id")), second(s.CameraByID(ctx, 999)), second(s.RecordingByID(ctx, 999)),
	} {
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("mau ErrNotFound, dapat %v", err)
		}
	}
}

func TestRecordingFileCanBeCleared(t *testing.T) {
	s := storetest.New(t)
	r, err := s.InsertRecording(ctx, rec("a", seedCamera(t, s), t0))
	must(t, err)
	for _, id := range []string{"drive-1", ""} {
		must(t, s.SetRecordingFile(ctx, r.ID, id))
		got, err := s.RecordingByID(ctx, r.ID)
		must(t, err)
		if got.GDriveFileID != id {
			t.Fatalf("dapat %q, mau %q", got.GDriveFileID, id)
		}
	}
}

func second[T any](_ T, err error) error { return err }
