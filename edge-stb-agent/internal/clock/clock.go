// Package clock mengurus jam STB yang belum tersinkron NTP saat mulai merekam.
package clock

import (
	"context"
	"time"
)

// Perbedaan sekecil ini dianggap bukan lompatan.
const small = 10 * time.Second

// Jump menggambarkan koreksi jam. Waktu di [NewFrom, NewTo] sudah memakai jam yang benar.
type Jump struct {
	Step           time.Duration
	NewFrom, NewTo time.Time
}

// Watcher mengukur lompatan jam dengan membandingkannya dengan jam monoton.
type Watcher struct {
	Synced func() bool
	Wall   func() time.Time
	Mono   func() time.Duration

	started, done bool
	wall0         time.Time
	mono0, oldAt  time.Duration
}

// Check mengembalikan true satu kali, saat pertama terlihat tersinkron.
func (w *Watcher) Check() (Jump, bool) {
	if w.done {
		return Jump{}, false
	}
	wall, mono := w.Wall().Round(0), w.Mono()
	if !w.started {
		w.started, w.wall0, w.mono0, w.oldAt = true, wall, mono, mono
	}
	step := wall.Sub(w.wall0) - (mono - w.mono0)
	if step.Abs() < small {
		step = 0
		w.oldAt = mono // jam masih jam lama
	}
	if !w.Synced() {
		return Jump{}, false
	}
	w.done = true
	return Jump{Step: step, NewFrom: wall.Add(-(mono - w.oldAt) - time.Second), NewTo: wall.Add(time.Second)}, true
}

// New membuat Watcher yang memakai jam sistem.
func New() *Watcher {
	start := time.Now()
	return &Watcher{Synced: Synced, Wall: time.Now, Mono: func() time.Duration { return time.Since(start) }}
}

// Wait menunggu sampai tersinkron, paling lama max.
func Wait(ctx context.Context, synced func() bool, max, every time.Duration) bool {
	limit := time.After(max)
	for !synced() {
		select {
		case <-ctx.Done():
			return false
		case <-limit:
			return false
		case <-time.After(every):
		}
	}
	return true
}
