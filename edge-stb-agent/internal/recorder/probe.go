package recorder

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const probeTimeout = 10 * time.Second

// Candidates adalah alamat yang layak dicoba untuk kamera EZVIZ, dimulai dari yang dikonfigurasi.
// url.Parse tidak dipakai karena kode kamera boleh berisi '@' dan '/'.
func Candidates(rawURL string, sub bool) []string {
	out := []string{rawURL}
	scheme := strings.Index(rawURL, "://")
	if scheme < 0 {
		return out
	}
	host := max(scheme+3, strings.LastIndex(rawURL, "@")+1)
	base := rawURL
	if i := strings.Index(rawURL[host:], "/"); i >= 0 {
		base = rawURL[:host+i]
	}
	stream := "main"
	if sub {
		stream = "sub"
	}
	for _, path := range []string{"/ch1/" + stream, "/h264/ch1/" + stream + "/av_stream"} {
		if !slices.Contains(out, base+path) {
			out = append(out, base+path)
		}
	}
	return out
}

// Probe membaca codec video stream pertama.
func Probe(ctx context.Context, ffprobe, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-rtsp_transport", "tcp", "-timeout", "10000000",
		"-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0", url)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("periksa kamera: %w", ctx.Err())
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > maxLine {
			msg = msg[len(msg)-maxLine:]
		}
		return "", fmt.Errorf("periksa kamera: %w: %s", err, Redact(msg))
	}
	codec, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if codec = strings.Trim(codec, ", \r"); codec == "" {
		return "", errors.New("periksa kamera: tidak ada video")
	}
	return codec, nil
}

// hopeless berarti alamat lain di kamera yang sama tidak akan membantu. Kode yang salah
// juga tidak boleh dicoba berulang, karena kamera bisa mengunci akun.
func hopeless(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	msg := err.Error()
	for _, s := range []string{"401", "Unauthorized", "Connection refused", "No route to host", "timed out"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// Resolve mencari alamat pertama yang menghasilkan video.
func Resolve(ctx context.Context, ffprobe, rawURL string, sub bool) (url, codec string, err error) {
	var first error
	for _, c := range Candidates(rawURL, sub) {
		codec, err := Probe(ctx, ffprobe, c)
		if err == nil {
			return c, codec, nil
		}
		if first == nil {
			first = err
		}
		if hopeless(err) {
			break
		}
	}
	return "", "", first
}
