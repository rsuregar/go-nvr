package api

import (
	"bytes"
	"context"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	directLiveInterval     = 2 * time.Second
	directLiveBackoff      = 2 * time.Second
	directLiveMax          = 48
	directLiveTranscodeMax = 16
	directLiveCodecTTL     = 30 * time.Minute
	directLiveProbeTimeout = 6 * time.Second
)

type directLiveCodecEntry struct {
	src     string
	codec   string
	expires time.Time
}

type directLiveProc struct {
	src     string
	mode    string // "probing", "copy", "transcode"
	lastErr string
	cancel  context.CancelFunc
	done    chan struct{}
	exited  bool
	retryAt time.Time
}

type directLiveManager struct {
	mu      sync.Mutex
	wakeCh  chan struct{}
	running map[int64]*directLiveProc
	codecs  map[int64]directLiveCodecEntry
}

func (m *directLiveManager) init() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wakeCh == nil {
		m.wakeCh = make(chan struct{}, 1)
	}
	if m.running == nil {
		m.running = map[int64]*directLiveProc{}
	}
	if m.codecs == nil {
		m.codecs = map[int64]directLiveCodecEntry{}
	}
}

func (m *directLiveManager) wake() {
	m.mu.Lock()
	ch := m.wakeCh
	m.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (m *directLiveManager) cachedCodec(id int64, src string, now time.Time) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.codecs[id]
	if !ok || e.src != src || !now.Before(e.expires) {
		return "", false
	}
	return e.codec, true
}

func (m *directLiveManager) saveCodec(id int64, src, codec string, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.codecs == nil {
		m.codecs = map[int64]directLiveCodecEntry{}
	}
	m.codecs[id] = directLiveCodecEntry{src: src, codec: codec, expires: now.Add(directLiveCodecTTL)}
}

func (m *directLiveManager) dropCodec(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.codecs, id)
}

func (m *directLiveManager) transcodeCount(excludeID int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, p := range m.running {
		if id != excludeID && !p.exited && p.mode == "transcode" {
			n++
		}
	}
	return n
}

func (m *directLiveManager) errorFor(id int64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.running[id]
	if !ok {
		return ""
	}
	return p.lastErr
}

type directLiveSummary struct {
	Enabled         bool
	MaxTotal        int
	MaxTranscode    int
	ActiveTotal     int
	ActiveCopy      int
	ActiveTranscode int
	ActiveProbing   int
	ActiveError     int
}

func (m *directLiveManager) summary(enabled bool) directLiveSummary {
	out := directLiveSummary{
		Enabled:      enabled,
		MaxTotal:     directLiveMax,
		MaxTranscode: directLiveTranscodeMax,
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.running {
		if p.lastErr != "" {
			out.ActiveError++
		}
		if p.exited {
			continue
		}
		out.ActiveTotal++
		switch p.mode {
		case "copy":
			out.ActiveCopy++
		case "transcode":
			out.ActiveTranscode++
		default:
			out.ActiveProbing++
		}
	}
	return out
}

// RunDirectLive menyalakan dan mematikan FFmpeg on-demand langsung dari VPS ke MediaMTX
// untuk kamera aktif pada gedung WireGuard yang tidak memiliki agen STB online.
// Stream H.264 diteruskan tanpa transcode (-c:v copy); HEVC ditranscode ringan ke H.264.
func (s *Server) RunDirectLive(ctx context.Context) {
	if !s.Cfg.DirectLive || s.Cfg.LivePublishURL == "" || s.Cfg.MediaMTXAPI == "" {
		return
	}
	s.directLive.init()
	defer s.stopAllDirectLive()
	slog.Info("direct live manager aktif", "max_total", directLiveMax, "max_transcode", directLiveTranscodeMax)

	tick := time.NewTicker(directLiveInterval)
	defer tick.Stop()
	for {
		s.reconcileDirectLive(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.directLive.wakeCh:
		case <-tick.C:
		}
	}
}

func (s *Server) stopAllDirectLive() {
	s.directLive.mu.Lock()
	procs := make([]*directLiveProc, 0, len(s.directLive.running))
	for id, p := range s.directLive.running {
		procs = append(procs, p)
		delete(s.directLive.running, id)
	}
	s.directLive.mu.Unlock()
	for _, p := range procs {
		p.cancel()
		<-p.done
	}
}

func (s *Server) reconcileDirectLive(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := s.Now()
	watching := map[string]bool{}
	sctx, scancel := context.WithTimeout(ctx, 2*time.Second)
	sessions, err := s.webrtcSessions(sctx)
	scancel()
	if err == nil {
		for _, v := range sessions {
			if v.State == "read" {
				watching[strings.TrimSuffix(v.Path, h264Suffix)] = true
			}
		}
	}

	workspaces, err := s.Store.Workspaces(ctx)
	if err != nil {
		return
	}

	type desiredCam struct {
		id   int64
		slug string
		code string
		src  string
		dst  string
	}
	desired := map[int64]desiredCam{}
	pubBase := strings.TrimRight(s.Cfg.LivePublishURL, "/")

	for _, ws := range workspaces {
		if ws.WireGuardIP == "" {
			continue
		}
		if n, err := s.Store.Node(ctx, ws.ID); err == nil && now.Sub(n.LastSeenAt) <= nodeOnline {
			continue // biar STB/agen gedung yang menangani live
		}
		cams, err := s.Store.CamerasByWorkspace(ctx, ws.ID)
		if err != nil {
			continue
		}
		tok := ""
		if s.Cfg.LiveSecret != "" {
			tok = s.publishToken(ws)
		}
		for _, c := range cams {
			if !c.IsActive {
				continue
			}
			path := ws.Slug + "/" + c.Code
			if !s.watched.fresh(c.ID, now) && !watching[path] {
				continue
			}
			src := c.RTSPSubURL
			if src == "" {
				src = c.RTSPURL
			}
			if src == "" {
				continue
			}
			dst := pubBase + "/" + path
			if tok != "" {
				if rest, ok := strings.CutPrefix(pubBase, "rtsp://"); ok {
					dst = "rtsp://netra:" + tok + "@" + rest + "/" + path
				}
			}
			desired[c.ID] = desiredCam{id: c.ID, slug: ws.Slug, code: c.Code, src: src, dst: dst}
		}
	}

	var toStop []*directLiveProc
	restarting := map[int64]bool{}
	s.directLive.mu.Lock()
	for id, p := range s.directLive.running {
		want, ok := desired[id]
		if !ok {
			toStop = append(toStop, p)
			delete(s.directLive.running, id)
		} else if p.src != want.src {
			toStop = append(toStop, p)
			delete(s.directLive.running, id)
			delete(s.directLive.codecs, id)
			restarting[id] = true
		} else if p.exited && !now.Before(p.retryAt) {
			delete(s.directLive.running, id)
		}
	}
	activeCount := len(s.directLive.running)
	var toStart []desiredCam
	for id, want := range desired {
		if _, exists := s.directLive.running[id]; exists || restarting[id] {
			continue
		}
		if activeCount >= directLiveMax {
			break
		}
		activeCount++
		toStart = append(toStart, want)
	}
	for _, want := range toStart {
		pctx, cancel := context.WithCancel(ctx)
		proc := &directLiveProc{src: want.src, mode: "probing", cancel: cancel, done: make(chan struct{})}
		s.directLive.running[want.id] = proc
		go func(cam desiredCam, p *directLiveProc, cctx context.Context) {
			defer close(p.done)
			started := s.Now()
			codec, ok := s.directLive.cachedCodec(cam.id, cam.src, started)
			if !ok {
				codec = probeVideoCodec(cctx, cam.src)
				if codec != "" {
					s.directLive.saveCodec(cam.id, cam.src, codec, s.Now())
				}
			}
			if cctx.Err() != nil {
				return
			}
			mode := "transcode"
			if codec == "h264" {
				mode = "copy"
			}
			if mode == "transcode" && s.directLive.transcodeCount(cam.id) >= directLiveTranscodeMax {
				slog.Warn("batas transcode HEVC tercapai", "workspace", cam.slug, "camera", cam.code, "max", directLiveTranscodeMax)
				s.directLive.mu.Lock()
				p.exited = true
				p.retryAt = s.Now().Add(5 * time.Second)
				s.directLive.mu.Unlock()
				return
			}
			s.directLive.mu.Lock()
			p.mode = mode
			p.lastErr = ""
			s.directLive.mu.Unlock()

			slog.Info("direct live mulai", "workspace", cam.slug, "camera", cam.code, "mode", mode, "codec", codec)
			err := runDirectLiveFFmpeg(cctx, cam.src, cam.dst, mode == "copy")
			backoff := directLiveBackoff
			lastErr := ""
			if cctx.Err() == nil && err != nil {
				lastErr = clip(err.Error(), 120)
				// Bila copy gagal cepat, hapus cache codec agar percobaan berikutnya mem-probe ulang.
				if mode == "copy" && s.Now().Sub(started) < 5*time.Second {
					s.directLive.dropCodec(cam.id)
				}
				// Error gagal cepat (mis. 404 Not Found / 401): jangan retry tiap 2 detik agar CPU hemat.
				if s.Now().Sub(started) < 4*time.Second {
					backoff = 15 * time.Second
				}
				slog.Warn("direct live berhenti", "workspace", cam.slug, "camera", cam.code, "mode", mode, "err", err)
			}
			s.directLive.mu.Lock()
			p.exited = true
			p.lastErr = lastErr
			p.retryAt = s.Now().Add(backoff)
			s.directLive.mu.Unlock()
		}(want, proc, pctx)
	}
	s.directLive.mu.Unlock()

	for _, p := range toStop {
		p.cancel()
	}
}

func probeVideoCodec(ctx context.Context, src string) string {
	pctx, cancel := context.WithTimeout(ctx, directLiveProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(pctx, "ffprobe",
		"-v", "error",
		"-allowed_media_types", "video",
		"-rtsp_transport", "tcp",
		"-timeout", "5000000",
		"-show_entries", "stream=codec_name",
		"-of", "csv=p=0",
		src,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	return strings.ToLower(strings.TrimSpace(line))
}

func directLiveFFmpegArgs(src, dst string, copyVideo bool) []string {
	if copyVideo {
		return []string{
			"-nostdin", "-hide_banner", "-loglevel", "error",
			"-fflags", "+genpts+discardcorrupt+nobuffer",
			"-allowed_media_types", "video",
			"-rtsp_transport", "tcp", "-timeout", "15000000",
			"-analyzeduration", "2000000", "-probesize", "500000",
			"-i", src,
			"-map", "0:v:0",
			"-c:v", "copy",
			"-an",
			"-f", "rtsp", "-rtsp_transport", "tcp", "-timeout", "10000000", dst,
		}
	}
	return []string{
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-fflags", "+genpts+discardcorrupt+nobuffer",
		"-allowed_media_types", "video",
		"-rtsp_transport", "tcp", "-timeout", "15000000",
		"-analyzeduration", "5000000", "-probesize", "1500000",
		"-i", src,
		"-map", "0:v:0",
		"-threads", "1",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-pix_fmt", "yuv420p", "-r", "10", "-g", "10",
		"-b:v", "250k", "-maxrate", "400k", "-bufsize", "400k",
		"-an",
		"-f", "rtsp", "-rtsp_transport", "tcp", "-timeout", "10000000", dst,
	}
}

func runDirectLiveFFmpeg(ctx context.Context, src, dst string, copyVideo bool) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", directLiveFFmpegArgs(src, dst, copyVideo)...)
	return cmd.Run()
}
