package main

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
)

func TestCleanupOnlyTestFolder(t *testing.T) {
	srv := httptest.NewServer(drivetest.New())
	defer srv.Close()
	c, ctx := drivetest.Client(srv.URL), t.Context()
	keep, err := c.EnsureFolder(ctx, "CCTV", "")
	if err != nil {
		t.Fatal(err)
	}
	test, err := c.EnsureFolder(ctx, "CCTV-e2e-1", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "CCTV", "cctv-e2e-1", "arsip-CCTV-e2e-1"} {
		if err := cleanup(ctx, c, name); err == nil {
			t.Errorf("%q harus ditolak", name)
		}
	}
	if err := cleanup(ctx, c, "CCTV-e2e-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Stat(ctx, test); !errors.Is(err, drive.ErrNotFound) {
		t.Fatalf("folder uji masih ada: %v", err)
	}
	if _, err := c.Stat(ctx, keep); err != nil {
		t.Fatalf("folder asli ikut hilang: %v", err)
	}
}
