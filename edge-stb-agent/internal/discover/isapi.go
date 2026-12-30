package discover

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultISAPIPort = 80
	maxISAPIBody     = 2 << 20
	maxISAPIChannels = 128
)

var (
	errInvalidHost = errors.New("IP perangkat harus IPv4 privat (RFC1918)")
	errNoChannels  = errors.New("tidak ada channel kamera yang ditemukan lewat ISAPI")
)

// Channel adalah satu channel kamera yang ditemukan dari NVR/kamera Hikvision via ISAPI.
type Channel struct {
	MainID int    `json:"main_id"`
	SubID  int    `json:"sub_id"`
	Name   string `json:"name"`
}

// ISAPIResult adalah hasil penemuan perangkat Hikvision.
type ISAPIResult struct {
	DeviceName string    `json:"device_name,omitempty"`
	Channels   []Channel `json:"channels"`
}

// ParsePrivateIP memeriksa satu alamat IPv4 privat (RFC1918).
func ParsePrivateIP(raw string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.Is4() {
		return netip.Addr{}, errInvalidHost
	}
	for _, allowed := range rfc1918 {
		if allowed.Contains(addr) {
			return addr, nil
		}
	}
	return netip.Addr{}, errInvalidHost
}

// DiscoverISAPI mengambil nama perangkat dan daftar channel dari NVR/kamera Hikvision
// lewat HTTP ISAPI (Digest Auth MD5). Kredensial tidak pernah ditulis ke log atau error.
func DiscoverISAPI(ctx context.Context, host string, port int, user, pass string) (ISAPIResult, error) {
	addr, err := ParsePrivateIP(host)
	if err != nil {
		return ISAPIResult{}, err
	}
	if port < 1 || port > 65535 {
		return ISAPIResult{}, errors.New("port HTTP tidak sah")
	}
	if strings.TrimSpace(user) == "" || pass == "" {
		return ISAPIResult{}, errors.New("username dan password wajib diisi")
	}

	c := &digestClient{
		http: &http.Client{
			Timeout:       6 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		base: "http://" + net.JoinHostPort(addr.String(), strconv.Itoa(port)),
		user: strings.TrimSpace(user),
		pass: pass,
	}
	scrub := func(err error) error {
		if err == nil {
			return nil
		}
		return errors.New(strings.ReplaceAll(err.Error(), pass, "***"))
	}

	status, body, err := c.get(ctx, "/ISAPI/System/deviceInfo")
	if err != nil {
		return ISAPIResult{}, scrub(err)
	}
	if status == http.StatusUnauthorized {
		return ISAPIResult{}, errors.New("autentikasi ISAPI ditolak (periksa username/password)")
	}
	if status != http.StatusOK {
		return ISAPIResult{}, fmt.Errorf("perangkat membalas HTTP %d untuk ISAPI", status)
	}
	var info struct {
		DeviceName string `xml:"deviceName"`
	}
	_ = xml.Unmarshal(body, &info)

	channels := streamingChannels(ctx, c)
	proxyNames := inputProxyChannels(ctx, c)
	if len(channels) == 0 {
		channels = proxyNames
	} else if len(proxyNames) > 0 {
		byID := make(map[int]string, len(proxyNames))
		for _, p := range proxyNames {
			if p.Name != "" {
				byID[p.MainID] = p.Name
			}
		}
		// Banyak NVR mengisi channelName di /Streaming/channels hanya dengan angka ID (mis. "101").
		for i := range channels {
			if channels[i].Name == "" || isAllDigits(channels[i].Name) {
				if realName := byID[channels[i].MainID]; realName != "" {
					channels[i].Name = realName
				}
			}
		}
	}
	if len(channels) == 0 {
		return ISAPIResult{}, errNoChannels
	}
	slices.SortFunc(channels, func(a, b Channel) int { return a.MainID - b.MainID })
	if len(channels) > maxISAPIChannels {
		channels = channels[:maxISAPIChannels]
	}
	return ISAPIResult{
		DeviceName: strings.TrimSpace(info.DeviceName),
		Channels:   channels,
	}, nil
}

func streamingChannels(ctx context.Context, c *digestClient) []Channel {
	status, body, err := c.get(ctx, "/ISAPI/Streaming/channels")
	if err != nil || status != http.StatusOK {
		return nil
	}
	var list struct {
		Items []struct {
			ID   int    `xml:"id"`
			Name string `xml:"channelName"`
		} `xml:"StreamingChannel"`
	}
	if err := xml.Unmarshal(body, &list); err != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []Channel
	for _, it := range list.Items {
		if it.ID < 100 || it.ID%100 != 1 || seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = fmt.Sprintf("CH %d", it.ID/100)
		}
		out = append(out, Channel{MainID: it.ID, SubID: it.ID + 1, Name: name})
	}
	return out
}

func inputProxyChannels(ctx context.Context, c *digestClient) []Channel {
	status, body, err := c.get(ctx, "/ISAPI/ContentMgmt/InputProxy/channels")
	if err != nil || status != http.StatusOK {
		return nil
	}
	var list struct {
		Items []struct {
			ID   int    `xml:"id"`
			Name string `xml:"name"`
		} `xml:"InputProxyChannel"`
	}
	if err := xml.Unmarshal(body, &list); err != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []Channel
	for _, it := range list.Items {
		if it.ID < 1 {
			continue
		}
		mainID := it.ID*100 + 1
		if seen[mainID] {
			continue
		}
		seen[mainID] = true
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = fmt.Sprintf("CH %d", it.ID)
		}
		out = append(out, Channel{MainID: mainID, SubID: mainID + 1, Name: name})
	}
	return out
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

type digestChallenge struct {
	realm, nonce, opaque, qop, algorithm string
	nc                                   uint32
}

type digestClient struct {
	http       *http.Client
	base       string
	user, pass string
	auth       *digestChallenge
}

func (c *digestClient) rawGet(ctx context.Context, path, authHeader string) (int, []byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return 0, nil, "", err
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxISAPIBody))
	if err != nil {
		return 0, nil, "", err
	}
	return res.StatusCode, body, res.Header.Get("WWW-Authenticate"), nil
}

func (c *digestClient) get(ctx context.Context, path string) (int, []byte, error) {
	if c.auth == nil {
		status, body, wwwAuth, err := c.rawGet(ctx, path, "")
		if err != nil || status != http.StatusUnauthorized {
			return status, body, err
		}
		ch := parseDigestChallenge(wwwAuth)
		if ch == nil {
			return 0, nil, errors.New("skema autentikasi perangkat tidak dikenali (bukan Digest MD5)")
		}
		c.auth = ch
	}
	for attempt := range 2 {
		hdr := c.auth.header(c.user, c.pass, http.MethodGet, path)
		status, body, wwwAuth, err := c.rawGet(ctx, path, hdr)
		if err != nil {
			return 0, nil, err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			if ch := parseDigestChallenge(wwwAuth); ch != nil {
				c.auth = ch
				continue
			}
		}
		return status, body, nil
	}
	return http.StatusUnauthorized, nil, nil
}

func parseDigestChallenge(header string) *digestChallenge {
	trimmed := strings.TrimSpace(header)
	if len(trimmed) < 6 || !strings.EqualFold(trimmed[:6], "Digest") {
		return nil
	}
	rest := strings.TrimLeft(trimmed[6:], " \t")
	m := map[string]string{}
	i := 0
	for i < len(rest) {
		for i < len(rest) && (rest[i] == ' ' || rest[i] == ',' || rest[i] == '\t') {
			i++
		}
		ks := i
		for i < len(rest) && rest[i] != '=' && rest[i] != ',' {
			i++
		}
		if i >= len(rest) || rest[i] != '=' {
			break
		}
		key := strings.ToLower(strings.TrimSpace(rest[ks:i]))
		i++
		var val string
		if i < len(rest) && rest[i] == '"' {
			i++
			var b strings.Builder
			for i < len(rest) && rest[i] != '"' {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
				}
				b.WriteByte(rest[i])
				i++
			}
			if i < len(rest) {
				i++
			}
			val = b.String()
		} else {
			vs := i
			for i < len(rest) && rest[i] != ',' {
				i++
			}
			val = strings.TrimSpace(rest[vs:i])
		}
		m[key] = val
	}
	realm, nonce := m["realm"], m["nonce"]
	if realm == "" || nonce == "" {
		return nil
	}
	alg := m["algorithm"]
	if alg != "" && !strings.EqualFold(alg, "MD5") {
		return nil
	}
	return &digestChallenge{
		realm:     realm,
		nonce:     nonce,
		opaque:    m["opaque"],
		qop:       m["qop"],
		algorithm: alg,
	}
}

func (ch *digestChallenge) header(user, pass, method, uri string) string {
	ch.nc++
	nc := fmt.Sprintf("%08x", ch.nc)
	var cb [8]byte
	_, _ = rand.Read(cb[:])
	cnonce := hex.EncodeToString(cb[:])

	var qop string
	for _, part := range strings.Split(ch.qop, ",") {
		if strings.TrimSpace(part) == "auth" {
			qop = "auth"
			break
		}
	}
	ha1 := md5Hex(user + ":" + ch.realm + ":" + pass)
	ha2 := md5Hex(method + ":" + uri)
	var resp string
	if qop != "" {
		resp = md5Hex(ha1 + ":" + ch.nonce + ":" + nc + ":" + cnonce + ":" + qop + ":" + ha2)
	} else {
		resp = md5Hex(ha1 + ":" + ch.nonce + ":" + ha2)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", algorithm=MD5`,
		escapeQuoted(user), escapeQuoted(ch.realm), escapeQuoted(ch.nonce), escapeQuoted(uri), resp)
	if ch.opaque != "" {
		fmt.Fprintf(&b, `, opaque="%s"`, escapeQuoted(ch.opaque))
	}
	if qop != "" {
		fmt.Fprintf(&b, `, qop=%s, nc=%s, cnonce="%s"`, qop, nc, cnonce)
	}
	return b.String()
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func escapeQuoted(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}
