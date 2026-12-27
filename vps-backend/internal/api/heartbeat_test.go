package api

import (
	"net/http"
	"testing"
)

func beat(cam int64, extra map[string]any) map[string]any {
	c := map[string]any{"id": cam, "recording": true, "main_codec": "h265", "sub_codec": "h264", "last_error": ""}
	for k, v := range extra {
		c[k] = v
	}
	return map[string]any{"local_ips": []string{"192.168.1.5"}, "wireguard_ip": "10.8.0.2", "disk_free": 5,
		"disk_total": 10, "queue": 2, "dropped": 1, "bad": 0, "cameras": []any{c}}
}

func TestHeartbeatStores(t *testing.T) {
	e := newEdgeEnv(t)
	res := e.do("POST", "/api/edge/heartbeat", beat(e.cam, nil), e.key)
	if res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	n, err := e.srv.Store.Node(ctx, 1)
	must(t, err)
	if !n.LastSeenAt.Equal(e.now) || n.Data.Queue != 2 || n.Data.Dropped != 1 || n.Data.WireGuardIP != "10.8.0.2" {
		t.Fatalf("%+v", n)
	}
	st, err := e.srv.Store.CameraStatus(ctx, e.cam)
	must(t, err)
	if st.MainCodec != "h265" || st.SubCodec != "h264" || !st.LastRecordingAt.Equal(e.now) || st.LastError != "" {
		t.Fatalf("%+v", st)
	}
	// Kamera berhenti: waktu rekam terakhir dan codec yang sudah diketahui tidak hilang.
	seen := e.now
	e.now = e.now.Add(60e9)
	e.do("POST", "/api/edge/heartbeat", beat(e.cam, map[string]any{"recording": false, "main_codec": "",
		"sub_codec": "", "last_error": "rtsp://admin:KODE@10.0.0.2/x: 401"}), e.key)
	st, err = e.srv.Store.CameraStatus(ctx, e.cam)
	must(t, err)
	if st.MainCodec != "h265" || !st.LastRecordingAt.Equal(seen) {
		t.Fatalf("%+v", st)
	}
	if st.LastError != "rtsp://***@10.0.0.2/x: 401" {
		t.Fatalf("kode kamera tidak boleh tersimpan: %q", st.LastError)
	}
}

func TestHeartbeatOtherWorkspaceIgnored(t *testing.T) {
	e := newEdgeEnv(t)
	res := e.do("POST", "/api/edge/heartbeat", beat(e.otherCam, nil), e.key)
	if res.Code != http.StatusOK {
		t.Fatalf("%d", res.Code)
	}
	st, err := e.srv.Store.CameraStatus(ctx, e.otherCam)
	must(t, err)
	if st.MainCodec != "" || !st.LastRecordingAt.IsZero() {
		t.Fatalf("%+v", st)
	}
}

func TestHeartbeatAuth(t *testing.T) {
	e := newEdgeEnv(t)
	if res := e.do("POST", "/api/edge/heartbeat", beat(e.cam, nil)); res.Code != http.StatusUnauthorized {
		t.Fatalf("%d", res.Code)
	}
}
