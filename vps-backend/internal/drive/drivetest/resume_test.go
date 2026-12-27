package drivetest_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
)

func put(url, contentRange string, data []byte) (*http.Response, error) {
	req, err := http.NewRequest("PUT", url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if contentRange != "" {
		req.Header.Set("Content-Range", contentRange)
	}
	res, err := http.DefaultClient.Do(req)
	if err == nil {
		res.Body.Close()
	}
	return res, err
}

func TestResume(t *testing.T) {
	ctx := context.Background()
	fake := drivetest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	c := drivetest.Client(srv.URL)
	data := []byte("0123456789")
	id, _ := c.NewID(ctx)
	url, err := c.StartUpload(ctx, drive.UploadSpec{ID: id, Name: "a.mp4", ParentID: "root", Size: int64(len(data))})
	if err != nil {
		t.Fatal(err)
	}
	fake.CutNextUpload(3)
	if _, err := put(url, "", data); err == nil {
		t.Fatal("unggahan harus putus")
	}
	res, err := put(url, "bytes */10", nil)
	if err != nil || res.StatusCode != 308 || res.Header.Get("Range") != "bytes=0-2" {
		t.Fatalf("tanya: %v %v", res, err)
	}
	if res, err = put(url, "bytes 3-9/10", data[3:]); err != nil || res.StatusCode != 200 {
		t.Fatalf("lanjut: %v %v", res, err)
	}
	info, err := c.Stat(ctx, id)
	sum := md5.Sum(data)
	if err != nil || info.Size != 10 || info.MD5 != hex.EncodeToString(sum[:]) {
		t.Fatalf("%+v %v", info, err)
	}
	if res, err = put(url, "bytes */10", nil); err != nil || res.StatusCode != 200 {
		t.Fatalf("tanya setelah lengkap: %v %v", res, err)
	}
}
