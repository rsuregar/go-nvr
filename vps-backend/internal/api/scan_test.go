package api

import (
	"encoding/json"
	"fmt"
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

	// Edge reports hosts; out-of-subnet and duplicate IPs are dropped and sorted.
	res = w.do("POST", "/api/edge/scan", map[string]any{
		"subnet": "192.168.10.0/24",
		"hosts":  []string{"192.168.10.30", "192.168.10.20", "192.168.10.20", "10.0.0.1", "127.0.0.1"},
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
