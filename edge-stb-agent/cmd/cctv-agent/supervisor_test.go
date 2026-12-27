package main

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

func TestSupervisor(t *testing.T) {
	var mu sync.Mutex
	var events []string
	log := func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, fmt.Sprintf(format, a...))
	}
	started := make(chan struct{}, 10)
	s := newSupervisor(func(ctx context.Context, cam recorder.Camera, onRun func(string, bool)) {
		log("mulai %s %s", cam.Code, cam.RTSPURL)
		onRun("dir-"+cam.Code, true)
		started <- struct{}{}
		<-ctx.Done()
		onRun("dir-"+cam.Code, false)
		log("henti %s %s", cam.Code, cam.RTSPURL)
	})
	wait := func() {
		t.Helper()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("perekam tidak dimulai")
		}
	}
	take := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := events
		events = nil
		return out
	}
	ctx := t.Context()
	a := recorder.Camera{ID: 1, Code: "a", RTSPURL: "u1"}
	b := recorder.Camera{ID: 2, Code: "b", RTSPURL: "u1"}

	s.apply(ctx, []recorder.Camera{a, b})
	wait()
	wait()
	take()
	if !s.isActive("dir-a") || !s.isActive("dir-b") {
		t.Fatal("run aktif tidak tercatat")
	}
	s.apply(ctx, []recorder.Camera{a, b})
	if got := take(); len(got) != 0 {
		t.Fatalf("tanpa perubahan: %v", got)
	}
	a.RTSPURL = "u2"
	s.apply(ctx, []recorder.Camera{a})
	wait()
	got := take()
	slices.Sort(got)
	if want := []string{"henti a u1", "henti b u1", "mulai a u2"}; !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	if s.isActive("dir-b") {
		t.Fatal("run b masih aktif")
	}
	s.stop()
	if got := take(); !slices.Equal(got, []string{"henti a u2"}) || s.isActive("dir-a") {
		t.Fatalf("%v", got)
	}
}
