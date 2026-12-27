package recorder

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
)

const minFFmpeg = 5

var versionLine = regexp.MustCompile(`^ffmpeg version n?(\d+)\.`)

// CheckFFmpeg menolak FFmpeg lama: di versi 4, opsi -timeout berarti "tunggu koneksi masuk".
func CheckFFmpeg(ctx context.Context, path string) error {
	out, err := exec.CommandContext(ctx, path, "-version").Output()
	if err != nil {
		return fmt.Errorf("ffmpeg tidak bisa dijalankan: %w", err)
	}
	if m := versionLine.FindSubmatch(out); m != nil {
		if major, _ := strconv.Atoi(string(m[1])); major < minFFmpeg {
			return fmt.Errorf("perlu FFmpeg %d atau lebih baru, terpasang %d", minFFmpeg, major)
		}
	}
	return nil
}
