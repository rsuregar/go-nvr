package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestCameraScanFlow(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d/scan", w.a)

	// Non-RFC1918 and oversized subnets must be rejected.
	for _, bad := range []string{"", "127.0.0.0/24", "169.254.0.0/24", "8.8.8.0/24", "192.168.1.0/23", "fd00::/120"} {
		w.want(w.do("POST", url, map[string]any{"subnet": bad}, w.as["adminA"]), 400, `{"error":"invalid_subnet"}`)
	}

	// Initially idle.
	res := w.do("GET", url, nil, w.as["adminA"])
	if res.Code != 200 || !json.Valid(res.Body.Bytes()) {
		t.Fatalf("idle GET scan: %d %s", res.Code, res.Body.String())
	}

	// Admin starts scan for building A.
	res = w.do("POST", url, map[string]any{"subnet": "192.168.10.5/24"}, w.as["adminA"])
	if res.Code != 202 {
		t.Fatalf("start scan: %d %s", res.Code, res.Body.String())
	}
	// Duplicate immediate start is rejected with cooldown.
	w.want(w.do("POST", url, map[string]any{"subnet": "192.168.10.0/24"}, w.as["adminA"]), 409, `{"error":"scan_busy"}`)

	// Other building's agent sees no task; building A's agent receives canonical CIDR.
	otherTask := w.do("GET", "/api/edge/scan", nil, w.otherKey)
	if otherTask.Code != 200 {
		t.Fatalf("other edge scan: %d", otherTask.Code)
	}
	var task struct {
		Subnet string `json:"subnet"`
	}
	must(t, json.Unmarshal(otherTask.Body.Bytes(), &task))
	if task.Subnet != "" {
		t.Fatalf("other building leaked task: %q", task.Subnet)
	}

	myTask := w.do("GET", "/api/edge/scan", nil, w.key)
	must(t, json.Unmarshal(myTask.Body.Bytes(), &task))
	if task.Subnet != "192.168.10.0/24" {
		t.Fatalf("edge scan task = %q, want 192.168.10.0/24", task.Subnet)
	}

	// Edge reports hosts + optional metadata; out-of-subnet and duplicate IPs are dropped and sorted.
	res = w.do("POST", "/api/edge/scan", map[string]any{
		"subnet": "192.168.10.0/24",
		"hosts":  []string{"192.168.10.30", "192.168.10.20", "192.168.10.20", "10.0.0.1", "127.0.0.1"},
		"host_info": []map[string]any{
			{"ip": "192.168.10.20", "name": "CS-C6N-R220", "hardware": "CS-C6N-R220", "mac": "F4:70:18:B7:B1:B8"},
			{"ip": "10.0.0.1", "name": "Ignored"},
		},
	}, w.key)
	if res.Code != 204 {
		t.Fatalf("report scan: %d %s", res.Code, res.Body.String())
	}

	// Admin reads completed results.
	res = w.do("GET", url, nil, w.as["adminA"])
	if res.Code != 200 {
		t.Fatalf("get completed scan: %d %s", res.Code, res.Body.String())
	}
	var st scanState
	must(t, json.Unmarshal(res.Body.Bytes(), &st))
	want := []string{"192.168.10.20", "192.168.10.30"}
	if st.Status != "done" || !slices.Equal(st.Hosts, want) {
		t.Fatalf("completed scan = %+v, want status=done hosts=%v", st, want)
	}
	if len(st.HostInfo) != 1 || st.HostInfo[0].IP != "192.168.10.20" || st.HostInfo[0].MAC != "f4:70:18:b7:b1:b8" {
		t.Fatalf("unexpected host_info: %+v", st.HostInfo)
	}

	// After scanLife expires, state returns to idle.
	w.now = w.now.Add(scanLife + time.Second)
	res = w.do("GET", url, nil, w.as["adminA"])
	must(t, json.Unmarshal(res.Body.Bytes(), &st))
	if st.Status != "idle" {
		t.Fatalf("expired scan status = %q, want idle", st.Status)
	}
}

func TestISAPIScanFlow(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d/scan", w.a)

	// Reject public/loopback hosts, bad ports, and missing credentials.
	w.want(w.do("POST", url, map[string]any{"mode": "isapi", "host": "127.0.0.1", "port": 80, "user": "admin", "password": "pw"}, w.as["adminA"]), 400, `{"error":"invalid_host"}`)
	w.want(w.do("POST", url, map[string]any{"mode": "isapi", "host": "192.168.10.2", "port": 99999, "user": "admin", "password": "pw"}, w.as["adminA"]), 400, `{"error":"invalid_port"}`)
	w.want(w.do("POST", url, map[string]any{"mode": "isapi", "host": "192.168.10.2", "port": 80, "user": "admin", "password": ""}, w.as["adminA"]), 400, `{"error":"invalid_credentials"}`)

	// Start ISAPI scan.
	res := w.do("POST", url, map[string]any{"mode": "isapi", "host": "192.168.10.2", "port": 80, "user": "admin", "password": "secret"}, w.as["adminA"])
	if res.Code != 202 {
		t.Fatalf("start isapi: %d %s", res.Code, res.Body.String())
	}
	// GET for web must never leak password.
	webView := w.do("GET", url, nil, w.as["adminA"])
	if body := webView.Body.String(); body == "" || jsonContains(body, "secret") {
		t.Fatalf("web scan leaked credentials: %s", body)
	}

	// Edge fetches task once (receives credentials), second fetch returns empty (one-time delivery).
	first := w.do("GET", "/api/edge/scan", nil, w.key)
	var job struct {
		Mode     string `json:"mode"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	must(t, json.Unmarshal(first.Body.Bytes(), &job))
	if job.Mode != "isapi" || job.Host != "192.168.10.2" || job.Port != 80 || job.User != "admin" || job.Password != "secret" {
		t.Fatalf("unexpected first edge job: %+v", job)
	}
	second := w.do("GET", "/api/edge/scan", nil, w.key)
	var empty struct {
		Mode string `json:"mode"`
	}
	must(t, json.Unmarshal(second.Body.Bytes(), &empty))
	if empty.Mode != "" {
		t.Fatalf("ISAPI credentials should only be delivered once, got: %s", second.Body.String())
	}

	// Edge reports discovered channels.
	rep := w.do("POST", "/api/edge/scan", map[string]any{
		"mode":        "isapi",
		"host":        "192.168.10.2",
		"device_name": "NVR-SD",
		"channels": []map[string]any{
			{"main_id": 201, "sub_id": 202, "name": "Parkir"},
			{"main_id": 101, "sub_id": 102, "name": "Gerbang"},
			{"main_id": 102, "sub_id": 103, "name": "BadSub"},
		},
	}, w.key)
	if rep.Code != 204 {
		t.Fatalf("report isapi: %d %s", rep.Code, rep.Body.String())
	}

	var st scanState
	res = w.do("GET", url, nil, w.as["adminA"])
	must(t, json.Unmarshal(res.Body.Bytes(), &st))
	if st.Status != "done" || st.DeviceName != "NVR-SD" || len(st.Channels) != 2 || st.Channels[0].MainID != 101 || st.Channels[1].MainID != 201 {
		t.Fatalf("unexpected completed ISAPI scan: %+v", st)
	}
}

func jsonContains(raw, needle string) bool {
	return len(needle) > 0 && len(raw) >= len(needle) && containsString(raw, needle)
}

func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestSubnetScanErrorReported(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d/scan", w.a)

	res := w.do("POST", url, map[string]any{"mode": "subnet", "subnet": "192.168.10.0/24"}, w.as["adminA"])
	if res.Code != 202 {
		t.Fatalf("start scan: %d %s", res.Code, res.Body.String())
	}
	rep := w.do("POST", "/api/edge/scan", map[string]any{
		"mode":   "subnet",
		"subnet": "192.168.10.0/24",
		"hosts":  []string{},
		"error":  "jaringan tidak terjangkau",
	}, w.key)
	if rep.Code != 204 {
		t.Fatalf("report subnet error: %d %s", rep.Code, rep.Body.String())
	}
	var st scanState
	res = w.do("GET", url, nil, w.as["adminA"])
	must(t, json.Unmarshal(res.Body.Bytes(), &st))
	if st.Status != "error" || st.Error != "jaringan tidak terjangkau" {
		t.Fatalf("expected error state, got %+v", st)
	}
}

func TestWorkspaceCameraSubnet(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d", w.a)

	// Invalid subnets rejected.
	for _, bad := range []string{"8.8.8.0/24", "192.168.1.0/23", "not-a-cidr"} {
		w.want(w.do("PATCH", url, map[string]any{"camera_subnet": bad}, w.as["super"]), 400, `{"error":"invalid_subnet"}`)
	}
	// Canonicalized subnet saved and returned to managers.
	w.want(w.do("PATCH", url, map[string]any{"camera_subnet": "192.168.30.5/24"}, w.as["super"]), 204, "")
	if got := w.list("/api/workspaces", "adminA", "camera_subnet"); !slices.Equal(got, []string{"192.168.30.0/24"}) {
		t.Fatalf("adminA camera_subnet = %v, want [192.168.30.0/24]", got)
	}
	// Clearing works.
	w.want(w.do("PATCH", url, map[string]any{"camera_subnet": ""}, w.as["super"]), 204, "")
	if got := w.list("/api/workspaces", "adminA", "camera_subnet"); len(got) != 0 {
		t.Fatalf("expected cleared camera_subnet, got %v", got)
	}
}

func TestDirectSubnetScanFallback(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d/scan", w.a)

	// Set WireGuard IP on workspace A with no online agent.
	w.want(w.do("PATCH", fmt.Sprintf("/api/workspaces/%d", w.a), map[string]any{"wireguard_ip": "10.10.0.11"}, w.as["super"]), 204, "")

	called := make(chan string, 1)
	w.srv.DirectScan = func(_ context.Context, subnet string) ([]string, []scanHostInfo, error) {
		called <- subnet
		return []string{"192.168.30.28"}, []scanHostInfo{{IP: "192.168.30.28", Hardware: "CS-C6N", MAC: "aa:bb:cc:dd:ee:ff"}}, nil
	}

	res := w.do("POST", url, map[string]any{"mode": "subnet", "subnet": "192.168.30.0/24"}, w.as["adminA"])
	if res.Code != 202 {
		t.Fatalf("start direct scan: %d %s", res.Code, res.Body.String())
	}
	select {
	case sub := <-called:
		if sub != "192.168.30.0/24" {
			t.Fatalf("direct scan subnet = %q, want 192.168.30.0/24", sub)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DirectScan was not called")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var st scanState
		res = w.do("GET", url, nil, w.as["adminA"])
		must(t, json.Unmarshal(res.Body.Bytes(), &st))
		if st.Status == "done" {
			if !slices.Equal(st.Hosts, []string{"192.168.30.28"}) || len(st.HostInfo) != 1 || st.HostInfo[0].Hardware != "CS-C6N" {
				t.Fatalf("unexpected direct scan result: %+v", st)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("direct scan did not complete in time")
}

func TestScanPreview(t *testing.T) {
	w := newWorld(t)
	url := fmt.Sprintf("/api/workspaces/%d/scan/preview", w.a)

	// Reject public/loopback IPs and missing password.
	w.want(w.do("POST", url, map[string]any{"ip": "8.8.8.8", "password": "ABC"}, w.as["adminA"]), 400, `{"error":"invalid_host"}`)
	w.want(w.do("POST", url, map[string]any{"ip": "127.0.0.1", "password": "ABC"}, w.as["adminA"]), 400, `{"error":"invalid_host"}`)
	w.want(w.do("POST", url, map[string]any{"ip": "192.168.110.202", "password": ""}, w.as["adminA"]), 400, `{"error":"invalid_credentials"}`)

	// Viewer forbidden.
	w.want(w.do("POST", url, map[string]any{"ip": "192.168.110.202", "password": "ABC"}, w.as["viewerA"]), 403, `{"error":"forbidden"}`)

	// Returns JPEG when PreviewFrame succeeds.
	fakeJPEG := []byte{0xff, 0xd8, 0xff, 0xd9}
	w.srv.PreviewFrame = func(_ context.Context, ip, user, pass string) ([]byte, error) {
		if ip != "192.168.110.202" || user != "admin" || pass != "ABCDEF" {
			t.Fatalf("unexpected args: ip=%s user=%s pass=%s", ip, user, pass)
		}
		return fakeJPEG, nil
	}
	res := w.do("POST", url, map[string]any{"ip": "192.168.110.202", "password": "ABCDEF"}, w.as["adminA"])
	if res.Code != 200 || res.Header().Get("Content-Type") != "image/jpeg" || string(res.Body.Bytes()) != string(fakeJPEG) {
		t.Fatalf("preview response: code=%d ct=%q len=%d", res.Code, res.Header().Get("Content-Type"), res.Body.Len())
	}
}

func TestRuijieEnrichment(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/service/api/oauth20/client/access_token":
			_, _ = rw.Write([]byte(`{"access_token":"tok123","expires_in":3600}`))
		case "/logbizagent/logbiz/api/sta/sta_users":
			if r.URL.Query().Get("access_token") != "tok123" {
				rw.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = rw.Write([]byte(`{"data":{"list":[
				{"ip":"192.168.110.202","mac":"F4-70-18-B7-B1-B8","alias":"Koridor SD","apName":"AP SD L2","hostName":"C6N_BK5450309_EZVIZ"},
				{"ip":"192.168.110.175","mac":"E0:BA:AD:13:60:34","alias":"Masjid Annida","apName":"Switch SD","hostName":"C6N-L10111188"}
			]}}`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	w.srv.Cfg.RuijieAPIURL = srv.URL
	w.srv.Cfg.RuijieAppID = "app1"
	w.srv.Cfg.RuijieSecret = "sec1"

	got := w.srv.enrichWithRuijie(context.Background(),
		[]string{"192.168.110.175", "192.168.110.202"},
		[]scanHostInfo{{IP: "192.168.110.202", Hardware: "CS-C6N-R220-1L3WFL", MAC: "f4:70:18:b7:b1:b8"}},
	)
	if len(got) != 2 {
		t.Fatalf("expected 2 enriched entries, got %+v", got)
	}
	if got[0].Alias != "Masjid Annida" || got[0].MAC != "e0:ba:ad:13:60:34" {
		t.Fatalf("unexpected entry 0: %+v", got[0])
	}
	if got[1].Alias != "Koridor SD" || got[1].APName != "AP SD L2" || got[1].Hardware != "CS-C6N-R220-1L3WFL" {
		t.Fatalf("unexpected entry 1: %+v", got[1])
	}
}
