package main

import (
	"slices"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

// watched memilih kamera yang perlu disiarkan sekarang: punya tujuan dan sedang ditonton.
func watched(cams []recorder.Camera, ids []int64) []recorder.Camera {
	var out []recorder.Camera
	for _, c := range cams {
		if c.LiveURL != "" && slices.Contains(ids, c.ID) {
			out = append(out, c)
		}
	}
	return out
}
