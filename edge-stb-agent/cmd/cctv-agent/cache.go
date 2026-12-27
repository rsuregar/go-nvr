package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

// Config terakhir disimpan supaya STB yang menyala saat server mati tetap merekam.

func saveCameras(path string, cams []recorder.Camera) error {
	b, err := json.Marshal(cams)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".cameras-*") // CreateTemp memakai izin 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // listrik mati sesaat setelah ini tidak boleh menyisakan berkas kosong
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// loadCameras mengembalikan nil tanpa error bila belum pernah ada config.
func loadCameras(path string) ([]recorder.Camera, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cams []recorder.Camera
	if err := json.Unmarshal(b, &cams); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cams, nil
}

// syncConfig menerapkan dan menyimpan config terbaru. Bila server tidak menjawab, yang lama tetap berlaku.
func syncConfig(ctx context.Context, fetch func(context.Context) ([]recorder.Camera, error), path string,
	apply func([]recorder.Camera)) error {
	cams, err := fetch(ctx)
	if err != nil {
		return err
	}
	apply(cams)
	if err := saveCameras(path, cams); err != nil {
		slog.Warn("config tidak bisa disimpan", "err", err)
	}
	return nil
}
