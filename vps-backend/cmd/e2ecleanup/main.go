// e2ecleanup menghapus permanen folder Drive buatan testkit/e2e.sh --real-drive.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
)

const testPrefix = "CCTV-e2e-"

func main() {
	root := flag.String("root", "", "nama folder uji")
	flag.Parse()
	cfg, ctx := config.Read(), context.Background()
	c, err := drive.NewClient(ctx, cfg.DriveClientFile, cfg.DriveTokenFile)
	if err == nil {
		err = cleanup(ctx, c, *root)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gagal:", err)
		os.Exit(1)
	}
}

func cleanup(ctx context.Context, c *drive.Client, name string) error {
	if !strings.HasPrefix(name, testPrefix) {
		return errors.New("hanya folder berawalan " + testPrefix + " yang boleh dihapus")
	}
	id, err := c.EnsureFolder(ctx, name, "")
	if err != nil {
		return err
	}
	return c.Delete(ctx, id)
}
