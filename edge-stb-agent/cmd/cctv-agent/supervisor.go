package main

import (
	"context"
	"sync"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

type runFunc func(ctx context.Context, cam recorder.Camera, onRun func(runDir string, active bool))

type worker struct {
	cam    recorder.Camera
	cancel context.CancelFunc
	done   chan struct{}
}

// supervisor menjaga satu perekam per kamera sesuai config server.
type supervisor struct {
	run     runFunc
	workers map[int64]worker // hanya dipakai goroutine config

	mu     sync.Mutex
	active map[string]bool
}

func newSupervisor(run runFunc) *supervisor {
	return &supervisor{run: run, workers: map[int64]worker{}, active: map[string]bool{}}
}

func (s *supervisor) apply(ctx context.Context, cams []recorder.Camera) {
	want := map[int64]recorder.Camera{}
	for _, c := range cams {
		want[c.ID] = c
	}
	for id, w := range s.workers {
		if want[id] != w.cam {
			s.halt(id)
		}
	}
	for id, cam := range want {
		if _, ok := s.workers[id]; ok {
			continue
		}
		c, cancel := context.WithCancel(ctx)
		w := worker{cam: cam, cancel: cancel, done: make(chan struct{})}
		s.workers[id] = w
		go func() {
			defer close(w.done)
			s.run(c, cam, s.onRun)
		}()
	}
}

func (s *supervisor) halt(id int64) {
	w := s.workers[id]
	w.cancel()
	<-w.done
	delete(s.workers, id)
}

func (s *supervisor) stop() {
	for id := range s.workers {
		s.halt(id)
	}
}

func (s *supervisor) onRun(dir string, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if active {
		s.active[dir] = true
	} else {
		delete(s.active, dir)
	}
}

func (s *supervisor) isActive(dir string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[dir]
}
