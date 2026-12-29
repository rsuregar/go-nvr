package api

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	scanLife       = 2 * time.Minute
	scanCooldown   = 10 * time.Second
	scanMaxResults = 256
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

type scanState struct {
	Status      string    `json:"status"`
	Subnet      string    `json:"subnet,omitempty"`
	Hosts       []string  `json:"hosts,omitempty"`
	RequestedAt time.Time `json:"requested_at,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
	expiresAt   time.Time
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
	return st
}

func (c *cameraScans) start(wsID int64, subnet string, now time.Time) (scanState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byWS == nil {
		c.byWS = map[int64]scanState{}
	}
	if prev, ok := c.byWS[wsID]; ok && prev.Status == "pending" && now.Before(prev.expiresAt) && now.Sub(prev.RequestedAt) < scanCooldown {
		return prev, false
	}
	st := scanState{
		Status:      "pending",
		Subnet:      subnet,
		Hosts:       []string{},
		RequestedAt: now,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
	}
	c.byWS[wsID] = st
	return st, true
}

func (c *cameraScans) complete(wsID int64, subnet string, hosts []string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, ok := c.byWS[wsID]
	if !ok || !now.Before(prev.expiresAt) || prev.Status != "pending" || prev.Subnet != subnet {
		return false
	}
	st := scanState{
		Status:      "done",
		Subnet:      subnet,
		Hosts:       hosts,
		RequestedAt: prev.RequestedAt,
		UpdatedAt:   now,
		expiresAt:   now.Add(scanLife),
	}
	c.byWS[wsID] = st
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
		Subnet string `json:"subnet"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	prefix, ok := parseScanSubnet(in.Subnet)
	if !ok {
		fail(w, http.StatusBadRequest, "invalid_subnet")
		return
	}
	st, started := s.scans.start(ws.ID, prefix.String(), s.Now())
	if !started {
		fail(w, http.StatusConflict, "scan_busy")
		return
	}
	writeJSON(w, http.StatusAccepted, st)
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
	st := s.scans.get(edgeWorkspace(r).ID, s.Now())
	subnet := ""
	if st.Status == "pending" {
		subnet = st.Subnet
	}
	writeJSON(w, http.StatusOK, map[string]string{"subnet": subnet})
}

func (s *Server) edgeScanResult(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Subnet string   `json:"subnet"`
		Hosts  []string `json:"hosts"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	prefix, ok := parseScanSubnet(in.Subnet)
	if !ok || len(in.Hosts) > scanMaxResults {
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
	s.scans.complete(edgeWorkspace(r).ID, prefix.String(), hosts, s.Now())
	w.WriteHeader(http.StatusNoContent)
}
