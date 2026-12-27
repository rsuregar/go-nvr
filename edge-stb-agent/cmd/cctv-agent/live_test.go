package main

import (
	"slices"
	"testing"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

func TestWatched(t *testing.T) {
	cams := []recorder.Camera{{ID: 1, LiveURL: "rtsp://vps/g/a"}, {ID: 2, LiveURL: "rtsp://vps/g/b"}, {ID: 3}}
	ids := func(list []recorder.Camera) (out []int64) {
		for _, c := range list {
			out = append(out, c.ID)
		}
		return out
	}
	if got := ids(watched(cams, []int64{2, 3, 9})); !slices.Equal(got, []int64{2}) {
		t.Errorf("%v", got) // 3 tidak punya tujuan siaran, 9 bukan kamera gedung ini
	}
	if got := watched(cams, nil); len(got) != 0 {
		t.Errorf("tanpa penonton: %v", got)
	}
}
