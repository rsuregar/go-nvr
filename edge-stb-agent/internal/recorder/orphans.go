package recorder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// KillOrphans mematikan FFmpeg yang masih menulis ke recDir, atau yang baris perintahnya memuat
// salah satu tanda (FFmpeg siaran). Dipanggil saat agen mulai, setelah folder data dikunci: FFmpeg
// seperti itu pasti ditinggal agen yang mati mendadak, dan bila dibiarkan akan merekam rekaman yang
// sama dua kali atau terus memakai jatah koneksi kamera.
func KillOrphans(ctx context.Context, ffmpeg, recDir string, tags ...string) (int, error) {
	out, err := exec.CommandContext(ctx, "ps", "-A", "-ww", "-o", "pid=,args=").Output()
	if err != nil {
		return 0, fmt.Errorf("daftar proses: %w", err)
	}
	marks := append([]string{filepath.Clean(recDir) + string(os.PathSeparator)}, tags...)
	name := filepath.Base(ffmpeg)
	killed := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		ours := func(mark string) bool { return strings.Contains(line, mark) }
		if len(fields) < 2 || filepath.Base(fields[1]) != name || !slices.ContainsFunc(marks, ours) {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid == os.Getpid() {
			continue
		}
		p, err := os.FindProcess(pid)
		if err != nil || p.Kill() != nil {
			continue // sudah mati lebih dulu
		}
		killed++
	}
	return killed, nil
}
