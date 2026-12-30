package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

const (
	previewMaxConcurrent = 3
	previewTimeout       = 16 * time.Second
	previewPerTryTimeout = 8 * time.Second
	previewMaxBytes      = 2 << 20 // 2 MiB
)

func (s *Server) scanPreview(w http.ResponseWriter, r *http.Request) {
	ws, err := s.seenWorkspace(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !current(r).grants.Manage(ws.ID) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	var in struct {
		IP       string `json:"ip"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	addr, ok := parsePrivateIP(in.IP)
	if !ok {
		fail(w, http.StatusBadRequest, "invalid_host")
		return
	}
	user := strings.TrimSpace(in.User)
	if user == "" {
		user = "admin"
	}
	pass := strings.TrimSpace(in.Password)
	if pass == "" || hasCtrl(user) || hasCtrl(pass) {
		fail(w, http.StatusBadRequest, "invalid_credentials")
		return
	}

	slots := s.previewSlot()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-r.Context().Done():
		return
	default:
		fail(w, http.StatusTooManyRequests, "preview_busy")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), previewTimeout)
	defer cancel()

	fn := s.PreviewFrame
	if fn == nil {
		fn = grabRTSPSnapshot
	}
	jpeg, err := fn(ctx, addr.String(), user, pass)
	if err != nil || len(jpeg) == 0 {
		fail(w, http.StatusBadGateway, "preview_failed")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(jpeg)
}

func (s *Server) previewSlot() chan struct{} {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.previewSlots == nil {
		s.previewSlots = make(chan struct{}, previewMaxConcurrent)
	}
	return s.previewSlots
}

func hasCtrl(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

func grabRTSPSnapshot(ctx context.Context, ip, user, pass string) ([]byte, error) {
	paths := []string{"/h264/ch1/sub/av_stream", "/ch1/sub"}
	var lastErr error
	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		tryCtx, cancel := context.WithTimeout(ctx, previewPerTryTimeout)
		url := "rtsp://" + user + ":" + pass + "@" + ip + ":554" + p
		jpeg, err := ffmpegFrame(tryCtx, url)
		cancel()
		if err == nil && len(jpeg) > 0 {
			return jpeg, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("empty_frame")
	}
	return nil, lastErr
}

func ffmpegFrame(ctx context.Context, rtspURL string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-allowed_media_types", "video",
		"-rtsp_transport", "tcp",
		"-timeout", "6000000",
		"-analyzeduration", "4000000",
		"-probesize", "1500000",
		"-i", rtspURL,
		"-frames:v", "1",
		"-vf", "scale=640:-2",
		"-q:v", "5",
		"-f", "image2",
		"pipe:1",
	)
	var out limitedBuffer
	out.limit = previewMaxBytes
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	if len(out.buf.Bytes()) == 0 {
		return nil, errors.New("empty_frame")
	}
	return out.buf.Bytes(), nil
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.limit {
		return 0, errors.New("frame_too_large")
	}
	return l.buf.Write(p)
}
