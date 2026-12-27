package drive

import (
	"context"
	"errors"
	"testing"
)

// Server yang dipasang sebelum Drive disambungkan: setiap panggilan gagal dengan sebab yang jelas.
func TestOff(t *testing.T) {
	ctx, c := context.Background(), Off()
	_, errID := c.NewID(ctx)
	_, errFolder := c.EnsureFolder(ctx, "NETRA", "")
	_, errStart := c.StartUpload(ctx, UploadSpec{ID: "x"})
	_, errStat := c.Stat(ctx, "x")
	_, _, errQuota := c.Quota(ctx)
	_, errOpen := c.Open(ctx, "x", "")
	for name, err := range map[string]error{"NewID": errID, "EnsureFolder": errFolder, "StartUpload": errStart,
		"Stat": errStat, "Quota": errQuota, "Open": errOpen, "Delete": c.Delete(ctx, "x")} {
		if !errors.Is(err, ErrOff) {
			t.Errorf("%s: %v", name, err)
		}
		if IsAuth(err) {
			t.Errorf("%s dianggap token ditolak", name)
		}
	}
}
