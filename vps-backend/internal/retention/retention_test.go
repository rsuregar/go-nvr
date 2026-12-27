package retention

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

var ctx = context.Background()

type env struct {
	*Job
	t     *testing.T
	s     *store.Store
	fake  *drivetest.Fake
	drive *drive.Client
	cam   int64
	ids   map[string]int64
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newEnv(t *testing.T) *env {
	t.Parallel()
	e := &env{t: t, s: storetest.New(t), fake: drivetest.New(), ids: map[string]int64{}}
	srv := httptest.NewServer(e.fake)
	t.Cleanup(srv.Close)
	e.drive = drivetest.Client(srv.URL)
	ws, err := e.s.CreateWorkspace(ctx, store.Workspace{Slug: "g", Name: "g", Timezone: "Asia/Jakarta"}, [32]byte{1})
	must(t, err)
	e.cam, err = e.s.CreateCamera(ctx, store.Camera{WorkspaceID: ws, Code: "c", Name: "C", RTSPURL: "rtsp://x", IsActive: true})
	must(t, err)
	e.Job = &Job{Store: e.s, Drive: e.drive, Days: 30, Now: time.Now}
	return e
}

// add membuat satu rekaman siap, lengkap dengan file 10 byte di Drive.
func (e *env) add(name string, age time.Duration, uncertain bool) {
	id, err := e.drive.NewID(ctx)
	must(e.t, err)
	url, err := e.drive.StartUpload(ctx, drive.UploadSpec{ID: id, Name: name, ParentID: "root", Size: 10})
	must(e.t, err)
	req, _ := http.NewRequest("PUT", url, bytes.NewReader([]byte("0123456789")))
	res, err := http.DefaultClient.Do(req)
	must(e.t, err)
	res.Body.Close()
	rec, err := e.s.InsertRecording(ctx, store.Recording{SegmentUID: name, CameraID: e.cam,
		StartedAt: time.Now().Add(-age), DurationMS: 1000, FileSize: 10, MD5: "x", TimeUncertain: uncertain})
	must(e.t, err)
	must(e.t, e.s.SetRecordingFile(ctx, rec.ID, id))
	must(e.t, e.s.MarkReady(ctx, rec.ID))
	e.ids[name] = rec.ID
}

// left mengembalikan rekaman yang masih ada di database, dan memastikan file Drive-nya sejalan.
func (e *env) left() (names []string) {
	for name, id := range e.ids {
		if _, err := e.s.RecordingByID(ctx, id); err == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var files []string
	for _, f := range e.fake.Files() {
		if p := e.fake.Path(f.ID); p != "" {
			files = append(files, p[len(p)-1:])
		}
	}
	slices.Sort(files)
	if !slices.Equal(names, files) {
		e.t.Errorf("database %v, Drive %v", names, files)
	}
	return names
}

func (e *env) run(expired, early int) {
	e.t.Helper()
	got, err := e.Run(ctx)
	if err != nil || got != (Result{Expired: expired, Early: early}) {
		e.t.Fatalf("Run = %+v, %v; mau %d/%d", got, err, expired, early)
	}
}

const day = 24 * time.Hour

func TestExpiredRemoved(t *testing.T) {
	e := newEnv(t)
	e.add("a", 31*day, false)
	e.add("b", 29*day, false)
	e.run(1, 0)
	if got := e.left(); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("tersisa %v", got)
	}
}

// Jam STB salah tidak boleh membuat rekaman baru langsung terhapus.
func TestUncertainUsesUploadTime(t *testing.T) {
	e := newEnv(t)
	e.add("a", 400*day, true)
	e.run(0, 0)
	e.Now = func() time.Time { return time.Now().Add(31 * day) }
	e.run(1, 0)
}

// Unggahan yang tidak pernah selesai ikut dibersihkan, dihitung sejak dicatat.
func TestStaleUploadRemoved(t *testing.T) {
	e := newEnv(t)
	rec, err := e.s.InsertRecording(ctx, store.Recording{SegmentUID: "u", CameraID: e.cam,
		StartedAt: time.Now().Add(-40 * day), DurationMS: 1, FileSize: 1, MD5: "x"})
	must(t, err)
	e.run(0, 0) // baru saja dicatat: STB mungkin masih mengunggah
	e.Now = func() time.Time { return time.Now().Add(31 * day) }
	e.run(1, 0)
	if _, err := e.s.RecordingByID(ctx, rec.ID); err == nil {
		t.Fatal("masih ada")
	}
}

func TestDriveErrorKeepsRow(t *testing.T) {
	e := newEnv(t)
	e.add("a", 31*day, false)
	e.fake.Fail(500)
	if _, err := e.Run(ctx); err == nil {
		t.Fatal("harus error")
	}
	e.fake.Fail(0)
	if got := e.left(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("tersisa %v", got)
	}
}

func TestFullDeletesOldest(t *testing.T) {
	e := newEnv(t)
	e.add("a", 5*day, false)
	e.add("b", 4*day, false)
	e.add("c", 3*day, false)
	e.fake.SetQuota(100, 94)
	e.run(0, 0)
	e.fake.SetQuota(100, 96) // membuang satu file 10 byte sudah cukup
	e.run(0, 1)
	if got := e.left(); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("tersisa %v", got)
	}
}

func TestFullKeepsLastDay(t *testing.T) {
	e := newEnv(t)
	e.add("a", 25*time.Hour, false)
	e.add("b", 23*time.Hour, false)
	e.add("c", time.Hour, false)
	e.fake.SetQuota(100, 100) // penuh oleh file lain
	e.run(0, 1)
	if got := e.left(); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("tersisa %v", got)
	}
}

// Angka hari yang kelewat besar meluap menjadi batas di masa depan: semua akan terhapus.
func TestHugeDaysDeletesNothing(t *testing.T) {
	e := newEnv(t)
	e.add("a", day, false)
	e.Days = 999999
	if _, err := e.Run(ctx); err == nil {
		t.Fatal("harus ditolak")
	}
	if got := e.left(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("tersisa %v", got)
	}
}

func (e *env) stuck(name string) {
	rec, err := e.s.RecordingByID(ctx, e.ids[name])
	must(e.t, err)
	e.fake.FailDelete(rec.GDriveFileID)
}

// Satu file yang tidak bisa dihapus tidak boleh mematikan perlindungan Drive penuh.
func TestStuckFileDoesNotBlockFreeSpace(t *testing.T) {
	e := newEnv(t)
	e.add("a", 31*day, false)
	e.add("b", 5*day, false)
	e.add("c", 3*day, false)
	e.stuck("a")
	e.fake.SetQuota(100, 96)
	got, err := e.Run(ctx)
	if err == nil || got != (Result{Early: 1}) {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	if left := e.left(); !slices.Equal(left, []string{"a", "c"}) {
		t.Fatalf("tersisa %v", left)
	}
}

func TestOnlyStuckFilesStops(t *testing.T) {
	e := newEnv(t)
	e.add("a", 5*day, false)
	e.stuck("a")
	e.fake.SetQuota(100, 100)
	if _, err := e.Run(ctx); err == nil {
		t.Fatal("harus error")
	}
}

func TestUnlimitedQuota(t *testing.T) {
	e := newEnv(t)
	e.add("a", 5*day, false)
	e.fake.SetQuota(0, 1<<60)
	e.run(0, 0)
}
