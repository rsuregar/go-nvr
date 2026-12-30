package discover

import (
	"context"
	"testing"
	"time"
)

func TestParseWSDiscoveryScopes(t *testing.T) {
	sample := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<env:Envelope xmlns:env="http://www.w3.org/2003/05/soap-envelope" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery">
  <env:Body>
    <d:ProbeMatches>
      <d:ProbeMatch>
        <d:Scopes>onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/MAC/F4:70:18:B7:B1:B8 onvif://www.onvif.org/hardware/CS-C6N-R220-1L3WFL onvif://www.onvif.org/name/EZVIZ%20Parkir</d:Scopes>
      </d:ProbeMatch>
    </d:ProbeMatches>
  </env:Body>
</env:Envelope>`)
	name, hw, mac := ParseWSDiscoveryScopes(sample)
	if name != "EZVIZ Parkir" || hw != "CS-C6N-R220-1L3WFL" || mac != "f4:70:18:b7:b1:b8" {
		t.Fatalf("got (%q, %q, %q)", name, hw, mac)
	}
}

func TestParseWSDiscoveryScopesEmpty(t *testing.T) {
	name, hw, mac := ParseWSDiscoveryScopes([]byte(`<invalid`))
	if name != "" || hw != "" || mac != "" {
		t.Fatalf("expected empty metadata, got (%q, %q, %q)", name, hw, mac)
	}
}

func TestProbeWSInfoRejectsPublicIP(t *testing.T) {
	got := ProbeWSInfo(context.Background(), "8.8.8.8", 100*time.Millisecond)
	if got.IP != "8.8.8.8" || got.Name != "" || got.Hardware != "" || got.MAC != "" {
		t.Fatalf("unexpected metadata for public IP: %+v", got)
	}
}
