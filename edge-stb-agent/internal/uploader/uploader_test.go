package uploader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/server"
)

var ctx = context.Background()

// fake meniru API server dan alamat unggah.
type fake struct {
	mu       sync.Mutex
	calls    []string
	uploaded map[string]string // uid -> isi
	putAuth  []string
	status   map[string]int // kunci "start:<uid1>", "put:<uid1>", "complete:<uid1>"
	ready    map[string]bool
	ids      []string
}

func (f *fake) fail(kind, uid string) (int, bool) {
	c, ok := f.status[kind+":"+uid[:1]]
	return c, ok
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(code int, v any) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.Method == "PUT":
		uid := strings.TrimPrefix(r.URL.Path, "/put/")
		body, _ := io.ReadAll(r.Body)
		f.calls = append(f.calls, "put:"+uid[:1])
		f.putAuth = append(f.putAuth, fmt.Sprintf("%q %d %d %s", r.Header.Get("Authorization"), r.ContentLength, len(body), r.Header.Get("Content-Type")))
		if code, ok := f.fail("put", uid); ok {
			reply(code, nil)
			return
		}
		f.uploaded[uid] = string(body)
		reply(200, map[string]string{})
	case r.Header.Get("Authorization") != "Bearer kunci":
		reply(401, map[string]string{"error": "unauthenticated"})
	case r.URL.Path == "/api/edge/uploads":
		var m finalize.Meta
		json.NewDecoder(r.Body).Decode(&m)
		f.calls = append(f.calls, "start:"+m.SegmentUID[:1])
		if code, ok := f.fail("start", m.SegmentUID); ok {
			reply(code, map[string]string{"error": "x"})
			return
		}
		f.ids = append(f.ids, m.SegmentUID)
		status := "uploading"
		if f.ready[m.SegmentUID[:1]] {
			status = "ready"
		}
		reply(200, map[string]any{"recording_id": len(f.ids), "status": status, "upload_url": "http://" + r.Host + "/put/" + m.SegmentUID})
	case strings.HasSuffix(r.URL.Path, "/complete"):
		var id int
		fmt.Sscanf(r.URL.Path, "/api/edge/uploads/%d/complete", &id)
		uid := f.ids[id-1]
		f.calls = append(f.calls, "complete:"+uid[:1])
		if code, ok := f.fail("complete", uid); ok {
			reply(code, map[string]string{"error": "x"})
			return
		}
		reply(200, map[string]string{"status": "ready"})
	default:
		reply(404, nil)
	}
}

type env struct {
	*Uploader
	t   *testing.T
	f   *fake
	srv *httptest.Server
}

func newEnv(t *testing.T) *env {
	f := &fake{uploaded: map[string]string{}, status: map[string]int{}, ready: map[string]bool{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &env{t: t, f: f, srv: srv, Uploader: &Uploader{API: server.New(srv.URL, "kunci"), HTTP: NewHTTPClient(), OutboxDir: t.TempDir()}}
}

func (e *env) add(letter string, minute int) (mp4, meta string) {
	uid := strings.Repeat(letter, 32)
	data := "video " + letter
	mp4, meta = filepath.Join(e.OutboxDir, uid+".mp4"), filepath.Join(e.OutboxDir, uid+".json")
	b, _ := json.Marshal(finalize.Meta{SegmentUID: uid, CameraID: 1, StartedAt: time.Date(2026, 12, 27, 3, minute, 0, 0, time.UTC),
		DurationMS: 1000, Size: int64(len(data)), MD5: strings.Repeat("0", 32)})
	os.WriteFile(mp4, []byte(data), 0o600)
	os.WriteFile(meta, b, 0o600)
	return mp4, meta
}

func gone(paths ...string) bool {
	return !slices.ContainsFunc(paths, func(p string) bool { _, err := os.Stat(p); return err == nil })
}

func (e *env) scan(want int, wantErr bool) {
	e.t.Helper()
	n, err := e.ScanOnce(ctx)
	if n != want || (err != nil) != wantErr {
		e.t.Fatalf("ScanOnce = %d, %v; mau %d, galat=%v (%v)", n, err, want, wantErr, e.f.calls)
	}
}

func TestUploadThenDelete(t *testing.T) {
	e := newEnv(t)
	mp4, meta := e.add("a", 0)
	e.scan(1, false)
	if !gone(mp4, meta) || e.f.uploaded[strings.Repeat("a", 32)] != "video a" || !slices.Equal(e.f.calls, []string{"start:a", "put:a", "complete:a"}) {
		t.Fatal(e.f.calls)
	}
	if want := []string{`"" 7 7 video/mp4`}; !slices.Equal(e.f.putAuth, want) {
		t.Errorf("PUT: %v", e.f.putAuth)
	}
}

func TestDeletesOnlyAfterReady(t *testing.T) {
	for _, code := range []int{409, 500} {
		e := newEnv(t)
		mp4, meta := e.add("a", 0)
		e.f.status["complete:a"] = code
		e.scan(0, true)
		if _, err := os.Stat(mp4); err != nil {
			t.Fatal("file terhapus sebelum ready")
		}
		delete(e.f.status, "complete:a")
		e.scan(1, false)
		if !gone(mp4, meta) {
			t.Fatal("masih ada")
		}
	}
}

func TestAlreadyReady(t *testing.T) {
	e := newEnv(t)
	mp4, meta := e.add("a", 0)
	e.f.ready["a"] = true
	e.scan(1, false)
	if !gone(mp4, meta) || !slices.Equal(e.f.calls, []string{"start:a"}) {
		t.Fatal(e.f.calls)
	}
}

func TestPutConflictGoesToComplete(t *testing.T) {
	e := newEnv(t)
	e.add("a", 0)
	e.f.status["put:a"] = 409
	e.scan(1, false)
	if !slices.Equal(e.f.calls, []string{"start:a", "put:a", "complete:a"}) {
		t.Fatal(e.f.calls)
	}
}

func TestOldestFirstAndContinue(t *testing.T) {
	e := newEnv(t)
	e.add("c", 10)
	e.add("b", 5)
	e.add("d", 15)
	e.f.status["start:b"] = 400
	e.f.status["put:c"] = 404 // sesi unggah kedaluwarsa
	e.scan(1, true)
	if want := []string{"start:b", "start:c", "put:c", "start:d", "put:d", "complete:d"}; !slices.Equal(e.f.calls, want) {
		t.Fatal(e.f.calls)
	}
}

func TestOutageStopsRound(t *testing.T) {
	for _, code := range []int{401, 429, 500, 502} {
		e := newEnv(t)
		e.add("a", 0)
		e.add("b", 5)
		e.f.status["start:a"] = code
		e.scan(0, true)
		if !slices.Equal(e.f.calls, []string{"start:a"}) {
			t.Errorf("%d: %v", code, e.f.calls)
		}
	}
	e := newEnv(t)
	mp4, _ := e.add("a", 0)
	e.srv.Close()
	e.scan(0, true)
	if _, err := os.Stat(mp4); err != nil {
		t.Fatal(err)
	}
}

func TestTruncatedFileDoesNotBlock(t *testing.T) {
	e := newEnv(t)
	bad, _ := e.add("a", 0)
	good, _ := e.add("b", 5)
	if err := os.Truncate(bad, 1); err != nil {
		t.Fatal(err)
	}
	e.scan(1, true)
	if !gone(good) || gone(bad) {
		t.Fatal("yang sehat harus terkirim, yang rusak tetap disimpan")
	}
}

func TestUnreadableMetaDoesNotBlock(t *testing.T) {
	e := newEnv(t)
	good, _ := e.add("b", 5)
	if err := os.Mkdir(filepath.Join(e.OutboxDir, "a.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.scan(1, true)
	if !gone(good) {
		t.Fatal("tertahan catatan yang tak terbaca")
	}
}

func TestReadErrorIsPerFile(t *testing.T) {
	e := newEnv(t)
	err := e.put(context.Background(), e.srv.URL+"/put/a", iotest.ErrReader(errors.New("sektor rusak")), 10)
	if !errors.Is(err, errFile) {
		t.Fatalf("galat baca harus hanya mengenai satu file: %v", err)
	}
}

func TestFailingItemGoesLast(t *testing.T) {
	e := newEnv(t)
	a, _ := e.add("a", 0)
	b, _ := e.add("b", 5)
	c, _ := e.add("c", 10)
	e.f.status["start:a"] = 502
	e.f.status["start:c"] = 502
	e.scan(0, true) // a gagal, putaran berhenti
	e.scan(1, true) // b lebih dulu, lalu c gagal
	if !gone(b) {
		t.Fatal("b tertahan oleh a")
	}
	e.scan(0, true) // giliran a lagi
	delete(e.f.status, "start:c")
	e.scan(1, true) // c tidak boleh tertahan oleh a
	if !gone(c) || gone(a) {
		t.Fatal("c tertahan oleh a")
	}
}

func TestLeftovers(t *testing.T) {
	e := newEnv(t)
	mp4, meta := e.add("a", 0)
	os.Remove(mp4) // mati setelah video dihapus
	os.WriteFile(filepath.Join(e.OutboxDir, strings.Repeat("e", 32)+".json"), []byte("{rusak"), 0o600)
	good, _ := e.add("b", 0)
	e.scan(1, true)
	if !gone(meta, good) {
		t.Fatal("sisa tidak dibersihkan")
	}
}
