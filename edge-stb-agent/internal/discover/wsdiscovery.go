package discover

import (
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	wsDiscoveryPort = 3702
	wsProbeTimeout  = 1500 * time.Millisecond
	wsProbeXML      = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" ` +
		`xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
		`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" ` +
		`xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
		`<e:Header>` +
		`<w:MessageID>uuid:12345678-1234-1234-1234-123456789012</w:MessageID>` +
		`<w:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
		`<w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action>` +
		`</e:Header>` +
		`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body>` +
		`</e:Envelope>`
)

// HostInfo berisi alamat kamera RTSP dan metadata opsional dari ONVIF WS-Discovery.
type HostInfo struct {
	IP       string `json:"ip"`
	Name     string `json:"name,omitempty"`
	Hardware string `json:"hardware,omitempty"`
	MAC      string `json:"mac,omitempty"`
}

// ParseWSDiscoveryScopes mengekstrak nama, model hardware, dan MAC dari XML ProbeMatches.
func ParseWSDiscoveryScopes(body []byte) (name, hardware, mac string) {
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	var inScopes bool
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "Scopes" {
				inScopes = true
				buf.Reset()
			}
		case xml.CharData:
			if inScopes {
				buf.Write(t)
			}
		case xml.EndElement:
			if inScopes && t.Name.Local == "Scopes" {
				inScopes = false
				for _, scope := range strings.Fields(buf.String()) {
					if v, ok := scopeValue(scope, "name/"); ok && name == "" {
						name = v
					} else if v, ok := scopeValue(scope, "hardware/"); ok && hardware == "" {
						hardware = v
					} else if v, ok := scopeValue(scope, "MAC/"); ok && mac == "" {
						mac = strings.ToLower(v)
					} else if v, ok := scopeValue(scope, "mac/"); ok && mac == "" {
						mac = strings.ToLower(v)
					}
				}
			}
		}
	}
	return name, hardware, mac
}

func scopeValue(scope, key string) (string, bool) {
	const prefix = "onvif://www.onvif.org/"
	rest, ok := strings.CutPrefix(scope, prefix)
	if !ok {
		return "", false
	}
	val, ok := strings.CutPrefix(rest, key)
	if !ok || val == "" {
		return "", false
	}
	if unesc, err := url.PathUnescape(val); err == nil {
		val = unesc
	}
	return strings.TrimSpace(val), true
}

// ProbeWSInfo mengirim probe WS-Discovery unicast (UDP 3702) ke IP privat.
// Jika perangkat tidak mendukung ONVIF atau timeout, field metadata dibiarkan kosong.
func ProbeWSInfo(ctx context.Context, ip string, timeout time.Duration) HostInfo {
	info := HostInfo{IP: strings.TrimSpace(ip)}
	addr, err := ParsePrivateIP(info.IP)
	if err != nil {
		return info
	}
	if timeout <= 0 {
		timeout = wsProbeTimeout
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", net.JoinHostPort(addr.String(), "3702"))
	if err != nil {
		return info
	}
	defer conn.Close()
	deadline := time.Now().Add(timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write([]byte(wsProbeXML)); err != nil {
		return info
	}
	buf := make([]byte, 8192)
	n, err := conn.Read(buf)
	if err != nil || n == 0 {
		return info
	}
	info.Name, info.Hardware, info.MAC = ParseWSDiscoveryScopes(buf[:n])
	return info
}

// ScanInfo memindai port TCP RTSP lalu memperkaya setiap IP terbuka dengan metadata WS-Discovery.
func ScanInfo(ctx context.Context, subnet string, port int, timeout time.Duration) ([]string, []HostInfo, error) {
	hosts, err := Scan(ctx, subnet, port, timeout)
	if err != nil || len(hosts) == 0 {
		return hosts, nil, err
	}
	probeTimeout := max(timeout*2, wsProbeTimeout)
	results := make([]HostInfo, len(hosts))
	sem := make(chan struct{}, min(concurrency, len(hosts)))
	var wg sync.WaitGroup
	for i, ip := range hosts {
		if ctx.Err() != nil {
			results[i] = HostInfo{IP: ip}
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, host string) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = ProbeWSInfo(ctx, host, probeTimeout)
		}(i, ip)
	}
	wg.Wait()
	slices.SortFunc(results, func(a, b HostInfo) int {
		return netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP))
	})
	return hosts, results, nil
}
