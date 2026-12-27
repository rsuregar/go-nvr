package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

var cached = []recorder.Camera{{ID: 1, Code: "gerbang", RTSPURL: "rtsp://a/1", RTSPSubURL: "rtsp://a/2"}}

func TestCameraCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cameras.json")
	if err := saveCameras(path, cached); err != nil {
		t.Fatal(err)
	}
	got, err := loadCameras(path)
	if err != nil || !slices.Equal(got, cached) {
		t.Fatalf("%+v, %v", got, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("izin %v: berkas berisi kode kamera", info.Mode().Perm())
	}
}

func TestCameraCacheMissing(t *testing.T) {
	got, err := loadCameras(filepath.Join(t.TempDir(), "cameras.json"))
	if got != nil || err != nil {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestCameraCacheCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cameras.json")
	os.WriteFile(path, []byte("{rusak"), 0o600)
	if _, err := loadCameras(path); err == nil {
		t.Fatal("harus error")
	}
}

func TestSyncKeepsCacheOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cameras.json")
	saveCameras(path, cached)
	var applied [][]recorder.Camera
	apply := func(c []recorder.Camera) { applied = append(applied, c) }
	down := func(context.Context) ([]recorder.Camera, error) { return nil, errors.New("server mati") }
	if err := syncConfig(context.Background(), down, path, apply); err == nil {
		t.Fatal("harus error")
	}
	if got, _ := loadCameras(path); len(applied) != 0 || !slices.Equal(got, cached) {
		t.Fatalf("diterapkan %v, tersimpan %v", applied, got)
	}
	none := func(context.Context) ([]recorder.Camera, error) { return []recorder.Camera{}, nil }
	if err := syncConfig(context.Background(), none, path, apply); err != nil {
		t.Fatal(err)
	}
	if got, err := loadCameras(path); len(applied) != 1 || len(applied[0]) != 0 || len(got) != 0 || err != nil {
		t.Fatalf("diterapkan %v, tersimpan %v %v", applied, got, err)
	}
}
