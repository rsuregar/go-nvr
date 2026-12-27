package api

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

type edgeEnv struct {
	*env
	fake     *drivetest.Fake
	key      opt
	cam      int64
	otherKey opt
	otherCam int64
}

func newEdgeEnv(t *testing.T) *edgeEnv {
	t.Helper()
	e := &edgeEnv{env: newEnv(t), fake: drivetest.New()}
	srv := httptest.NewServer(e.fake)
	t.Cleanup(srv.Close)
	e.srv.Drive = drivetest.Client(srv.URL)
	e.key, e.cam = e.addWorkspace("gedung-1", "gerbang")
	e.otherKey, e.otherCam = e.addWorkspace("gedung-2", "lobi")
	return e
}

func (e *edgeEnv) addWorkspace(slug, code string) (opt, int64) {
	e.t.Helper()
	key, hash := auth.NewToken()
	ws, err := e.srv.Store.CreateWorkspace(ctx, store.Workspace{Slug: slug, Name: slug, Timezone: "Asia/Jakarta"}, hash)
	must(e.t, err)
	cam, err := e.srv.Store.CreateCamera(ctx, store.Camera{WorkspaceID: ws, Code: code, Name: strings.ToUpper(code),
		RTSPURL: "rtsp://admin:KODE@10.0.0.2/" + code, IsActive: true})
	must(e.t, err)
	return header("Authorization", "Bearer "+key), cam
}

type segment struct {
	data []byte
	body map[string]any
}

func (e *edgeEnv) segment(uid string, data string) segment {
	sum := md5.Sum([]byte(data))
	return segment{[]byte(data), map[string]any{
		"segment_uid": strings.Repeat(uid, 32), "camera_id": e.cam, "started_at": "2026-12-27T17:30:00Z",
		"duration_ms": 300000, "size": len(data), "md5": hex.EncodeToString(sum[:]),
	}}
}

type uploadReply struct {
	RecordingID int64  `json:"recording_id"`
	Status      string `json:"status"`
	UploadURL   string `json:"upload_url"`
}

func (e *edgeEnv) start(s segment) uploadReply {
	e.t.Helper()
	w := e.do("POST", "/api/edge/uploads", s.body, e.key)
	if w.Code != 200 {
		e.t.Fatalf("uploads: %d %s", w.Code, w.Body)
	}
	var out uploadReply
	must(e.t, json.Unmarshal(w.Body.Bytes(), &out))
	return out
}

func (e *edgeEnv) put(url string, data []byte) {
	e.t.Helper()
	req, _ := http.NewRequest("PUT", url, bytes.NewReader(data))
	res, err := http.DefaultClient.Do(req)
	must(e.t, err)
	res.Body.Close()
	if res.StatusCode != 200 {
		e.t.Fatalf("PUT %d", res.StatusCode)
	}
}

func (e *edgeEnv) complete(id int64, key opt) *httptest.ResponseRecorder {
	return e.do("POST", fmt.Sprintf("/api/edge/uploads/%d/complete", id), nil, key)
}

func (e *edgeEnv) upload(s segment) int64 {
	e.t.Helper()
	r := e.start(s)
	e.put(r.UploadURL, s.data)
	e.want(e.complete(r.RecordingID, e.key), 200, `{"status":"ready"}`)
	return r.RecordingID
}

func TestEdgeAuth(t *testing.T) {
	e := newEdgeEnv(t)
	for _, o := range []opt{header("X", "x"), header("Authorization", "Bearer salah"), cookie(e.session())} {
		e.want(e.do("GET", "/api/edge/config", nil, o), 401, "")
		e.want(e.do("POST", "/api/edge/uploads", e.segment("a", "x").body, o), 401, "")
	}
	_, err := e.srv.Store.CreateCamera(ctx, store.Camera{WorkspaceID: 1, Code: "mati", Name: "Mati", RTSPURL: "rtsp://x/y"})
	must(t, err)
	e.want(e.do("GET", "/api/edge/config", nil, e.key), 200, fmt.Sprintf(
		`{"cameras":[{"id":%d,"code":"gerbang","name":"GERBANG","rtsp_url":"rtsp://admin:KODE@10.0.0.2/gerbang"}],"workspace":"gedung-1"}`, e.cam))
}

func TestUploadFlow(t *testing.T) {
	e := newEdgeEnv(t)
	id := e.upload(e.segment("a", "video satu"))
	files := e.fake.Files()
	if len(files) != 1 {
		t.Fatalf("%d file", len(files))
	}
	// 17:30Z = 00:30 WIB hari berikutnya
	if got := e.fake.Path(files[0].ID); got != "CCTV/gedung-1/gerbang/2026-12-28/gerbang_20261228-003000_aaaaaaaa.mp4" {
		t.Errorf("lokasi %s", got)
	}
	r, err := e.srv.Store.RecordingByID(ctx, id)
	must(t, err)
	if r.Status != "ready" || r.GDriveFileID != files[0].ID {
		t.Errorf("%+v", r)
	}
	if again := e.start(e.segment("a", "video satu")); again.Status != "ready" || again.UploadURL != "" || again.RecordingID != id {
		t.Errorf("%+v", again)
	}
	e.want(e.complete(id, e.key), 200, `{"status":"ready"}`)
}

func TestCompleteLostThenRetry(t *testing.T) {
	e := newEdgeEnv(t)
	s := e.segment("a", "video")
	r := e.start(s)
	e.put(r.UploadURL, s.data)
	if again := e.start(s); again.Status != "ready" {
		t.Errorf("%+v", again)
	}
	if n := len(e.fake.Files()); n != 1 {
		t.Errorf("%d file di Drive", n)
	}
}

func TestInterruptedUploadStartsOver(t *testing.T) {
	e := newEdgeEnv(t)
	s := e.segment("a", "video")
	first := e.start(s) // PUT tidak pernah selesai
	e.want(e.complete(first.RecordingID, e.key), 409, `{"error":"not_uploaded"}`)
	e.upload(s)
	if n := len(e.fake.Files()); n != 1 {
		t.Errorf("%d file di Drive", n)
	}
}

func TestCorruptUpload(t *testing.T) {
	e := newEdgeEnv(t)
	s := e.segment("a", "video")
	e.fake.CorruptNextUpload()
	r := e.start(s)
	e.put(r.UploadURL, s.data)
	e.want(e.complete(r.RecordingID, e.key), 409, `{"error":"mismatch"}`)
	if n := len(e.fake.Files()); n != 0 {
		t.Errorf("file rusak masih ada: %d", n)
	}
	e.upload(s)

	// complete tidak sempat dipanggil: uploads yang diulang juga harus menemukan kerusakan
	s = e.segment("b", "video dua")
	e.fake.CorruptNextUpload()
	e.put(e.start(s).UploadURL, s.data)
	e.upload(s)
	if n := len(e.fake.Files()); n != 2 {
		t.Errorf("%d file di Drive", n)
	}
}

func TestSegmentRebuiltWithDifferentBytes(t *testing.T) {
	e := newEdgeEnv(t)
	e.start(e.segment("a", "versi lama"))
	e.upload(e.segment("a", "versi baru lebih panjang"))
	r, err := e.srv.Store.RecordingByID(ctx, 1)
	must(t, err)
	if r.FileSize != int64(len("versi baru lebih panjang")) {
		t.Errorf("%+v", r)
	}
}

func TestFolderDeletedInDrive(t *testing.T) {
	e := newEdgeEnv(t)
	e.upload(e.segment("a", "satu"))
	day, err := e.srv.Drive.EnsureFolder(ctx, "CCTV", "")
	must(t, err)
	e.fake.Remove(day)
	for _, name := range []string{"gedung-1", "gerbang", "2026-12-28"} {
		id, err := e.srv.Drive.EnsureFolder(ctx, name, day)
		must(t, err)
		e.fake.Remove(id)
		day = id
	}
	e.upload(e.segment("b", "dua"))
}

// Menghapus folder lewat tampilan Drive hanya memindahkannya ke sampah: ID-nya tetap ada.
func TestFolderTrashedInDrive(t *testing.T) {
	e := newEdgeEnv(t)
	e.upload(e.segment("a", "satu"))
	folder := ""
	for _, name := range []string{"CCTV", "gedung-1", "gerbang", "2026-12-28"} {
		id, err := e.srv.Drive.EnsureFolder(ctx, name, folder)
		must(t, err)
		folder = id
	}
	e.fake.Trash(folder)

	s := e.segment("b", "dua")
	r := e.start(s)
	e.put(r.UploadURL, s.data)
	e.want(e.complete(r.RecordingID, e.key), 409, `{"error":"mismatch"}`)
	e.upload(s) // folder baru dibuat, tidak terus masuk ke sampah
}

func TestUploadTimeUncertain(t *testing.T) {
	e := newEdgeEnv(t)
	s := e.segment("a", "video")
	s.body["time_uncertain"] = true
	id := e.start(s).RecordingID
	r, err := e.srv.Store.RecordingByID(ctx, id)
	must(t, err)
	if !r.TimeUncertain {
		t.Fatalf("%+v", r)
	}
	// STB mendapat jam yang benar sebelum unggahan selesai.
	s.body["time_uncertain"], s.body["started_at"] = false, "2026-12-27T19:30:00Z"
	e.upload(s)
	r, err = e.srv.Store.RecordingByID(ctx, id)
	must(t, err)
	if r.TimeUncertain || r.StartedAt.Hour() != 19 {
		t.Fatalf("%+v", r)
	}
	// Sesudah lengkap, catatan tidak diubah lagi.
	s.body["time_uncertain"], s.body["started_at"] = true, "2026-12-27T01:00:00Z"
	e.start(s)
	r, err = e.srv.Store.RecordingByID(ctx, id)
	must(t, err)
	if r.TimeUncertain || r.StartedAt.Hour() != 19 {
		t.Fatalf("%+v", r)
	}
}

func TestUploadRejects(t *testing.T) {
	e := newEdgeEnv(t)
	for name, change := range map[string]any{
		"segment_uid": "../../etc", "md5": "xyz", "size": 0, "duration_ms": 0, "started_at": "1960-01-01T00:00:00Z",
	} {
		s := e.segment("a", "video")
		s.body[name] = change
		if w := e.do("POST", "/api/edge/uploads", s.body, e.key); w.Code != 400 {
			t.Errorf("%s=%v: %d", name, change, w.Code)
		}
	}
	for name, change := range map[string]any{"size": int64(5<<30) + 1, "duration_ms": 3600001} {
		s := e.segment("a", "video")
		s.body[name] = change
		e.want(e.do("POST", "/api/edge/uploads", s.body, e.key), 400, `{"error":"invalid_request"}`)
	}

	s := e.segment("a", "video")
	s.body["camera_id"] = e.otherCam
	e.want(e.do("POST", "/api/edge/uploads", s.body, e.key), 404, "")
	id := e.upload(e.segment("a", "video"))
	e.want(e.complete(id, e.otherKey), 404, "")
	e.want(e.complete(999, e.key), 404, "")

	// UID milik gedung lain tidak boleh membuka rekamannya
	s = e.segment("a", "video")
	s.body["camera_id"] = e.otherCam
	e.want(e.do("POST", "/api/edge/uploads", s.body, e.otherKey), 409, `{"error":"uid_conflict"}`)
}

func TestDriveDown(t *testing.T) {
	e := newEdgeEnv(t)
	e.fake.Fail(500)
	e.want(e.do("POST", "/api/edge/uploads", e.segment("a", "video").body, e.key), 502, `{"error":"drive_unavailable"}`)
	r, err := e.srv.Store.RecordingByID(ctx, 1)
	must(t, err)
	if r.Status != "uploading" {
		t.Errorf("%+v", r)
	}
	e.fake.Fail(0)
	e.upload(e.segment("a", "video"))
}
