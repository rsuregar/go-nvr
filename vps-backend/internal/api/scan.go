package api

import (
	"context"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	scanLife          = 2 * time.Minute
	scanCooldown      = 10 * time.Second
	scanMaxResults    = 256
	scanMaxChannels   = 128
	scanMaxTextLength = 150
)

var rfc1918Subnets = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

func parseScanSubnet(raw string) (netip.Prefix, bool) {
	p, err := netip.ParsePrefix(strings.TrimSpace(raw))
	if err != nil || !p.Addr().Is4() || p.Bits() < 24 || p.Bits() > 32 {
		return netip.Prefix{}, false
	}
	p = p.Masked()
	for _, allowed := range rfc1918Subnets {
		if allowed.Bits() <= p.Bits() && allowed.Contains(p.Addr()) {
			return p, true
		}
	}
	return netip.Prefix{}, false
}

func parsePrivateIP(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.Is4() {
		return netip.Addr{}, false
	}
	for _, allowed := range rfc1918Subnets {
		if allowed.Contains(addr) {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

type isapiChannel struct {
	MainID int    `json:"main_id"`
	SubID  int    `json:"sub_id"`
	Name   string `json:"name"`
}

type isapiCreds struct {
	user string
	pass string
}

type scanHostInfo struct {
	IP       string `json:"ip"`
	Name     string `json:"name,omitempty"`
	Hardware string `json:"hardware,omitempty"`
	MAC      string `json:"mac,omitempty"`
	Alias    string `json:"alias,omitempty"`
	APName   string `json:"ap_name,omitempty"`
	Hostname string `json:"hostname,omitempty"`
}

type scanState struct {
	Status      string         `json:"status"`
	Mode        string         `json:"mode,omitempty"`
	Subnet      string         `json:"subnet,omitempty"`
	Host        string         `json:"host,omitempty"`
	Port        int            `json:"port,omitempty"`
	DeviceName  string         `json:"device_name,omitempty"`
	Hosts       []string       `json:"hosts,omitempty"`
	HostInfo    []scanHostInfo `json:"host_info,omitempty"`
	Channels    []isapiChannel `json:"channels,omitempty"`
	Error       string         `json:"error,omitempty"`
	RequestedAt time.Time      `json:"requested_at,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at,omitempty"`

	expiresAt time.Time
	creds     *isapiCreds // hanya di memori, langsung dihapus begitu diambil agen (sekali pakai)
}

// cameraScans menyimpan permintaan dan hasil pindai terakhir per gedung di memori.
type cameraScans struct {
	mu   sync.Mutex
	byWS map[int64]scanState
}

func (c *cameraScans) get(wsID int64, now time.Time) scanState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, ok := c.byWS[wsID]
	if !ok || !now.Before(st.expiresAt) {
		delete(c.byWS, wsID)
		return scanState{Status: "idle"}
	}
	st.creds = nil
	return st
}

// takeTask mengembalikan tugas pending untuk agen; kredensial ISAPI langsung dihapus dari memori.
func (c *cameraScans) takeTask(wsID int64, now time.Time) (scanState, *isapiCreds) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, ok := c.byWS[wsID]
	if !ok || !now.Before(st.expiresAt) {
		delete(c.byWS, wsID)
		return scanState{}, nil
	}
	if st.Status != "pending" {
		return scanState{}, nil
	}
	creds := st.creds
	if st.Mode == "isapi" {
		if creds == nil {
			// Sudah pernah diambil agen; jangan dikirim ulang.
			return scanState{}, nil
		}
		st.creds = nil
		c.byWS[wsID] = st
	}
	return st, creds
}

func (c *cameraScans) startSubnet(wsID int64, subnet string, now time.Time) (scanState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byWS == nil {
		c.byWS = map[int64]scanState{}
	}
	if prev, ok := c.byWS[wsID]; ok && prev.Status == "pending" && now.Before(prev.expiresAt) && now.Sub(prev.RequestedAt) < scanCooldown {
		prev.creds = nil
		return prev, false
	}
	st := scanState{
		Status:      "pending",
		Mode:        "subnet",
		Subnet:      subnet,
		Hosts:       []string{},
		RequestedAt: now,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
	}
	c.byWS[wsID] = st
	return st, true
}

func (c *cameraScans) startISAPI(wsID int64, host string, port int, user, pass string, now time.Time) (scanState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byWS == nil {
		c.byWS = map[int64]scanState{}
	}
	if prev, ok := c.byWS[wsID]; ok && prev.Status == "pending" && now.Before(prev.expiresAt) && now.Sub(prev.RequestedAt) < scanCooldown {
		prev.creds = nil
		return prev, false
	}
	st := scanState{
		Status:      "pending",
		Mode:        "isapi",
		Host:        host,
		Port:        port,
		Channels:    []isapiChannel{},
		RequestedAt: now,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
		creds:       &isapiCreds{user: user, pass: pass},
	}
	c.byWS[wsID] = st
	st.creds = nil
	return st, true
}

func (c *cameraScans) completeSubnet(wsID int64, subnet string, hosts []string, info []scanHostInfo, scanErr string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, ok := c.byWS[wsID]
	if !ok || !now.Before(prev.expiresAt) || prev.Status != "pending" || prev.Mode != "subnet" || prev.Subnet != subnet {
		return false
	}
	status := "done"
	if scanErr != "" {
		status = "error"
	}
	c.byWS[wsID] = scanState{
		Status:      status,
		Mode:        "subnet",
		Subnet:      subnet,
		Hosts:       hosts,
		HostInfo:    info,
		Error:       scanErr,
		RequestedAt: prev.RequestedAt,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
	}
	return true
}

func (c *cameraScans) completeISAPI(wsID int64, host, deviceName string, channels []isapiChannel, scanErr string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, ok := c.byWS[wsID]
	if !ok || !now.Before(prev.expiresAt) || prev.Status != "pending" || prev.Mode != "isapi" || prev.Host != host {
		return false
	}
	status := "done"
	if scanErr != "" {
		status = "error"
	}
	c.byWS[wsID] = scanState{
		Status:      status,
		Mode:        "isapi",
		Host:        host,
		Port:        prev.Port,
		DeviceName:  deviceName,
		Channels:    channels,
		Error:       scanErr,
		RequestedAt: prev.RequestedAt,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
	}
	return true
}

func (s *Server) startScan(w http.ResponseWriter, r *http.Request) {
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
		Mode     string `json:"mode"`
		Subnet   string `json:"subnet"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Mode == "isapi" || (in.Mode == "" && in.Host != "" && in.Subnet == "") {
		addr, ok := parsePrivateIP(in.Host)
		if !ok {
			fail(w, http.StatusBadRequest, "invalid_host")
			return
		}
		port := in.Port
		if port == 0 {
			port = 80
		}
		if port < 1 || port > 65535 {
			fail(w, http.StatusBadRequest, "invalid_port")
			return
		}
		user := strings.TrimSpace(in.User)
		if user == "" || in.Password == "" {
			fail(w, http.StatusBadRequest, "invalid_credentials")
			return
		}
		st, started := s.scans.startISAPI(ws.ID, addr.String(), port, user, in.Password, s.Now())
		if !started {
			fail(w, http.StatusConflict, "scan_busy")
			return
		}
		writeJSON(w, http.StatusAccepted, st)
		return
	}
	prefix, ok := parseScanSubnet(in.Subnet)
	if !ok {
		fail(w, http.StatusBadRequest, "invalid_subnet")
		return
	}
	st, started := s.scans.startSubnet(ws.ID, prefix.String(), s.Now())
	if !started {
		fail(w, http.StatusConflict, "scan_busy")
		return
	}
	if s.DirectScan != nil && ws.WireGuardIP != "" {
		agentOnline := false
		if n, err := s.Store.Node(r.Context(), ws.ID); err == nil {
			agentOnline = s.Now().Sub(n.LastSeenAt) <= nodeOnline
		}
		if !agentOnline {
			go s.runDirectSubnetScan(ws.ID, prefix.String())
		}
	}
	writeJSON(w, http.StatusAccepted, st)
}

func (s *Server) runDirectSubnetScan(wsID int64, subnet string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	hosts, info, err := s.DirectScan(ctx, subnet)
	scanErr := ""
	if err != nil {
		scanErr = clip(strings.TrimSpace(err.Error()), maxErrorLen)
	}
	info = s.enrichWithRuijie(ctx, hosts, info)
	s.scans.completeSubnet(wsID, subnet, hosts, info, scanErr, s.Now())
}

func (s *Server) getScan(w http.ResponseWriter, r *http.Request) {
	ws, err := s.seenWorkspace(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	if !current(r).grants.Manage(ws.ID) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, s.scans.get(ws.ID, s.Now()))
}

func (s *Server) edgeScanTask(w http.ResponseWriter, r *http.Request) {
	st, creds := s.scans.takeTask(edgeWorkspace(r).ID, s.Now())
	if st.Status != "pending" {
		writeJSON(w, http.StatusOK, map[string]string{"mode": "", "subnet": ""})
		return
	}
	if st.Mode == "isapi" && creds != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"mode":     "isapi",
			"host":     st.Host,
			"port":     st.Port,
			"user":     creds.user,
			"password": creds.pass,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": "subnet", "subnet": st.Subnet})
}

func (s *Server) edgeScanResult(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode       string         `json:"mode"`
		Subnet     string         `json:"subnet"`
		Hosts      []string       `json:"hosts"`
		HostInfo   []scanHostInfo `json:"host_info"`
		Host       string         `json:"host"`
		DeviceName string         `json:"device_name"`
		Channels   []isapiChannel `json:"channels"`
		Error      string         `json:"error"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Mode == "isapi" {
		addr, ok := parsePrivateIP(in.Host)
		if !ok || len(in.Channels) > scanMaxChannels {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var clean []isapiChannel
		seen := map[int]bool{}
		for _, ch := range in.Channels {
			if ch.MainID < 100 || ch.MainID%100 != 1 || seen[ch.MainID] {
				continue
			}
			seen[ch.MainID] = true
			sub := ch.SubID
			if sub <= 0 {
				sub = ch.MainID + 1
			}
			clean = append(clean, isapiChannel{
				MainID: ch.MainID,
				SubID:  sub,
				Name:   clip(strings.TrimSpace(ch.Name), scanMaxTextLength),
			})
		}
		slices.SortFunc(clean, func(a, b isapiChannel) int { return a.MainID - b.MainID })
		s.scans.completeISAPI(
			edgeWorkspace(r).ID,
			addr.String(),
			clip(strings.TrimSpace(in.DeviceName), scanMaxTextLength),
			clean,
			clip(strings.TrimSpace(in.Error), maxErrorLen),
			s.Now(),
		)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	prefix, ok := parseScanSubnet(in.Subnet)
	if !ok || len(in.Hosts) > scanMaxResults || len(in.HostInfo) > scanMaxResults {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	seen := map[netip.Addr]struct{}{}
	var clean []netip.Addr
	for _, raw := range in.Hosts {
		addr, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !addr.Is4() || !prefix.Contains(addr) {
			continue
		}
		if _, dup := seen[addr]; !dup {
			seen[addr] = struct{}{}
			clean = append(clean, addr)
		}
	}
	slices.SortFunc(clean, func(a, b netip.Addr) int { return a.Compare(b) })
	hosts := make([]string, len(clean))
	for i, addr := range clean {
		hosts[i] = addr.String()
	}
	infoMap := map[string]scanHostInfo{}
	for _, item := range in.HostInfo {
		addr, err := netip.ParseAddr(strings.TrimSpace(item.IP))
		if err != nil || !addr.Is4() || !prefix.Contains(addr) {
			continue
		}
		if _, ok := seen[addr]; !ok {
			continue
		}
		if _, dup := infoMap[addr.String()]; dup {
			continue
		}
		infoMap[addr.String()] = scanHostInfo{
			IP:       addr.String(),
			Name:     clip(strings.TrimSpace(item.Name), scanMaxTextLength),
			Hardware: clip(strings.TrimSpace(item.Hardware), scanMaxTextLength),
			MAC:      clip(strings.ToLower(strings.TrimSpace(item.MAC)), 32),
		}
	}
	var hostInfo []scanHostInfo
	for _, ip := range hosts {
		if info, ok := infoMap[ip]; ok && (info.Name != "" || info.Hardware != "" || info.MAC != "") {
			hostInfo = append(hostInfo, info)
		}
	}
	hostInfo = s.enrichWithRuijie(r.Context(), hosts, hostInfo)
	s.scans.completeSubnet(edgeWorkspace(r).ID, prefix.String(), hosts, hostInfo, clip(strings.TrimSpace(in.Error), maxErrorLen), s.Now())
	w.WriteHeader(http.StatusNoContent)
}
