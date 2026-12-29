package drive_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
)

var ctx = context.Background()

func setup(t *testing.T) (*drive.Client, *drivetest.Fake) {
	t.Helper()
	f := drivetest.New()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return drivetest.Client(srv.URL), f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, url string, data []byte) int {
	t.Helper()
	req, err := http.NewRequest("PUT", url, bytes.NewReader(data))
	must(t, err)
	res, err := http.DefaultClient.Do(req) // sengaja tanpa Authorization
	must(t, err)
	res.Body.Close()
	return res.StatusCode
}

func TestUploadRoundTrip(t *testing.T) {
	c, f := setup(t)
	data := []byte("isi video palsu")
	id, err := c.NewID(ctx)
	must(t, err)
	folder, err := c.EnsureFolder(ctx, "CCTV", "")
	must(t, err)
	if _, err := c.Stat(ctx, id); !errors.Is(err, drive.ErrNotFound) {
		t.Fatalf("Stat sebelum unggah: %v", err)
	}
	spec := drive.UploadSpec{ID: id, Name: "a.mp4", ParentID: folder, Size: int64(len(data))}
	url, err := c.StartUpload(ctx, spec)
	must(t, err)
	if code := put(t, url, data); code != 200 {
		t.Fatalf("PUT %d", code)
	}

	info, err := c.Stat(ctx, id)
	must(t, err)
	sum := md5.Sum(data)
	if info.ID != id || info.Size != int64(len(data)) || info.MD5 != hex.EncodeToString(sum[:]) || info.Trashed {
		t.Fatalf("%+v", info)
	}
	if got := f.Path(id); got != "CCTV/a.mp4" {
		t.Fatalf("lokasi %q", got)
	}

	res, err := c.Open(ctx, id, "bytes=2-5")
	must(t, err)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || string(body) != string(data[2:6]) || res.Header.Get("Content-Range") != "bytes 2-5/15" {
		t.Fatalf("%d %q %q", res.StatusCode, body, res.Header.Get("Content-Range"))
	}

	if url, err := c.StartUpload(ctx, spec); err == nil && put(t, url, data) != 409 {
		t.Fatal("ID yang sudah terpakai harus ditolak")
	}
	must(t, c.Delete(ctx, id))
	must(t, c.Delete(ctx, id))
	if _, err := c.Stat(ctx, id); !errors.Is(err, drive.ErrNotFound) {
		t.Fatalf("setelah hapus: %v", err)
	}
}

func TestEnsureFolderConcurrent(t *testing.T) {
	c, f := setup(t)
	ids := make([]string, 10)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], _ = c.EnsureFolder(ctx, `Gedung 'A' \ 1`, "") })
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("ID folder berbeda: %v", ids)
		}
	}
	if f.Folders() != 1 {
		t.Fatalf("%d folder", f.Folders())
	}
	// klien baru (server restart) menemukan folder lama
	c2 := &drive.Client{HTTP: c.HTTP, APIBase: c.APIBase, UploadBase: c.UploadBase}
	again, err := c2.EnsureFolder(ctx, `Gedung 'A' \ 1`, "")
	must(t, err)
	if again != ids[0] || f.Folders() != 1 {
		t.Fatal("folder dibuat ganda setelah restart")
	}
}

func TestErrorsHideNothingUseful(t *testing.T) {
	c, f := setup(t)
	f.Fail(500)
	_, err := c.NewID(ctx)
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("%v", err)
	}
}

func TestCheckPasses(t *testing.T) {
	c, f := setup(t)
	var out strings.Builder
	must(t, drive.Check(ctx, c, http.DefaultClient, &out))
	if !strings.HasSuffix(strings.TrimSpace(out.String()), "LULUS") || len(f.Files()) != 0 {
		t.Fatalf("%s\nsisa file: %v", out.String(), f.Files())
	}
}

func TestCheckReportsRejectedUpload(t *testing.T) {
	c, f := setup(t)
	f.RequireTokenOnUpload()
	var out strings.Builder
	if err := drive.Check(ctx, c, http.DefaultClient, &out); err == nil {
		t.Fatal("harus gagal")
	}
	if !strings.Contains(out.String(), "GAGAL: unggah tanpa token ditolak (401)") {
		t.Fatal(out.String())
	}
}

func TestRetriesTransientErrors(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"ids":["abc123"]}`)
		}
	}))
	defer srv.Close()

	c := &drive.Client{HTTP: srv.Client(), APIBase: srv.URL, UploadBase: srv.URL}
	id, err := c.NewID(ctx)
	must(t, err)
	if id != "abc123" || calls != 3 {
		t.Fatalf("id=%q calls=%d, want abc123 and 3", id, calls)
	}

	// Non-idempotent POST must not retry on 500.
	var postCalls int
	postSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postCalls++
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"files":[]}`)
	}))
	defer postSrv.Close()
	c2 := &drive.Client{HTTP: postSrv.Client(), APIBase: postSrv.URL, UploadBase: postSrv.URL}
	if _, err := c2.EnsureFolder(ctx, "NETRA", ""); err == nil {
		t.Fatal("expected error for POST 500")
	}
	if postCalls != 1 {
		t.Fatalf("POST 500 retried %d times, want 1", postCalls)
	}
}
