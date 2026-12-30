package api

import (
	"context"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	directLiveInterval = 2 * time.Second
	directLiveBackoff  = 2 * time.Second
	directLiveMax      = 16
)

type directLiveProc struct {
	src     string
	cancel  context.CancelFunc
	done    chan struct{}
	exited  bool
	retryAt time.Time
}

type directLiveManager struct {
	mu      sync.Mutex
	wakeCh  chan struct{}
	running map[int64]*directLiveProc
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

// RunDirectLive menyalakan dan mematikan FFmpeg on-demand langsung dari VPS ke MediaMTX
// untuk kamera aktif pada gedung WireGuard yang tidak memiliki agen STB online.
func (s *Server) RunDirectLive(ctx context.Context) {
	if !s.Cfg.DirectLive || s.Cfg.LivePublishURL == "" || s.Cfg.MediaMTXAPI == "" {
		return
	}
	s.directLive.init()
	defer s.stopAllDirectLive()
	slog.Info("direct live manager aktif")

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
		proc := &directLiveProc{src: want.src, cancel: cancel, done: make(chan struct{})}
		s.directLive.running[want.id] = proc
		go func(cam desiredCam, p *directLiveProc, cctx context.Context) {
			defer close(p.done)
			err := runDirectLiveFFmpeg(cctx, cam.src, cam.dst)
			if cctx.Err() == nil && err != nil {
				slog.Warn("direct live berhenti", "workspace", cam.slug, "camera", cam.code, "err", err)
			}
			s.directLive.mu.Lock()
			p.exited = true
			p.retryAt = s.Now().Add(directLiveBackoff)
			s.directLive.mu.Unlock()
		}(want, proc, pctx)
	}
	s.directLive.mu.Unlock()

	for _, p := range toStop {
		p.cancel()
	}
}

func runDirectLiveFFmpeg(ctx context.Context, src, dst string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-fflags", "+genpts+discardcorrupt+nobuffer",
		"-allowed_media_types", "video",
		"-rtsp_transport", "tcp", "-timeout", "15000000",
		"-analyzeduration", "5000000", "-probesize", "1500000",
		"-i", src,
		"-map", "0:v:0",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-pix_fmt", "yuv420p", "-r", "10", "-g", "10",
		"-b:v", "250k", "-maxrate", "400k", "-bufsize", "400k",
		"-an",
		"-f", "rtsp", "-rtsp_transport", "tcp", "-timeout", "10000000", dst,
	)
	return cmd.Run()
}
