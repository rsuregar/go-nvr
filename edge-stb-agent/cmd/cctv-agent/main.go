// cctv-agent berjalan di STB: merekam kamera gedung, merapikan, lalu mengunggah.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/clock"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/config"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/discover"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/disk"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/server"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/status"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/uploader"
)

const (
	configEvery    = time.Minute
	heartbeatEvery = time.Minute
	configRetry    = 5 * time.Second // sampai config pertama didapat
	liveEvery      = 2 * time.Second // seberapa cepat kamera menyala saat mulai ditonton
	scanEvery      = 5 * time.Second // seberapa cepat permintaan pindai diambil
	scanTimeout    = 800 * time.Millisecond
	finalizeEvery  = 5 * time.Second
	uploadEvery    = 15 * time.Second
	uploadMaxWait  = 5 * time.Minute

	minFreePercent = 10
	clockWait      = 2 * time.Minute
)

func main() {
	path := flag.String("config", "/etc/cctv-agent/config.json", "berkas pengaturan")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if flag.Arg(0) == "probe" {
		err = probe(ctx, *path, flag.Arg(1))
	} else {
		err = run(ctx, *path)
	}
	if err != nil {
		slog.Error("agen berhenti", "err", err)
		os.Exit(1)
	}
}

// probe memeriksa satu alamat kamera, dipakai saat memasang STB.
func probe(ctx context.Context, configPath, url string) error {
	if url == "" {
		return errors.New("pakai: cctv-agent probe rtsp://admin:KODE@ip:554/ch1/main")
	}
	ffprobe := "ffprobe"
	if cfg, err := config.Load(configPath); err == nil {
		ffprobe = cfg.FFprobe
	}
	found, codec, err := recorder.Resolve(ctx, ffprobe, url, strings.Contains(url, "sub"))
	if err != nil {
		return err
	}
	fmt.Printf("alamat: %s\ncodec:  %s\n", recorder.Redact(found), codec)
	return nil
}

func run(ctx context.Context, configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if err := recorder.CheckFFmpeg(ctx, cfg.FFmpeg); err != nil {
		return err
	}
	unlock, err := lock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer unlock()

	api := server.New(cfg.ServerURL, cfg.EdgeKey)
	options := recorder.Options{FFmpeg: cfg.FFmpeg, RecDir: filepath.Join(cfg.DataDir, "rec"),
		SegmentSeconds: cfg.SegmentSeconds, Log: slog.Default()}
	outbox, bad := filepath.Join(cfg.DataDir, "outbox"), filepath.Join(cfg.DataDir, "rusak")
	dropped := filepath.Join(cfg.DataDir, "dibuang")
	collector := &status.Collector{RecDir: options.RecDir, Outbox: outbox, Bad: bad, CountFile: dropped}
	options.OnError, options.OnCodec, options.FFprobe = collector.OnError, collector.OnCodec, cfg.FFprobe
	options.LiveTag = "cctv-live:" + filepath.Clean(cfg.DataDir) + "/"
	if n, err := recorder.KillOrphans(ctx, cfg.FFmpeg, options.RecDir, options.LiveTag); err != nil {
		slog.Warn("FFmpeg sisa tidak bisa diperiksa", "err", err)
	} else if n > 0 {
		slog.Warn("FFmpeg sisa agen sebelumnya dimatikan", "jumlah", n)
	}
	finalizer := &finalize.Finalizer{FFmpeg: cfg.FFmpeg, FFprobe: cfg.FFprobe, RecDir: options.RecDir,
		OutboxDir: outbox, BadDir: bad}
	var unsynced atomic.Bool
	sup := newSupervisor(func(ctx context.Context, cam recorder.Camera, onRun func(string, bool)) {
		recorder.Run(ctx, cam, options, markRuns(&unsynced, finalizer.MarkUnsynced, onRun))
	})
	collector.IsActive, finalizer.IsActive = sup.isActive, sup.isActive
	up := &uploader.Uploader{API: api, HTTP: uploader.NewHTTPClient(), OutboxDir: outbox}

	var wg sync.WaitGroup
	// Jam salah membuat rekaman salah tanggal: tunggu NTP sebentar, lalu tetap merekam dengan tanda.
	var watcher *clock.Watcher
	if !clock.Wait(ctx, clock.Synced, clockWait, time.Second) && ctx.Err() == nil {
		slog.Warn("jam belum tersinkron, rekaman diberi tanda")
		watcher = clock.New()
		watcher.Check() // catat jam lama
		unsynced.Store(true)
	}
	var cameras atomic.Pointer[[]recorder.Camera] // config terakhir, untuk siaran live
	cache := filepath.Join(cfg.DataDir, "cameras.json")
	wg.Go(func() {
		defer sup.stop()
		apply := func(cams []recorder.Camera) {
			sup.apply(ctx, cams)
			collector.SetCameras(cams)
			cameras.Store(&cams)
		}
		if cams, err := loadCameras(cache); err != nil {
			slog.Warn("config tersimpan tidak terbaca", "err", err)
		} else if len(cams) > 0 {
			apply(cams) // rekam dulu, tanpa menunggu server
		}
		fetched := false
		every(ctx, func() time.Duration {
			if err := syncConfig(ctx, api.Config, cache, apply); err != nil {
				slog.Warn("config belum bisa diambil, perekam yang ada tetap jalan", "err", err)
				if !fetched {
					return configRetry
				}
				return configEvery
			}
			fetched = true
			return configEvery
		})
	})
	// Siaran live terpisah dari rekaman: hanya kamera yang sedang ditonton, galatnya tidak mengganggu rekaman.
	live := newSupervisor(func(ctx context.Context, cam recorder.Camera, _ func(string, bool)) {
		recorder.RunLive(ctx, cam, options)
	})
	// Alamat lokal untuk siaran lewat HTTPS; tidak dipakai bila server memakai WireGuard.
	if _, err := api.Tunnel.Listen(ctx); err != nil {
		return err
	}
	wg.Go(func() {
		defer live.stop()
		every(ctx, func() time.Duration {
			cams := cameras.Load()
			if cams == nil || !slices.ContainsFunc(*cams, func(c recorder.Camera) bool { return c.LiveURL != "" }) {
				live.apply(ctx, nil)
				return liveEvery
			}
			// Bila server tidak menjawab, siaran yang ada dibiarkan; rekaman sudah melaporkan server mati.
			if ids, err := api.Live(ctx); err == nil {
				on := watched(*cams, ids)
				for i := range on {
					on[i].LiveURL = api.Tunnel.Resolve(on[i].LiveURL)
				}
				live.apply(ctx, on)
			}
			return liveEvery
		})
	})
	wg.Go(func() {
		every(ctx, func() time.Duration {
			if err := api.Heartbeat(ctx, collector.Report()); err != nil && ctx.Err() == nil {
				slog.Warn("heartbeat tidak sampai", "err", err)
			}
			return heartbeatEvery
		})
	})
	wg.Go(func() {
		every(ctx, func() time.Duration {
			job, err := api.ScanTask(ctx)
			if err != nil || job.Mode == "" {
				return scanEvery
			}
			scanCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if job.Mode == "isapi" {
				res, err := discover.DiscoverISAPI(scanCtx, job.Host, job.Port, job.User, job.Password)
				if ctx.Err() != nil {
					return scanEvery
				}
				scanErr := ""
				if err != nil {
					scanErr = err.Error()
					slog.Warn("pindai ISAPI gagal", "host", job.Host, "err", scanErr)
				}
				if err := api.ReportISAPI(ctx, job.Host, res, scanErr); err != nil && ctx.Err() == nil {
					slog.Warn("hasil ISAPI tidak sampai", "err", err)
				}
				return scanEvery
			}
			hosts, info, err := discover.ScanInfo(scanCtx, job.Subnet, discover.DefaultPort, scanTimeout)
			if ctx.Err() != nil {
				return scanEvery
			}
			scanErr := ""
			if err != nil {
				scanErr = err.Error()
				slog.Warn("pindai kamera gagal", "subnet", job.Subnet, "err", scanErr)
			}
			if err := api.ReportScan(ctx, job.Subnet, hosts, info, scanErr); err != nil && ctx.Err() == nil {
				slog.Warn("hasil pindai tidak sampai", "err", err)
			}
			return scanEvery
		})
	})
	trimmer := &disk.Trimmer{Outbox: outbox, Bad: bad, CountFile: dropped,
		Low: disk.Low(cfg.DataDir, minFreePercent)}
	wg.Go(func() {
		every(ctx, func() time.Duration {
			// Sebelum merapikan: remux perlu ruang.
			if n, err := trimmer.Run(); err != nil {
				slog.Error("disk hampir penuh dan tidak bisa dikosongkan", "err", err)
			} else if n > 0 {
				slog.Error("disk hampir penuh: potongan tertua dibuang", "jumlah", n)
			}
			if watcher != nil {
				if jump, ok := watcher.Check(); ok {
					watcher = nil
					unsynced.Store(false) // sebelum Correct: folder yang dimulai sekarang memakai jam baru
					slog.Info("jam tersinkron", "geser", jump.Step)
					if err := finalizer.Correct(jump); err != nil {
						slog.Error("sebagian waktu rekaman tidak bisa dikoreksi", "err", err)
					}
				}
			}
			if _, _, err := finalizer.ScanOnce(ctx); err != nil && ctx.Err() == nil {
				slog.Error("merapikan gagal", "err", err)
			}
			return finalizeEvery
		})
	})
	wg.Go(func() {
		wait := uploadEvery
		every(ctx, func() time.Duration {
			n, err := up.ScanOnce(ctx)
			if n > 0 {
				slog.Info("terunggah", "segmen", n)
			}
			if err != nil && ctx.Err() == nil {
				slog.Warn("unggah tertunda", "err", err)
				wait = min(wait*2, uploadMaxWait)
			} else {
				wait = uploadEvery
			}
			return wait
		})
	})
	slog.Info("agen jalan", "data", cfg.DataDir)
	wg.Wait()
	return nil
}

// markRuns menandai folder rekaman yang dimulai saat jam belum tersinkron, sebelum FFmpeg menulis.
func markRuns(unsynced *atomic.Bool, mark func(string) error, next func(string, bool)) func(string, bool) {
	return func(dir string, active bool) {
		if active && unsynced.Load() {
			if err := mark(dir); err != nil {
				slog.Error("rekaman tidak bisa ditandai jam tidak pasti", "err", err)
			}
		}
		next(dir, active)
	}
}

// every menjalankan fn sekarang, lalu lagi setelah jeda yang dikembalikannya.
func every(ctx context.Context, fn func() time.Duration) {
	for ctx.Err() == nil {
		wait := fn()
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// lock mencegah dua agen memakai folder data yang sama.
func lock(dataDir string) (func(), error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dataDir, "agent.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("agen lain sudah memakai %s", dataDir)
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
