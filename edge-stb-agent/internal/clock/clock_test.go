package clock

import (
	"context"
	"testing"
	"time"
)

type fake struct {
	synced bool
	wall   time.Time
	mono   time.Duration
}

func (f *fake) watcher() *Watcher {
	return &Watcher{Synced: func() bool { return f.synced }, Wall: func() time.Time { return f.wall },
		Mono: func() time.Duration { return f.mono }}
}

func (f *fake) pass(d time.Duration) { f.wall = f.wall.Add(d); f.mono += d }

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestWatcherReportsOneJump(t *testing.T) {
	f := &fake{wall: t0}
	w := f.watcher()
	w.Check()
	f.pass(time.Minute)
	if _, ok := w.Check(); ok {
		t.Fatal("belum tersinkron")
	}
	f.pass(5 * time.Second)
	f.wall = f.wall.Add(72 * time.Hour) // NTP melompatkan jam
	f.synced = true
	j, ok := w.Check()
	if !ok || j.Step != 72*time.Hour {
		t.Fatalf("%+v %v", j, ok)
	}
	// Jendela nama jam baru: sejak pemeriksaan terakhir yang masih jam lama.
	if want := f.wall.Add(-6 * time.Second); !j.NewFrom.Equal(want) || !j.NewTo.Equal(f.wall.Add(time.Second)) {
		t.Errorf("jendela %v..%v", j.NewFrom, j.NewTo)
	}
	if _, ok := w.Check(); ok {
		t.Fatal("hanya sekali")
	}
}

// Status "tersinkron" bisa menyusul belakangan, sesudah jam sudah melompat.
func TestWatcherJumpBeforeSyncFlag(t *testing.T) {
	f := &fake{wall: t0}
	w := f.watcher()
	w.Check()
	f.pass(5 * time.Second)
	jumpedAfter := f.wall
	f.wall = f.wall.Add(time.Hour)
	f.pass(5 * time.Second)
	w.Check()
	f.pass(5 * time.Second)
	f.synced = true
	j, ok := w.Check()
	if !ok || j.Step != time.Hour || j.NewFrom.After(jumpedAfter.Add(time.Hour)) {
		t.Fatalf("%+v %v: jendela harus mencakup saat jam melompat", j, ok)
	}
}

func TestWatcherSyncedFromStartReportsZeroStep(t *testing.T) {
	f := &fake{wall: t0, synced: true}
	w := f.watcher()
	if j, ok := w.Check(); !ok || j.Step != 0 {
		t.Fatalf("%+v %v", j, ok)
	}
}

func TestWaitGivesUp(t *testing.T) {
	calls := 0
	start := time.Now()
	ok := Wait(context.Background(), func() bool { calls++; return false }, 50*time.Millisecond, 10*time.Millisecond)
	if ok || calls < 2 || time.Since(start) > time.Second {
		t.Fatalf("%v %d", ok, calls)
	}
	if !Wait(context.Background(), func() bool { return true }, time.Hour, time.Hour) {
		t.Fatal("sudah tersinkron harus langsung kembali")
	}
}
