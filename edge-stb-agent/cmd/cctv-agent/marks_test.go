package main

import (
	"slices"
	"sync/atomic"
	"testing"
)

func TestMarkRuns(t *testing.T) {
	var unsynced atomic.Bool
	var marked, seen []string
	hook := markRuns(&unsynced, func(dir string) error { marked = append(marked, dir); return nil },
		func(dir string, active bool) { seen = append(seen, dir) })
	hook("a", true)
	unsynced.Store(true)
	hook("b", true)
	hook("b", false)
	if !slices.Equal(marked, []string{"b"}) || !slices.Equal(seen, []string{"a", "b", "b"}) {
		t.Fatalf("ditandai %v, diteruskan %v", marked, seen)
	}
}
