package discover

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestParsePrivateIP(t *testing.T) {
	for _, good := range []string{"192.168.10.5", "10.0.0.1", "172.16.0.2"} {
		if _, err := ParsePrivateIP(good); err != nil {
			t.Errorf("ParsePrivateIP(%q) err: %v", good, err)
		}
	}
	for _, bad := range []string{"", "127.0.0.1", "169.254.169.254", "8.8.8.8", "172.32.0.1", "fd00::1", "not-an-ip"} {
		if _, err := ParsePrivateIP(bad); err == nil {
			t.Errorf("ParsePrivateIP(%q) expected error", bad)
		}
	}
}

func TestDigestChallengeAndResponse(t *testing.T) {
	h := `Digest realm="6a064ff450728d97bf3b0477", domain="/", qop="auth", nonce="abc123", opaque="799d5", algorithm="MD5", stale="FALSE"`
	ch := parseDigestChallenge(h)
	if ch == nil || ch.realm != "6a064ff450728d97bf3b0477" || ch.nonce != "abc123" || ch.opaque != "799d5" || ch.qop != "auth" {
		t.Fatalf("unexpected challenge: %+v", ch)
	}
	if parseDigestChallenge(`Basic realm="x"`) != nil {
		t.Fatal("Basic auth must be rejected")
	}
	if parseDigestChallenge(`Digest realm="r", nonce="n", algorithm="SHA-256"`) != nil {
		t.Fatal("non-MD5 algorithm must be rejected")
	}

	// RFC 2617 vector (via md5Hex formula check)
	ha1 := md5Hex("Mufasa:testrealm@host.com:Circle Of Life")
	ha2 := md5Hex("GET:/dir/index.html")
	got := md5Hex(ha1 + ":dcd98b7102dd2f0e8b11d0f600bfb0c093:00000001:0a4f113b:auth:" + ha2)
	if got != "6629fae49393a05397450978507c4ef1" {
		t.Fatalf("RFC 2617 vector mismatch: %s", got)
	}
}

func TestDiscoverISAPIWithMockDigestServer(t *testing.T) {
	const realm, nonce, user, pass = "hik", "n0nce", "admin", "s3cr3t"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Digest ") || !strings.Contains(auth, `username="`+user+`"`) {
			w.Header().Set("WWW-Authenticate", `Digest realm="`+realm+`", nonce="`+nonce+`", qop="auth", algorithm=MD5`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		switch r.URL.Path {
		case "/ISAPI/System/deviceInfo":
			_, _ = w.Write([]byte(`<DeviceInfo><deviceName>NVR-SD</deviceName></DeviceInfo>`))
		case "/ISAPI/Streaming/channels":
			_, _ = w.Write([]byte(`<StreamingChannelList>
				<StreamingChannel><id>101</id><channelName>101</channelName></StreamingChannel>
				<StreamingChannel><id>102</id><channelName>102</channelName></StreamingChannel>
				<StreamingChannel><id>201</id><channelName>Parkir</channelName></StreamingChannel>
			</StreamingChannelList>`))
		case "/ISAPI/ContentMgmt/InputProxy/channels":
			_, _ = w.Write([]byte(`<InputProxyChannelList>
				<InputProxyChannel><id>1</id><name>Gerbang Utama</name></InputProxyChannel>
				<InputProxyChannel><id>2</id><name>Parkir Belakang</name></InputProxyChannel>
			</InputProxyChannelList>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Exercise digestClient directly against loopback httptest server.
	_, portStr, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	port, _ := strconv.Atoi(portStr)
	dc := &digestClient{http: srv.Client(), base: srv.URL, user: user, pass: pass}
	status, body, err := dc.get(context.Background(), "/ISAPI/System/deviceInfo")
	if err != nil || status != 200 || !strings.Contains(string(body), "NVR-SD") {
		t.Fatalf("deviceInfo: status=%d err=%v body=%s", status, err, body)
	}
	chs := streamingChannels(context.Background(), dc)
	proxy := inputProxyChannels(context.Background(), dc)
	if len(chs) != 2 || chs[0].MainID != 101 || chs[0].SubID != 102 || chs[1].MainID != 201 {
		t.Fatalf("unexpected streaming channels: %+v", chs)
	}
	if len(proxy) != 2 || proxy[0].Name != "Gerbang Utama" {
		t.Fatalf("unexpected proxy channels: %+v", proxy)
	}
	// Public API rejects loopback.
	if _, err := DiscoverISAPI(context.Background(), "127.0.0.1", port, user, pass); err == nil {
		t.Fatal("expected DiscoverISAPI to reject loopback")
	}
}
