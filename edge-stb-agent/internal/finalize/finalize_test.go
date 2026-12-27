package finalize

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var ctx = context.Background()

const runName = "00112233445566ff"

type env struct {
	*Finalizer
	t      *testing.T
	run    string
	active bool
}

func newEnv(t *testing.T) *env {
	t.Parallel()
	d := t.TempDir()
	e := &env{t: t, run: filepath.Join(d, "rec", "7", runName)}
	e.Finalizer = &Finalizer{FFmpeg: "ffmpeg", FFprobe: "ffprobe", RecDir: filepath.Join(d, "rec"),
		OutboxDir: filepath.Join(d, "outbox"), BadDir: filepath.Join(d, "rusak"), Grace: time.Nanosecond,
		IsActive: func(dir string) bool { return e.active && dir == e.run }}
	if err := os.MkdirAll(e.run, 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

func ffmpegArgs(codec, out string, extra ...string) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	args = append(args, extra...)
	args = append(args, "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=15", "-f", "lavfi", "-i", "sine=sample_rate=16000",
		"-c:v", codec, "-preset", "ultrafast", "-g", "15", "-pix_fmt", "yuv420p", "-c:a", "aac")
	if codec == "libx265" {
		args = append(args, "-x265-params", "log-level=none")
	}
	return append(args, "-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-flush_packets", "1", "-f", "mp4", out)
}

// segment membuat rekaman dua detik seperti keluaran perekam.
func (e *env) segment(name, codec string, age time.Duration) string {
	e.t.Helper()
	p := filepath.Join(e.run, name)
	args := ffmpegArgs(codec, p)
	args = slices.Insert(args, len(args)-5, "-t", "2")
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		e.t.Fatal(err, string(out))
	}
	at := time.Now().Add(-age)
	os.Chtimes(p, at, at)
	return p
}

func (e *env) scan(done, bad int) {
	e.t.Helper()
	d, b, err := e.ScanOnce(ctx)
	if err != nil || d != done || b != bad {
		e.t.Fatalf("ScanOnce = %d, %d, %v; mau %d, %d", d, b, err, done, bad)
	}
}

func (e *env) outbox() (metas []Meta) {
	e.t.Helper()
	files, _ := filepath.Glob(filepath.Join(e.OutboxDir, "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			e.t.Fatal(err)
		}
		var m Meta
		if err := json.Unmarshal(b, &m); err != nil {
			e.t.Fatal(err)
		}
		metas = append(metas, m)
	}
	return metas
}

func present(p string) bool { _, err := os.Stat(p); return err == nil }

func probe(t *testing.T, file, entries string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", entries, "-of", "csv=p=0", file).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v %s", err, out)
	}
	return strings.Join(strings.Fields(string(out)), ",")
}

func atoms(t *testing.T, file string) (names []string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		names = append(names, string(b[4:8]))
		if n < 8 || n > len(b) {
			break
		}
		b = b[n:]
	}
	return names
}

func TestSegmentUID(t *testing.T) {
	a := SegmentUID(runName, "20261227T030405Z.mp4")
	if len(a) != 32 || a != SegmentUID(runName, "20261227T030405Z.mp4") || a == SegmentUID("lain", "20261227T030405Z.mp4") {
		t.Fatal(a)
	}
}

func TestFinalizedFile(t *testing.T) {
	for codec, tag := range map[string]string{"libx264": "h264,avc1", "libx265": "hevc,hvc1"} {
		t.Run(codec, func(t *testing.T) {
			e := newEnv(t)
			src := e.segment("20261227T030405Z.mp4", codec, time.Minute)
			e.scan(1, 0)
			m := e.outbox()
			if len(m) != 1 {
				t.Fatalf("%+v", m)
			}
			file := filepath.Join(e.OutboxDir, m[0].SegmentUID+".mp4")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			sum := md5.Sum(data)
			if m[0].SegmentUID != SegmentUID(runName, "20261227T030405Z.mp4") || m[0].CameraID != 7 ||
				!m[0].StartedAt.Equal(time.Date(2026, 12, 27, 3, 4, 5, 0, time.UTC)) ||
				m[0].Size != int64(len(data)) || m[0].MD5 != hex.EncodeToString(sum[:]) ||
				m[0].DurationMS < 1800 || m[0].DurationMS > 2500 {
				t.Errorf("%+v", m[0])
			}
			if got := probe(t, file, "stream=codec_name,codec_tag_string"); !strings.HasPrefix(got, tag) {
				t.Errorf("tag %s, mau %s", got, tag)
			}
			a := atoms(t, file)
			if moov, mdat := slices.Index(a, "moov"), slices.Index(a, "mdat"); moov < 0 || mdat < moov || slices.Contains(a, "moof") {
				t.Errorf("atom %v", a)
			}
			if present(src) {
				t.Error("sumber belum dihapus")
			}
		})
	}
}

func TestSkipsFileBeingWritten(t *testing.T) {
	e := newEnv(t)
	e.active = true
	old := e.segment("20261227T030000Z.mp4", "libx264", time.Minute)
	current := e.segment("20261227T030500Z.mp4", "libx264", 0)
	e.scan(0, 0) // belum tahu apakah masih ditulis
	e.scan(1, 0)
	if present(old) || !present(current) {
		t.Fatal("yang diproses harus hanya yang lama")
	}
}

// Jam STB mundur: file lama tampak "terbaru", padahal yang sedang ditulis file lain.
func TestClockStepBackKeepsLiveFile(t *testing.T) {
	e := newEnv(t)
	e.active = true
	e.segment("20261227T030000Z.mp4", "libx264", -time.Hour)
	live := e.segment("20261227T030500Z.mp4", "libx264", time.Minute)
	e.scan(0, 0)
	f, err := os.OpenFile(live, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("masih ditulis"))
	f.Close()
	at := time.Now().Add(-time.Minute)
	os.Chtimes(live, at, at)
	e.scan(0, 0)
	if !present(live) {
		t.Fatal("rekaman yang sedang ditulis hilang")
	}
}

func TestOldRunWaitsForGrace(t *testing.T) {
	e := newEnv(t)
	e.Grace = time.Hour
	fresh := e.segment("20261227T030000Z.mp4", "libx264", time.Minute)
	e.scan(0, 0)
	if !present(fresh) {
		t.Fatal("belum boleh disentuh")
	}
}

func TestCrashRecovery(t *testing.T) {
	e := newEnv(t)
	src := filepath.Join(e.run, "20261227T030405Z.mp4")
	cmd := exec.Command("ffmpeg", ffmpegArgs("libx264", src, "-re")...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * time.Second)
	cmd.Process.Kill()
	cmd.Wait()
	copyOfSrc, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	e.scan(1, 0)
	m := e.outbox()
	if len(m) != 1 || m[0].DurationMS <= 0 {
		t.Fatalf("%+v", m)
	}
	file := filepath.Join(e.OutboxDir, m[0].SegmentUID+".mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-f", "null", "-").CombinedOutput(); err != nil {
		t.Fatalf("tidak bisa diputar: %v %s", err, out)
	}

	// seolah mati tepat sebelum sumber dihapus
	os.WriteFile(src, copyOfSrc, 0o600)
	e.scan(1, 0)
	again := e.outbox()
	all, _ := filepath.Glob(filepath.Join(e.OutboxDir, "*"))
	if len(again) != 1 || again[0] != m[0] || len(all) != 2 || present(src) {
		t.Fatalf("%+v %v", again, all)
	}
}

func TestBadFile(t *testing.T) {
	e := newEnv(t)
	os.WriteFile(filepath.Join(e.run, "20261227T030000Z.mp4"), nil, 0o600)
	os.WriteFile(filepath.Join(e.run, "20261227T030100Z.mp4"), []byte("bukan video sama sekali"), 0o600)
	e.segment("20261227T030200Z.mp4", "libx264", time.Minute)
	e.scan(1, 2)
	moved, _ := filepath.Glob(filepath.Join(e.BadDir, "7_"+runName+"_*.mp4"))
	if len(moved) != 2 || len(e.outbox()) != 1 {
		t.Fatal(moved)
	}
}

func TestCanceledIsNotBad(t *testing.T) {
	e := newEnv(t)
	src := e.segment("20261227T030000Z.mp4", "libx264", time.Minute)
	slow := filepath.Join(t.TempDir(), "ffmpeg")
	os.WriteFile(slow, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755)
	e.FFmpeg = slow
	c, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, bad, err := e.ScanOnce(c)
	if !errors.Is(err, context.DeadlineExceeded) || bad != 0 || !present(src) {
		t.Fatalf("%d %v", bad, err)
	}
}

func TestBrokenToolIsNotBadFile(t *testing.T) {
	e := newEnv(t)
	src := e.segment("20261227T030000Z.mp4", "libx264", time.Minute)
	full := filepath.Join(t.TempDir(), "ffmpeg")
	os.WriteFile(full, []byte("#!/bin/sh\necho 'av_interleaved_write_frame(): No space left on device' >&2\nexit 1\n"), 0o755)
	for _, tool := range []string{full, "/tidak/ada/ffmpeg"} {
		e.FFmpeg = tool
		_, bad, err := e.ScanOnce(ctx)
		if err == nil || bad != 0 || !present(src) {
			t.Fatalf("%s: %d %v", tool, bad, err)
		}
	}
}

func TestEmptyOldRunRemoved(t *testing.T) {
	e := newEnv(t)
	e.active = true
	e.scan(0, 0)
	if !present(e.run) {
		t.Fatal("folder run aktif dihapus")
	}
	e.active = false
	e.scan(0, 0)
	if present(e.run) {
		t.Fatal("folder run kosong tertinggal")
	}
}
