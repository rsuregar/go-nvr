package api

import (
	"errors"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	maxName = 150
	// STB yang diam lebih lama dari ini dianggap mati (PRD 1).
	nodeOnline = 150 * time.Second
)

// code berlaku untuk slug gedung dan kode kamera: keduanya menjadi nama folder dan path live.
var code = regexp.MustCompile(`^[a-z0-9-]{1,100}$`)

func validName(s string) bool { return s != "" && utf8.RuneCountInString(s) <= maxName }

// Hanya "UTC" atau "Benua/Kota": Go juga menerima nama seperti "Local" (zona VPS), "localtime",
// atau "Factory", yang ditolak browser sehingga halaman Kelola tidak bisa digambar.
var timezoneName = regexp.MustCompile(`^(UTC|(Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific)/[A-Za-z0-9_+/-]+)$`)

func validTimezone(s string) bool {
	_, err := time.LoadLocation(s)
	return err == nil && timezoneName.MatchString(s) && len(s) <= 64
}

// parseIP menerima kosong (belum diisi) atau satu alamat IP, dalam bentuk bakunya.
func parseIP(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	addr, err := netip.ParseAddr(s)
	if err != nil || addr.Zone() != "" || addr.IsUnspecified() {
		return "", false
	}
	return addr.Unmap().String(), true
}

type nodeJSON struct {
	Online     bool      `json:"online"`
	LastSeenAt time.Time `json:"last_seen_at"`
	store.NodeData
}

// parseCameraSubnet menerima kosong atau CIDR IPv4 privat (/24 sampai /32) dalam bentuk baku.
func parseCameraSubnet(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	p, ok := parseScanSubnet(s)
	if !ok {
		return "", false
	}
	return p.String(), true
}

func (s *Server) workspaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Workspaces(r.Context())
	if err != nil {
		failErr(w, r, err)
		return
	}
	type item struct {
		ID           int64     `json:"id"`
		Slug         string    `json:"slug"`
		Name         string    `json:"name"`
		Timezone     string    `json:"timezone"`
		CanManage    bool      `json:"can_manage"`
		IP           string    `json:"wireguard_ip,omitempty"`  // hanya untuk Super Admin
		CameraSubnet string    `json:"camera_subnet,omitempty"` // hanya untuk pengelola
		Node         *nodeJSON `json:"node,omitempty"`          // keadaan STB, hanya untuk pengelola
	}
	g := current(r).grants
	out := []item{}
	for _, v := range list {
		if !g.Sees(v.ID) {
			continue
		}
		it := item{ID: v.ID, Slug: v.Slug, Name: v.Name, Timezone: v.Timezone, CanManage: g.Manage(v.ID)}
		if g.Root() {
			it.IP = v.WireGuardIP
		}
		if it.CanManage {
			it.CameraSubnet = v.CameraSubnet
			switch n, err := s.Store.Node(r.Context(), v.ID); {
			case err == nil:
				it.Node = &nodeJSON{s.Now().Sub(n.LastSeenAt) <= nodeOnline, n.LastSeenAt, n.Data}
			case !errors.Is(err, store.ErrNotFound):
				failErr(w, r, err)
				return
			}
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug, Name, Timezone string
		WireGuardIP          string `json:"wireguard_ip"`
		CameraSubnet         string `json:"camera_subnet"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ws := store.Workspace{Slug: in.Slug, Name: strings.TrimSpace(in.Name), Timezone: in.Timezone}
	if ws.Timezone == "" {
		ws.Timezone = "Asia/Jakarta"
	}
	ip, ipOK := parseIP(in.WireGuardIP)
	ws.WireGuardIP = ip
	subnet, subnetOK := parseCameraSubnet(in.CameraSubnet)
	ws.CameraSubnet = subnet
	switch {
	case !ipOK:
		fail(w, http.StatusBadRequest, "invalid_ip")
	case !subnetOK:
		fail(w, http.StatusBadRequest, "invalid_subnet")
	case !code.MatchString(ws.Slug):
		fail(w, http.StatusBadRequest, "invalid_slug")
	case !validName(ws.Name):
		fail(w, http.StatusBadRequest, "invalid_name")
	case !validTimezone(ws.Timezone):
		fail(w, http.StatusBadRequest, "invalid_timezone")
	default:
		key, hash := auth.NewToken()
		id, err := s.Store.CreateWorkspace(r.Context(), ws, hash)
		if errors.Is(err, store.ErrIPTaken) {
			fail(w, http.StatusConflict, "ip_taken")
			return
		}
		if err != nil {
			failDuplicate(w, r, err, "slug_taken")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "edge_key": key})
	}
}

func (s *Server) workspaceInPath(r *http.Request) (store.Workspace, error) {
	id, err := pathID(r)
	if err != nil {
		return store.Workspace{}, err
	}
	return s.Store.WorkspaceByID(r.Context(), id)
}

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspaceInPath(r)
	if err != nil {
		failErr(w, r, err)
		return
	}
	var in struct {
		Name, Timezone *string
		WireGuardIP    *string `json:"wireguard_ip"`
		CameraSubnet   *string `json:"camera_subnet"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		if ws.Name = strings.TrimSpace(*in.Name); !validName(ws.Name) {
			fail(w, http.StatusBadRequest, "invalid_name")
			return
		}
	}
	if in.Timezone != nil {
		if ws.Timezone = *in.Timezone; !validTimezone(ws.Timezone) {
			fail(w, http.StatusBadRequest, "invalid_timezone")
			return
		}
	}
	if in.WireGuardIP != nil {
		ip, ok := parseIP(*in.WireGuardIP)
		if !ok {
			fail(w, http.StatusBadRequest, "invalid_ip")
			return
		}
		ws.WireGuardIP = ip
	}
	if in.CameraSubnet != nil {
		subnet, ok := parseCameraSubnet(*in.CameraSubnet)
		if !ok {
			fail(w, http.StatusBadRequest, "invalid_subnet")
			return
		}
		ws.CameraSubnet = subnet
	}
	err = s.Store.UpdateWorkspace(r.Context(), ws)
	if errors.Is(err, store.ErrIPTaken) {
		fail(w, http.StatusConflict, "ip_taken")
		return
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspaceInPath(r)
	if err == nil {
		err = s.Store.DeleteWorkspace(r.Context(), ws.ID)
	}
	if errors.Is(err, store.ErrInUse) {
		fail(w, http.StatusConflict, "has_cameras")
		return
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.kickViewers()
	w.WriteHeader(http.StatusNoContent)
}

// newEdgeKey mengganti kunci STB; yang lama langsung tidak berlaku.
func (s *Server) newEdgeKey(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspaceInPath(r)
	key, hash := auth.NewToken()
	if err == nil {
		err = s.Store.SetEdgeKey(r.Context(), ws.ID, hash)
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	s.tunnels.closeAll(ws.ID)
	writeJSON(w, http.StatusOK, map[string]string{"edge_key": key})
}
