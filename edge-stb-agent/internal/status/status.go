// Package status mengumpulkan keadaan STB untuk dilaporkan ke server.
package status

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/disk"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
)

// Segmen yang berubah dalam rentang ini berarti kamera sedang merekam.
const fresh = 30 * time.Second

type Report struct {
	LocalIPs    []string `json:"local_ips"`
	WireGuardIP string   `json:"wireguard_ip"`
	DiskFree    uint64   `json:"disk_free"`
	DiskTotal   uint64   `json:"disk_total"`
	Queue       int      `json:"queue"`
	Dropped     int      `json:"dropped"`
	Bad         int      `json:"bad"`
	Cameras     []Camera `json:"cameras"`
}

type Camera struct {
	ID        int64  `json:"id"`
	Recording bool   `json:"recording"`
	MainCodec string `json:"main_codec"`
	SubCodec  string `json:"sub_codec"`
	LastError string `json:"last_error"`
}

type Collector struct {
	RecDir, Outbox, Bad, CountFile string
	IsActive                       func(runDir string) bool

	mu     sync.Mutex
	ids    []int64
	codecs map[int64][2]string
	errs   map[int64]string
}

func (c *Collector) SetCameras(cams []recorder.Camera) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids = c.ids[:0]
	for _, v := range cams {
		c.ids = append(c.ids, v.ID)
	}
}

func (c *Collector) OnCodec(cameraID int64, main, sub string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.codecs == nil {
		c.codecs = map[int64][2]string{}
	}
	c.codecs[cameraID] = [2]string{main, sub}
}

func (c *Collector) OnError(cameraID int64, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.errs == nil {
		c.errs = map[int64]string{}
	}
	c.errs[cameraID] = recorder.Redact(message)
}

func (c *Collector) Report() Report {
	r := Report{LocalIPs: []string{}, Cameras: []Camera{}}
	r.LocalIPs, r.WireGuardIP = addresses()
	r.DiskFree, r.DiskTotal, _ = disk.Usage(filepath.Dir(c.Outbox))
	notes, _ := filepath.Glob(filepath.Join(c.Outbox, "*.json"))
	r.Queue = len(notes)
	bad, _ := os.ReadDir(c.Bad)
	r.Bad = len(bad)
	r.Dropped = disk.Dropped(c.CountFile)

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range c.ids {
		cam := Camera{ID: id, Recording: c.recording(id), MainCodec: c.codecs[id][0], SubCodec: c.codecs[id][1]}
		if cam.Recording {
			delete(c.errs, id) // pesan lama tidak berlaku lagi
		}
		cam.LastError = c.errs[id]
		r.Cameras = append(r.Cameras, cam)
	}
	return r
}

func (c *Collector) recording(id int64) bool {
	runs, _ := filepath.Glob(filepath.Join(c.RecDir, strconv.FormatInt(id, 10), "*"))
	for _, run := range runs {
		if !c.IsActive(run) {
			continue
		}
		segments, _ := filepath.Glob(filepath.Join(run, "*.mp4"))
		for _, s := range segments {
			if info, err := os.Stat(s); err == nil && info.Size() > 0 && time.Since(info.ModTime()) < fresh {
				return true
			}
		}
	}
	return false
}

// addresses memisahkan alamat IPv4 jaringan gedung dari alamat WireGuard (antarmuka wg*).
func addresses() (local []string, wireguard string) {
	local = []string{}
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ip, ok := a.(*net.IPNet)
			if !ok || ip.IP.To4() == nil || ip.IP.IsLinkLocalUnicast() {
				continue
			}
			if strings.HasPrefix(i.Name, "wg") {
				wireguard = ip.IP.String()
			} else {
				local = append(local, ip.IP.String())
			}
		}
	}
	return local, wireguard
}
