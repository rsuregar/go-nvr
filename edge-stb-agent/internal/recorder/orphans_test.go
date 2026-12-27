package recorder

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// writer menjalankan FFmpeg yang menulis ke dir, seperti perekam yang ditinggal mati agennya.
func writer(t *testing.T, dir string) (exited chan struct{}) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "x.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-loglevel", "error", "-re", "-f", "lavfi", "-i", "testsrc2=size=64x64:rate=5",
		"-movflags", "+frag_keyframe+empty_moov", "-f", "mp4", out)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited = make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-exited })
	waitFor(t, 10*time.Second, "ffmpeg tidak menulis", func() bool { _, err := os.Stat(out); return err == nil })
	return exited
}

func TestKillOrphans(t *testing.T) {
	d := t.TempDir()
	rec := filepath.Join(d, "rec")
	orphan := writer(t, filepath.Join(rec, "7", "aaaa"))
	other := writer(t, filepath.Join(d, "rec-lain", "7", "bbbb"))

	n, err := KillOrphans(context.Background(), "ffmpeg", rec)
	if err != nil || n != 1 {
		t.Fatalf("KillOrphans = %d, %v; mau 1", n, err)
	}
	select {
	case <-orphan:
	case <-time.After(5 * time.Second):
		t.Fatal("FFmpeg yatim masih hidup")
	}
	select {
	case <-other:
		t.Fatal("FFmpeg milik orang lain ikut mati")
	case <-time.After(300 * time.Millisecond):
	}
}
