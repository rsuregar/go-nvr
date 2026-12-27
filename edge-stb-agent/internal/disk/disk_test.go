package disk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

type env struct {
	*Trimmer
	t    *testing.T
	need int // berapa potongan lagi sampai disk cukup lega
}

func newEnv(t *testing.T) *env {
	d := t.TempDir()
	e := &env{t: t}
	e.Trimmer = &Trimmer{Outbox: filepath.Join(d, "outbox"), Bad: filepath.Join(d, "rusak"),
		CountFile: filepath.Join(d, "dibuang"), Low: func() (bool, error) { return e.need > 0, nil }}
	os.MkdirAll(e.Outbox, 0o700)
	os.MkdirAll(e.Bad, 0o700)
	return e
}

func (e *env) segment(uid string, minute int) []string {
	base := filepath.Join(e.Outbox, uid)
	b, _ := json.Marshal(map[string]any{"started_at": time.Date(2026, 12, 27, 3, minute, 0, 0, time.UTC)})
	os.WriteFile(base+".mp4", []byte("v"), 0o600)
	os.WriteFile(base+".json", b, 0o600)
	os.WriteFile(base+".session", []byte("{}"), 0o600)
	return []string{base + ".mp4", base + ".json", base + ".session"}
}

func (e *env) run(want int) {
	e.t.Helper()
	// Tiap pemeriksaan sesudah satu buangan mengurangi kebutuhan satu.
	low := e.Low
	e.Low = func() (bool, error) {
		ok, err := low()
		e.need--
		return ok, err
	}
	n, err := e.Run()
	e.Low = low
	if err != nil || n != want {
		e.t.Fatalf("Run = %d, %v; mau %d", n, err, want)
	}
}

func left(t *testing.T, dir string) (names []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range entries {
		names = append(names, strings.TrimSuffix(v.Name(), filepath.Ext(v.Name())))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func TestTrimOldestUntilEnough(t *testing.T) {
	e := newEnv(t)
	e.segment("c", 2)
	e.segment("a", 9) // nama kecil, tetapi paling baru
	e.segment("b", 0)
	e.need = 2
	e.run(2)
	if got := left(t, e.Outbox); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("tersisa %v", got)
	}
}

func TestTrimBadFilesFirst(t *testing.T) {
	e := newEnv(t)
	e.segment("a", 0)
	os.WriteFile(filepath.Join(e.Bad, "7_x_y.mp4"), []byte("v"), 0o600)
	e.need = 1
	e.run(1)
	if len(left(t, e.Bad)) != 0 || len(left(t, e.Outbox)) != 1 {
		t.Fatal("file rusak harus dibuang lebih dulu")
	}
}

func TestTrimNothingLeft(t *testing.T) {
	e := newEnv(t)
	e.need = 100
	e.run(0)
}

func TestTrimNotLow(t *testing.T) {
	e := newEnv(t)
	e.segment("a", 0)
	e.run(0)
}

// Pemeriksaan jalan tiap 5 detik: antrean yang panjang tidak boleh dibaca bila disk masih lega.
func TestTrimFineDiskDoesNotReadOutbox(t *testing.T) {
	e := newEnv(t)
	// Membaca FIFO menggantung sampai ada penulis.
	if err := syscall.Mkfifo(filepath.Join(e.Outbox, "a.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.Run()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("antrean dibaca padahal disk lega")
	}
}

func TestDroppedCountSurvives(t *testing.T) {
	e := newEnv(t)
	e.segment("a", 0)
	e.segment("b", 1)
	e.need = 1
	e.run(1)
	e.need = 1
	e.run(1)
	if got := Dropped(e.CountFile); got != 2 {
		t.Fatalf("hitungan %d", got)
	}
}

func TestUsageAndLow(t *testing.T) {
	free, total, err := Usage(t.TempDir())
	if err != nil || total == 0 || free > total {
		t.Fatalf("%d %d %v", free, total, err)
	}
	if low, err := Low(t.TempDir(), 0)(); low || err != nil {
		t.Errorf("batas 0%% tidak pernah kurang: %v %v", low, err)
	}
	if low, err := Low(t.TempDir(), 101)(); !low || err != nil {
		t.Errorf("batas 101%% selalu kurang: %v %v", low, err)
	}
}
