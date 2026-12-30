package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ruijieClientEntry struct {
	IP       string
	MAC      string
	Hostname string
	Alias    string
	APName   string
}

type ruijieClient struct {
	mu      sync.Mutex
	token   string
	expires time.Time
	cached  []ruijieClientEntry
	cacheAt time.Time
}

const (
	ruijieTokenTTL  = 30 * time.Minute
	ruijieCacheTTL  = 30 * time.Second
	ruijiePageLimit = 500
)

// enrichWithRuijie menggabungkan alias, nama AP, dan hostname dari Ruijie Cloud Open API
// bila RUIJIE_APP_ID & RUIJIE_SECRET dikonfigurasi. Kegagalan diabaikan agar scan tetap selesai.
func (s *Server) enrichWithRuijie(ctx context.Context, hosts []string, info []scanHostInfo) []scanHostInfo {
	if len(hosts) == 0 {
		return info
	}
	if s.RuijieLookup != nil {
		return s.RuijieLookup(ctx, hosts, info)
	}
	if s.Cfg.RuijieAppID == "" || s.Cfg.RuijieSecret == "" {
		return info
	}
	rctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	entries, err := s.fetchRuijieClients(rctx)
	if err != nil {
		slog.Warn("gagal membaca daftar klien Ruijie Cloud", "err", err)
		return info
	}
	return mergeRuijieInfo(hosts, info, entries)
}

func mergeRuijieInfo(hosts []string, info []scanHostInfo, entries []ruijieClientEntry) []scanHostInfo {
	byMAC := map[string]ruijieClientEntry{}
	byIP := map[string]ruijieClientEntry{}
	for _, e := range entries {
		if m := normalizeMAC(e.MAC); m != "" {
			byMAC[m] = e
		}
		if ip := strings.TrimSpace(e.IP); ip != "" {
			byIP[ip] = e
		}
	}
	infoByIP := map[string]scanHostInfo{}
	for _, it := range info {
		infoByIP[it.IP] = it
	}
	var out []scanHostInfo
	for _, ip := range hosts {
		item := infoByIP[ip]
		item.IP = ip
		match, ok := byMAC[normalizeMAC(item.MAC)]
		if !ok {
			match, ok = byIP[ip]
		}
		if ok {
			if item.MAC == "" && match.MAC != "" {
				item.MAC = normalizeMAC(match.MAC)
			}
			if match.Alias != "" {
				item.Alias = clip(strings.TrimSpace(match.Alias), scanMaxTextLength)
			}
			if match.APName != "" {
				item.APName = clip(strings.TrimSpace(match.APName), scanMaxTextLength)
			}
			if match.Hostname != "" {
				item.Hostname = clip(strings.TrimSpace(match.Hostname), scanMaxTextLength)
			}
		}
		if item.Name != "" || item.Hardware != "" || item.MAC != "" || item.Alias != "" || item.APName != "" || item.Hostname != "" {
			out = append(out, item)
		}
	}
	return out
}

func normalizeMAC(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, ".", "")
	if len(s) != 12 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(s[i : i+2])
	}
	return b.String()
}

func (s *Server) fetchRuijieClients(ctx context.Context) ([]ruijieClientEntry, error) {
	now := s.Now()
	s.ruijie.mu.Lock()
	if now.Sub(s.ruijie.cacheAt) < ruijieCacheTTL && len(s.ruijie.cached) > 0 {
		out := append([]ruijieClientEntry(nil), s.ruijie.cached...)
		s.ruijie.mu.Unlock()
		return out, nil
	}
	tok, exp := s.ruijie.token, s.ruijie.expires
	s.ruijie.mu.Unlock()

	base := strings.TrimRight(s.Cfg.RuijieAPIURL, "/")
	if tok == "" || !now.Before(exp) {
		newTok, ttl, err := ruijieAccessToken(ctx, base, s.Cfg.RuijieAppID, s.Cfg.RuijieSecret)
		if err != nil {
			return nil, err
		}
		tok = newTok
		s.ruijie.mu.Lock()
		s.ruijie.token = tok
		s.ruijie.expires = now.Add(ttl)
		s.ruijie.mu.Unlock()
	}

	entries, err := ruijieListClients(ctx, base, tok)
	if err != nil {
		return nil, err
	}
	s.ruijie.mu.Lock()
	s.ruijie.cached = append([]ruijieClientEntry(nil), entries...)
	s.ruijie.cacheAt = now
	s.ruijie.mu.Unlock()
	return entries, nil
}

func ruijieAccessToken(ctx context.Context, base, appID, secret string) (string, time.Duration, error) {
	body, _ := json.Marshal(map[string]string{"appid": appID, "secret": secret})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/service/api/oauth20/client/access_token", bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("ruijie token: HTTP %d", res.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		AccessTok   string `json:"accessToken"`
		ExpiresIn   int    `json:"expires_in"`
		Code        int    `json:"code"`
		Msg         string `json:"msg"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", 0, err
	}
	tok := out.AccessToken
	if tok == "" {
		tok = out.AccessTok
	}
	if tok == "" {
		return "", 0, fmt.Errorf("ruijie token kosong (code=%d)", out.Code)
	}
	ttl := ruijieTokenTTL
	if out.ExpiresIn > 120 {
		ttl = time.Duration(out.ExpiresIn-60) * time.Second
	}
	return tok, ttl, nil
}

func ruijieListClients(ctx context.Context, base, token string) ([]ruijieClientEntry, error) {
	body, _ := json.Marshal(map[string]any{"page": 1, "limit": ruijiePageLimit})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/logbizagent/logbiz/api/sta/sta_users?access_token="+token, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ruijie sta_users: HTTP %d", res.StatusCode)
	}
	var raw struct {
		List    []ruijieRawClient `json:"list"`
		StaList []ruijieRawClient `json:"staList"`
		Items   []ruijieRawClient `json:"items"`
		Data    struct {
			List    []ruijieRawClient `json:"list"`
			StaList []ruijieRawClient `json:"staList"`
			Items   []ruijieRawClient `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return nil, err
	}
	rows := raw.List
	if len(rows) == 0 {
		rows = raw.StaList
	}
	if len(rows) == 0 {
		rows = raw.Items
	}
	if len(rows) == 0 {
		rows = raw.Data.List
	}
	if len(rows) == 0 {
		rows = raw.Data.StaList
	}
	if len(rows) == 0 {
		rows = raw.Data.Items
	}
	out := make([]ruijieClientEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, ruijieClientEntry{
			IP:       firstNonEmpty(r.IP, r.UserIP),
			MAC:      firstNonEmpty(r.MAC, r.UserMAC),
			Hostname: firstNonEmpty(r.HostName, r.Hostname),
			Alias:    firstNonEmpty(r.Alias, r.DeviceName),
			APName:   firstNonEmpty(r.APName, r.ConnectedDevice),
		})
	}
	return out, nil
}

type ruijieRawClient struct {
	IP              string `json:"ip"`
	UserIP          string `json:"userIp"`
	MAC             string `json:"mac"`
	UserMAC         string `json:"userMac"`
	HostName        string `json:"hostName"`
	Hostname        string `json:"hostname"`
	Alias           string `json:"alias"`
	DeviceName      string `json:"deviceName"`
	APName          string `json:"apName"`
	ConnectedDevice string `json:"connectedDevice"`
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
