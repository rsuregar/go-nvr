package recorder

import (
	"context"
	"os/exec"
	"time"
)

// LiveArgs menyiarkan satu kamera ke VPS: video disalin, audio menjadi Opus (diterima WebRTC dan HLS).
// tag menandai proses ini agar bisa dikenali bila agen mati mendadak.
func LiveArgs(src, dst, tag string) []string {
	return []string{
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-rtsp_transport", "tcp", "-timeout", "10000000", "-i", src,
		"-map", "0:v:0", "-map", "0:a:0?", "-c:v", "copy", "-c:a", "libopus", "-ar", "48000", "-b:a", "32k",
		"-metadata", "comment=" + tag,
		"-f", "rtsp", "-rtsp_transport", "tcp", "-timeout", "10000000", dst,
	}
}

// Siaran yang bertahan selama ini dianggap alamatnya benar, jadi tidak diperiksa ulang.
const liveHealthy = 30 * time.Second

// RunLive menyiarkan cam ke cam.LiveURL sampai ctx dibatalkan, dan mengulang bila putus.
// Sumbernya sub-stream; kamera tanpa sub-stream memakai stream utama.
func RunLive(ctx context.Context, cam Camera, o Options) {
	if o.RestartDelay == 0 {
		o.RestartDelay = 5 * time.Second
	}
	log := o.Log.With("camera", cam.Code, "siaran", true)
	configured, sub := cam.RTSPSubURL, true
	if configured == "" {
		configured, sub = cam.RTSPURL, false
	}
	source, check, last := configured, o.FFprobe != "", ""
	for ctx.Err() == nil {
		if check {
			source = configured
			if found, _, err := Resolve(ctx, o.FFprobe, configured, sub); err == nil {
				source = found
			}
		}
		started := time.Now()
		out := &lineLogger{log: log}
		cmd := exec.CommandContext(ctx, o.FFmpeg, LiveArgs(source, cam.LiveURL, o.LiveTag)...)
		cmd.Stderr = out
		cmd.WaitDelay = stopGrace
		err := cmd.Run()
		out.flush()
		check = o.FFprobe != "" && time.Since(started) < liveHealthy
		// Kamera mati menghasilkan galat yang sama terus; cukup dicatat sekali.
		if message := out.last; ctx.Err() == nil && message != last {
			log.Warn("siaran berhenti, diulang", "err", err, "msg", message)
			last = message
		}
		select {
		case <-ctx.Done():
		case <-time.After(o.RestartDelay):
		}
	}
}
