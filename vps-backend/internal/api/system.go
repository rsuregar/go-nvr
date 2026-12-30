package api

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const systemCacheTTL = 5 * time.Second

type cpuSample struct {
	idle  uint64
	total uint64
}

type systemCache struct {
	mu      sync.Mutex
	cached  *systemStatusJSON
	cacheAt time.Time
	lastCPU cpuSample
	hasCPU  bool
}

type hostMetricsJSON struct {
	Cores          int     `json:"cores"`
	CPUPct         float64 `json:"cpu_pct"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	MemTotalBytes  uint64  `json:"mem_total_bytes"`
	MemUsedBytes   uint64  `json:"mem_used_bytes"`
	MemAvailBytes  uint64  `json:"mem_avail_bytes"`
	DiskTotalBytes uint64  `json:"disk_total_bytes"`
	DiskFreeBytes  uint64  `json:"disk_free_bytes"`
	UptimeSeconds  uint64  `json:"uptime_seconds"`
}

type liveMetricsJSON struct {
	Enabled         bool `json:"enabled"`
	MaxTotal        int  `json:"max_total"`
	MaxTranscode    int  `json:"max_transcode"`
	ActiveTotal     int  `json:"active_total"`
	ActiveCopy      int  `json:"active_copy"`
	ActiveTranscode int  `json:"active_transcode"`
	ActiveProbing   int  `json:"active_probing"`
	ActiveError     int  `json:"active_error"`
	FFmpegCount     int  `json:"ffmpeg_count"`
	FFmpegRSSBytes  uint64 `json:"ffmpeg_rss_bytes"`
}

type gatewayStatusJSON struct {
	WorkspaceID     int64    `json:"workspace_id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	WireGuardIP     string   `json:"wireguard_ip"`
	CameraSubnet    string   `json:"camera_subnet,omitempty"`
	Online          bool     `json:"online"`
	HandshakeAgeSec *int64   `json:"handshake_age_sec,omitempty"`
	RXBytes         uint64   `json:"rx_bytes"`
	TXBytes         uint64   `json:"tx_bytes"`
	RTTMs           *float64 `json:"rtt_ms,omitempty"`
	CamerasActive   int      `json:"cameras_active"`
	CamerasLive     int      `json:"cameras_live"`
	CamerasError    int      `json:"cameras_error"`
}

type systemStatusJSON struct {
	CollectedAt time.Time           `json:"collected_at"`
	Host        hostMetricsJSON     `json:"host"`
	Live        liveMetricsJSON     `json:"live"`
	Gateways    []gatewayStatusJSON `json:"gateways"`
	WGAvailable bool                `json:"wg_available"`
}

type wgPeerDump struct {
	allowedIPs      string
	lastHandshake   int64
	rxBytes         uint64
	txBytes         uint64
}

var pingTimeRe = regexp.MustCompile(`time[=<]([0-9.]+)\s*ms`)

func (s *Server) systemStatus(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	s.sys.mu.Lock()
	if s.sys.cached != nil && now.Sub(s.sys.cacheAt) < systemCacheTTL {
		out := *s.sys.cached
		s.sys.mu.Unlock()
		writeJSON(w, http.StatusOK, out)
		return
	}
	s.sys.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()

	host := s.readHostMetrics()
	dl := s.directLive.summary(s.Cfg.DirectLive)
	ffCount, ffRSS := readFFmpegStats()
	live := liveMetricsJSON{
		Enabled:         dl.Enabled,
		MaxTotal:        dl.MaxTotal,
		MaxTranscode:    dl.MaxTranscode,
		ActiveTotal:     dl.ActiveTotal,
		ActiveCopy:      dl.ActiveCopy,
		ActiveTranscode: dl.ActiveTranscode,
		ActiveProbing:   dl.ActiveProbing,
		ActiveError:     dl.ActiveError,
		FFmpegCount:     ffCount,
		FFmpegRSSBytes:  ffRSS,
	}

	ready := s.readyPaths(ctx)
	peers, wgOK := readWGDump(ctx)
	workspaces, err := s.Store.Workspaces(ctx)
	if err != nil {
		failErr(w, r, err)
		return
	}

	gateways := make([]gatewayStatusJSON, 0, len(workspaces))
	for _, ws := range workspaces {
		if ws.WireGuardIP == "" {
			continue
		}
		gw := gatewayStatusJSON{
			WorkspaceID:  ws.ID,
			Slug:         ws.Slug,
			Name:         ws.Name,
			WireGuardIP:  ws.WireGuardIP,
			CameraSubnet: ws.CameraSubnet,
		}
		if cams, err := s.Store.CamerasByWorkspace(ctx, ws.ID); err == nil {
			for _, c := range cams {
				if !c.IsActive {
					continue
				}
				gw.CamerasActive++
				isLive := ready[ws.Slug+"/"+c.Code]
				if isLive {
					gw.CamerasLive++
				} else if s.directLive.errorFor(c.ID) != "" {
					gw.CamerasError++
				}
			}
		}
		for _, p := range peers {
			if strings.Contains(p.allowedIPs, ws.WireGuardIP+"/32") || strings.Contains(p.allowedIPs, ws.WireGuardIP) {
				gw.RXBytes = p.rxBytes
				gw.TXBytes = p.txBytes
				if p.lastHandshake > 0 {
					age := now.Unix() - p.lastHandshake
					if age < 0 {
						age = 0
					}
					gw.HandshakeAgeSec = &age
					if age <= 180 {
						gw.Online = true
					}
				}
				break
			}
		}
		gateways = append(gateways, gw)
	}

	// Ping ringan secara paralel untuk mengukur RTT setiap gateway WireGuard.
	var wg sync.WaitGroup
	for i := range gateways {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if rtt, ok := pingRTT(ctx, gateways[idx].WireGuardIP); ok {
				gateways[idx].RTTMs = &rtt
				gateways[idx].Online = true
			}
		}(i)
	}
	wg.Wait()

	out := systemStatusJSON{
		CollectedAt: now,
		Host:        host,
		Live:        live,
		Gateways:    gateways,
		WGAvailable: wgOK,
	}
	s.sys.mu.Lock()
	s.sys.cached = &out
	s.sys.cacheAt = now
	s.sys.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readHostMetrics() hostMetricsJSON {
	h := hostMetricsJSON{Cores: runtime.NumCPU()}
	if sample, ok := readCPUSample(); ok {
		s.sys.mu.Lock()
		if s.sys.hasCPU && sample.total > s.sys.lastCPU.total {
			dt := float64(sample.total - s.sys.lastCPU.total)
			di := float64(sample.idle - s.sys.lastCPU.idle)
			pct := (1.0 - di/dt) * 100.0
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			h.CPUPct = pct
		}
		s.sys.lastCPU = sample
		s.sys.hasCPU = true
		s.sys.mu.Unlock()
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 3 {
			h.Load1, _ = strconv.ParseFloat(f[0], 64)
			h.Load5, _ = strconv.ParseFloat(f[1], 64)
			h.Load15, _ = strconv.ParseFloat(f[2], 64)
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 1 {
			if up, err := strconv.ParseFloat(f[0], 64); err == nil {
				h.UptimeSeconds = uint64(up)
			}
		}
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		defer f.Close()
		var total, avail uint64
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			val, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				total = val * 1024
			case "MemAvailable:":
				avail = val * 1024
			}
		}
		h.MemTotalBytes = total
		h.MemAvailBytes = avail
		if total >= avail {
			h.MemUsedBytes = total - avail
		}
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil {
		h.DiskTotalBytes = st.Blocks * uint64(st.Bsize)
		h.DiskFreeBytes = st.Bavail * uint64(st.Bsize)
	}
	return h
}

func readCPUSample() (cpuSample, bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSample{}, false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return cpuSample{}, false
	}
	var vals []uint64
	var total uint64
	for _, s := range f[1:] {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			continue
		}
		vals = append(vals, v)
		total += v
	}
	if len(vals) < 4 {
		return cpuSample{}, false
	}
	idle := vals[3]
	if len(vals) > 4 {
		idle += vals[4] // iowait
	}
	return cpuSample{idle: idle, total: total}, true
}

func readFFmpegStats() (int, uint64) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0
	}
	pageSize := uint64(os.Getpagesize())
	var count int
	var rss uint64
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err != nil || strings.TrimSpace(string(comm)) != "ffmpeg" {
			continue
		}
		count++
		if statm, err := os.ReadFile("/proc/" + e.Name() + "/statm"); err == nil {
			f := strings.Fields(string(statm))
			if len(f) >= 2 {
				if pages, err := strconv.ParseUint(f[1], 10, 64); err == nil {
					rss += pages * pageSize
				}
			}
		}
	}
	return count, rss
}

func readWGDump(ctx context.Context) ([]wgPeerDump, bool) {
	for _, args := range [][]string{
		{"wg", "show", "wg0", "dump"},
		{"sudo", "-n", "/usr/bin/wg", "show", "wg0", "dump"},
	} {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		cmd := exec.CommandContext(pctx, args[0], args[1:]...)
		out, err := cmd.Output()
		cancel()
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) < 2 {
			return nil, true
		}
		peers := make([]wgPeerDump, 0, len(lines)-1)
		for _, line := range lines[1:] {
			f := strings.Split(line, "\t")
			if len(f) < 7 {
				continue
			}
			hs, _ := strconv.ParseInt(f[4], 10, 64)
			rx, _ := strconv.ParseUint(f[5], 10, 64)
			tx, _ := strconv.ParseUint(f[6], 10, 64)
			peers = append(peers, wgPeerDump{
				allowedIPs:    f[3],
				lastHandshake: hs,
				rxBytes:       rx,
				txBytes:       tx,
			})
		}
		return peers, true
	}
	return nil, false
}

func pingRTT(ctx context.Context, ip string) (float64, bool) {
	pctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(pctx, "ping", "-c", "1", "-W", "1", ip).Output()
	if err != nil {
		return 0, false
	}
	m := pingTimeRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0, true
	}
	v, err := strconv.ParseFloat(m[1], 64)
	return v, err == nil
}
