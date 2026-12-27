package recorder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// KillOrphans mematikan FFmpeg yang masih menulis ke recDir. Dipanggil saat agen mulai, setelah
// folder data dikunci: FFmpeg seperti itu pasti ditinggal agen yang mati mendadak, dan bila
// dibiarkan akan merekam dan mengunggah rekaman yang sama dua kali.
func KillOrphans(ctx context.Context, ffmpeg, recDir string) (int, error) {
	out, err := exec.CommandContext(ctx, "ps", "-A", "-ww", "-o", "pid=,args=").Output()
	if err != nil {
		return 0, fmt.Errorf("daftar proses: %w", err)
	}
	inside := filepath.Clean(recDir) + string(os.PathSeparator)
	name := filepath.Base(ffmpeg)
	killed := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || filepath.Base(fields[1]) != name || !strings.Contains(line, inside) {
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
