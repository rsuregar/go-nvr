package recorder

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLiveArgs(t *testing.T) {
	want := strings.Fields(`-nostdin -hide_banner -loglevel error -rtsp_transport tcp -timeout 10000000 -i rtsp://x/sub
		-map 0:v:0 -map 0:a:0? -c:v copy -c:a libopus -ar 48000 -b:a 32k
		-metadata comment=tanda -f rtsp -rtsp_transport tcp -timeout 10000000 rtsp://vps:8554/g/k`)
	if got := LiveArgs("rtsp://x/sub", "rtsp://vps:8554/g/k", "tanda"); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func published(url string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-rtsp_transport", "tcp",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", url).Output()
	return strings.Join(strings.Fields(string(out)), ",")
}

func live(t *testing.T, cam Camera, o Options) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunLive(ctx, cam, o)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("siaran tidak berhenti")
		}
	})
}

// Sumber live adalah sub-stream; video disalin apa adanya dan audio menjadi Opus.
func TestRunLive(t *testing.T) {
	for _, v := range []struct{ video, audio, want string }{
		{"h264", "aac", "h264,opus"}, {"h265", "g711", "hevc,opus"}, {"h264", "none", "h264"},
	} {
		t.Run(v.video+"_"+v.audio, func(t *testing.T) {
			t.Parallel()
			sub, _ := fakeCamera(t, v.video, v.audio, freePort(t))
			vps := freePort(t)
			dst := fmt.Sprintf("rtsp://127.0.0.1:%d/gedung-1/gerbang", vps)
			// Tujuan belum menyala: siaran harus mencoba lagi sendiri.
			o := options(t)
			live(t, Camera{ID: 7, Code: "gerbang", RTSPURL: "rtsp://127.0.0.1:1/tidak-ada", RTSPSubURL: sub, LiveURL: dst}, o)
			time.Sleep(time.Second)
			fakeCamera(t, "h264", "aac", vps) // MediaMTX-nya menerima siaran ke path apa pun
			waitFor(t, 30*time.Second, "siaran "+v.want, func() bool { return published(dst) == v.want })
		})
	}
}

// Kamera tanpa sub-stream disiarkan dari stream utama.
func TestRunLiveWithoutSub(t *testing.T) {
	t.Parallel()
	main, _ := fakeCamera(t, "h264", "aac", freePort(t))
	vps := freePort(t)
	fakeCamera(t, "h264", "aac", vps)
	dst := fmt.Sprintf("rtsp://127.0.0.1:%d/gedung-1/gerbang", vps)
	live(t, Camera{ID: 7, Code: "gerbang", RTSPURL: main, LiveURL: dst}, options(t))
	waitFor(t, 30*time.Second, "siaran", func() bool { return published(dst) == "h264,opus" })
}
