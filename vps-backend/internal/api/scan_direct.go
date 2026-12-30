package api

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	directScanPort        = 554
	directScanConcurrency = 32
	directScanTCPTimeout  = 800 * time.Millisecond
	directScanWSDTimeout  = 1500 * time.Millisecond
	directWSDProbeXML     = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" ` +
		`xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
		`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" ` +
		`xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
		`<e:Header>` +
		`<w:MessageID>uuid:12345678-1234-1234-1234-123456789012</w:MessageID>` +
		`<w:To>urn:schemas-xmlsoap-org:ws:2005:04/discovery</w:To>` +
		`<w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action>` +
		`</e:Header>` +
		`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body>` +
		`</e:Envelope>`
)

// DirectSubnetScan memindai subnet IPv4 privat (port RTSP 554) langsung dari VPS
// lalu memperkaya setiap host terbuka dengan metadata unicast ONVIF WS-Discovery (UDP 3702).
func DirectSubnetScan(ctx context.Context, subnet string) ([]string, []scanHostInfo, error) {
	prefix, ok := parseScanSubnet(subnet)
	if !ok {
		return nil, nil, errors.New("subnet tidak sah")
	}
	hosts := prefixHosts(prefix)
	jobs := make(chan netip.Addr)
	var (
		mu    sync.Mutex
		found []netip.Addr
		wg    sync.WaitGroup
	)
	portStr := strconv.Itoa(directScanPort)
	dialer := net.Dialer{Timeout: directScanTCPTimeout}
	workers := min(directScanConcurrency, len(hosts))
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for addr := range jobs {
				if ctx.Err() != nil {
					return
				}
				conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), portStr))
				if err == nil {
					_ = conn.Close()
					mu.Lock()
					found = append(found, addr)
					mu.Unlock()
				}
			}
		}()
	}
feed:
	for _, addr := range hosts {
		select {
		case <-ctx.Done():
			break feed
		case jobs <- addr:
		}
	}
	close(jobs)
	wg.Wait()

	slices.SortFunc(found, func(a, b netip.Addr) int { return a.Compare(b) })
	outHosts := make([]string, len(found))
	for i, addr := range found {
		outHosts[i] = addr.String()
	}
	if len(found) == 0 || ctx.Err() != nil {
		return outHosts, nil, nil
	}

	infos := make([]scanHostInfo, len(found))
	sem := make(chan struct{}, min(directScanConcurrency, len(found)))
	for i, addr := range found {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, ip netip.Addr) {
			defer wg.Done()
			defer func() { <-sem }()
			infos[idx] = probeWSDiscovery(ctx, ip, directScanWSDTimeout)
		}(i, addr)
	}
	wg.Wait()

	var cleanInfo []scanHostInfo
	for _, info := range infos {
		if info.Name != "" || info.Hardware != "" || info.MAC != "" {
			cleanInfo = append(cleanInfo, info)
		}
	}
	return outHosts, cleanInfo, nil
}

func prefixHosts(p netip.Prefix) []netip.Addr {
	p = p.Masked()
	var all []netip.Addr
	for addr := p.Addr(); p.Contains(addr); addr = addr.Next() {
		all = append(all, addr)
		if !addr.Next().IsValid() {
			break
		}
	}
	if p.Bits() < 31 && len(all) > 2 {
		return all[1 : len(all)-1]
	}
	return all
}

func probeWSDiscovery(ctx context.Context, addr netip.Addr, timeout time.Duration) scanHostInfo {
	info := scanHostInfo{IP: addr.String()}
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
	if _, err := conn.Write([]byte(directWSDProbeXML)); err != nil {
		return info
	}
	buf := make([]byte, 8192)
	n, err := conn.Read(buf)
	if err != nil || n == 0 {
		return info
	}
	name, hardware, mac := parseWSDScopes(buf[:n])
	info.Name = clip(strings.TrimSpace(name), scanMaxTextLength)
	info.Hardware = clip(strings.TrimSpace(hardware), scanMaxTextLength)
	info.MAC = clip(strings.ToLower(strings.TrimSpace(mac)), 32)
	return info
}

func parseWSDScopes(body []byte) (name, hardware, mac string) {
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
					if v, ok := wsdScopeValue(scope, "name/"); ok && name == "" {
						name = v
					} else if v, ok := wsdScopeValue(scope, "hardware/"); ok && hardware == "" {
						hardware = v
					} else if v, ok := wsdScopeValue(scope, "MAC/"); ok && mac == "" {
						mac = strings.ToLower(v)
					} else if v, ok := wsdScopeValue(scope, "mac/"); ok && mac == "" {
						mac = strings.ToLower(v)
					}
				}
			}
		}
	}
	return name, hardware, mac
}

func wsdScopeValue(scope, key string) (string, bool) {
	rest, ok := strings.CutPrefix(scope, "onvif://www.onvif.org/")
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
