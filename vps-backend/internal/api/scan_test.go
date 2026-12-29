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
