package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
)

func streamURL(id int64) string { return fmt.Sprintf("/api/recordings/%d/stream", id) }

func TestStream(t *testing.T) {
	e := newEdgeEnv(t)
	data := strings.Repeat("0123456789", 10)
	id := e.upload(e.segment("a", data))
	c := cookie(e.session())
	url := streamURL(id)

	e.want(e.do("GET", url, nil), 401, "")
	e.want(e.do("GET", url, nil, e.key), 401, "")

	w := e.do("GET", url, nil, c)
	e.want(w, 200, data)
	for k, v := range map[string]string{"Content-Type": "video/mp4", "Accept-Ranges": "bytes", "Cache-Control": "no-store",
		"Content-Length": "100", "X-Goog-Rahasia": "", "Last-Modified": ""} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, mau %q", k, got, v)
		}
	}

	for rng, want := range map[string]struct {
		code         int
		body, crange string
	}{
		"bytes=10-19":     {206, "0123456789", "bytes 10-19/100"},
		"bytes=95-":       {206, "56789", "bytes 95-99/100"},
		"bytes=-3":        {206, "789", "bytes 97-99/100"},
		"bytes=99999-":    {416, "", "bytes */100"},
		"bytes=0-1,5-6":   {200, data, ""},
		"abc":             {200, data, ""},
		"bytes=0-1\r\nX:": {200, data, ""},
	} {
		w := e.do("GET", url, nil, c, header("Range", rng))
		if w.Code != want.code || w.Header().Get("Content-Range") != want.crange || (want.code != 416 && w.Body.String() != want.body) {
			t.Errorf("%q: %d %q %q", rng, w.Code, w.Header().Get("Content-Range"), w.Body)
		}
	}
}

func TestStreamMissing(t *testing.T) {
	e := newEdgeEnv(t)
	c := cookie(e.session())
	pending := e.start(e.segment("b", "belum")).RecordingID
	id := e.upload(e.segment("a", "video"))
	for _, path := range []string{streamURL(pending), streamURL(999), "/api/recordings/abc/stream"} {
		e.want(e.do("GET", path, nil, c), 404, "")
	}

	e.fake.Fail(500)
	w := e.do("HEAD", streamURL(id), nil, c)
	if w.Code != 200 || w.Header().Get("Content-Length") != "5" || w.Header().Get("Accept-Ranges") != "bytes" {
		t.Errorf("HEAD tidak boleh memanggil Drive: %d %v", w.Code, w.Header())
	}
	e.want(e.do("GET", streamURL(id), nil, c), 502, `{"error":"drive_unavailable"}`)
	e.fake.Fail(0)
	e.fake.Remove(e.fake.Files()[0].ID)
	e.want(e.do("GET", streamURL(id), nil, c), 404, "")
}

func TestStreamClientGone(t *testing.T) {
	e := newEdgeEnv(t)
	id := e.upload(e.segment("a", "video"))
	c := e.session()

	gone := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.Write(make([]byte, 64<<10)) // cukup besar agar sampai ke penonton
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(gone)
	}))
	defer slow.Close()
	e.srv.Drive = &drive.Client{HTTP: slow.Client(), APIBase: slow.URL, UploadBase: slow.URL}
	front := httptest.NewServer(e.h)
	defer front.Close()

	req, _ := http.NewRequest("GET", front.URL+streamURL(id), nil)
	req.AddCookie(c)
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	must(t, err)
	io.ReadFull(res.Body, make([]byte, 4))
	res.Body.Close()
	select {
	case <-gone:
	case <-time.After(2 * time.Second):
		t.Fatal("koneksi ke Drive masih terbuka setelah penonton pergi")
	}
}

func TestListRecordings(t *testing.T) {
	e := newEdgeEnv(t)
	c := cookie(e.session())
	s := e.segment("a", "video")                  // 17:30–17:35Z
	s.body["started_at"] = "2026-12-27T16:58:00Z" // 23:58–00:03 WIB
	id := e.upload(s)
	e.start(e.segment("b", "belum selesai"))

	list := func(from, to string) *httptest.ResponseRecorder {
		return e.do("GET", fmt.Sprintf("/api/cameras/%d/recordings?from=%s&to=%s", e.cam, from, to), nil, c)
	}
	row := fmt.Sprintf(`[{"id":%d,"started_at":"2026-12-27T16:58:00Z","duration_ms":300000,"file_size":5}]`, id)
	e.want(list("2026-12-26T17:00:00Z", "2026-12-27T17:00:00Z"), 200, row)
	e.want(list("2026-12-27T17:00:00Z", "2026-12-28T17:00:00Z"), 200, row)
	e.want(list("2026-12-28T17:00:00Z", "2026-12-29T17:00:00Z"), 200, `[]`)
	for _, bad := range [][2]string{{"", ""}, {"kemarin", "2026-12-27T17:00:00Z"},
		{"2026-12-27T17:00:00Z", "2026-12-26T17:00:00Z"}, {"2026-11-01T00:00:00Z", "2026-12-27T00:00:00Z"}} {
		e.want(list(bad[0], bad[1]), 400, `{"error":"invalid_request"}`)
	}
	e.want(e.do("GET", "/api/cameras/999/recordings?from=2026-12-26T17:00:00Z&to=2026-12-27T17:00:00Z", nil, c), 404, "")
}

// Kalender menandai hari menurut jam gedung, bukan UTC.
func TestRecordingDays(t *testing.T) {
	e := newEdgeEnv(t)
	c := cookie(e.session())
	days := func(cam int64) *httptest.ResponseRecorder {
		return e.do("GET", fmt.Sprintf("/api/cameras/%d/recording-days", cam), nil, c)
	}
	e.want(days(e.cam), 200, `{"days":[],"retention_days":30}`)
	e.recordingAt("a", "2026-12-25T16:59:00Z", 1000, "satu") // 25 Des 23:59 WIB
	e.recordingAt("b", "2026-12-25T17:00:00Z", 1000, "dua")  // 26 Des 00:00 WIB
	e.recordingAt("c", "2026-12-27T05:00:00Z", 1000, "tiga")
	pending := e.segment("d", "belum selesai")
	pending.body["started_at"] = "2026-12-20T05:00:00Z"
	e.start(pending)
	e.want(days(e.cam), 200, `{"days":["2026-12-25","2026-12-26","2026-12-27"],"retention_days":30}`)
	e.want(days(999), 404, "")
}

func TestBrowseHasNoSecrets(t *testing.T) {
	e := newEdgeEnv(t)
	e.upload(e.segment("a", "video"))
	// Penonton biasa di kedua gedung: tidak boleh menerima URL, kode, atau apa pun tentang Drive.
	e.addUser("lihat@contoh.id", false)
	u, err := e.srv.Store.UserByEmail(ctx, "lihat@contoh.id")
	must(t, err)
	for _, cam := range []int64{e.cam, e.otherCam} {
		v, err := e.srv.Store.CameraByID(ctx, cam)
		must(t, err)
		must(t, e.srv.Store.SetWorkspacePermission(ctx, u.ID, v.WorkspaceID, "viewer", false))
	}
	c := cookie(e.login("lihat@contoh.id", password).Result().Cookies()[0])
	w := e.do("GET", "/api/workspaces", nil, c)
	var ws []struct {
		ID                   int64
		Slug, Name, Timezone string
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &ws))
	if len(ws) != 2 || ws[0].Slug != "gedung-1" || ws[0].Timezone != "Asia/Jakarta" {
		t.Fatalf("%+v", ws)
	}
	cams := e.do("GET", fmt.Sprintf("/api/workspaces/%d/cameras", ws[0].ID), nil, c)
	e.want(cams, 200, fmt.Sprintf(`[{"id":%d,"code":"gerbang","name":"GERBANG","is_active":true,"can_download":false}]`, e.cam))
	recs := e.do("GET", fmt.Sprintf("/api/cameras/%d/recordings?from=2026-12-27T00:00:00Z&to=2026-12-28T00:00:00Z", e.cam), nil, c)
	all := strings.ToLower(w.Body.String() + cams.Body.String() + recs.Body.String())
	for _, secret := range []string{"rtsp", "kode", "drive", "file-", "md5"} {
		if strings.Contains(all, secret) {
			t.Errorf("respons memuat %q: %s", secret, all)
		}
	}
	for _, path := range []string{"/api/workspaces", "/api/workspaces/1/cameras", "/api/cameras/1/recordings"} {
		e.want(e.do("GET", path, nil), 401, "")
	}
}

func TestWebFiles(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>halo"), 0o644))
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "api") })
	h := WithWeb(api, dir)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w := get("/")
	if w.Body.String() != "<p>halo" || w.Header().Get("Content-Security-Policy") != "default-src 'self'; img-src 'self' blob:; media-src 'self' blob:; frame-ancestors 'none'" ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Referrer-Policy") != "same-origin" ||
		w.Header().Get("Cache-Control") != "private, no-cache" { // tanpa ini Cloudflare menahan skrip lama sesudah diperbarui
		t.Errorf("%s %v", w.Body, w.Header())
	}
	// Peramban yang pernah masuk tidak boleh lagi dibujuk lewat http biasa.
	for _, path := range []string{"/", "/api/me"} {
		if got := get(path).Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
			t.Errorf("%s: HSTS %q", path, got)
		}
	}
	if get("/api/me").Body.String() != "api" || get("/healthz").Body.String() != "api" || get("/tidak-ada").Code != 404 {
		t.Error("rute salah")
	}
}
