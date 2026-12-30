// cctv-server adalah server pusat: API, database, dan penghubung ke Google Drive.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // zona waktu tersedia walau VPS tidak memasang tzdata

	"golang.org/x/term"

	"github.com/rsuregar/go-nvr/vps-backend/internal/alert"
	"github.com/rsuregar/go-nvr/vps-backend/internal/api"
	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
	"github.com/rsuregar/go-nvr/vps-backend/internal/retention"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

var commands = map[string]func(ctx context.Context, args []string) error{
	"serve":        serve,
	"create-admin": createAdmin,
	"invite":       invite,
	"drive-login":  driveLogin,
	"drive-check":  driveCheck,
	"alert-test":   alertTest,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "pakai: cctv-server <serve|create-admin|invite|drive-login|drive-check|alert-test> [opsi]")
		os.Exit(2)
	}
	if err := commands[os.Args[1]](ctx, os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "gagal:", err)
		os.Exit(1)
	}
}

func openStore() (config.Config, *store.Store, error) {
	cfg, err := config.Load()
	if err != nil {
		return cfg, nil, err
	}
	s, err := store.Open(cfg.DBDSN)
	return cfg, s, err
}

func serve(ctx context.Context, _ []string) error {
	cfg, s, err := openStore()
	if err != nil {
		return err
	}
	defer s.Close()
	var dc *drive.Client
	if cfg.DriveOff {
		slog.Warn("Google Drive dimatikan (DRIVE_OFF=1): rekaman tidak disimpan; STB menahannya di disk sendiri")
		dc = drive.Off()
	} else if cfg.DriveFakeURL != "" {
		slog.Warn("memakai Drive palsu", "url", cfg.DriveFakeURL)
		dc = drivetest.Client(cfg.DriveFakeURL)
	} else if dc, err = drive.NewClient(context.WithoutCancel(ctx), cfg.DriveClientFile, cfg.DriveTokenFile); err != nil {
		return err
	}
	if !cfg.DriveOff { // tidak ada isi Drive yang perlu dihapus
		go runRetention(ctx, &retention.Job{Store: s, Drive: dc, Days: cfg.RetentionDays, Now: time.Now})
	}
	if cfg.TelegramToken != "" {
		if _, err := s.Alerts(ctx); err != nil {
			return fmt.Errorf("tabel alerts tidak bisa dibaca (jalankan CREATE TABLE alerts di database/schema.sql): %w", err)
		}
		go runAlerts(ctx, &alert.Job{Store: s, Drive: dc, Send: alert.Telegram(cfg.TelegramAPI, cfg.TelegramToken, cfg.TelegramChatID), Now: time.Now})
	} else {
		slog.Warn("TELEGRAM_TOKEN belum diisi: tidak ada peringatan")
	}
	api.RemoveStaleClips("")
	apiSrv := &api.Server{Store: s, Drive: dc, Cfg: cfg, Now: time.Now, DirectScan: api.DirectSubnetScan}
	if cfg.DirectLive {
		go apiSrv.RunDirectLive(ctx)
	}
	handler := apiSrv.Handler()
	if cfg.WebDir != "" {
		handler = api.WithWeb(handler, cfg.WebDir)
	}

	// Tanpa WriteTimeout: satu video bisa ditonton berjam-jam.
	srv := &http.Server{Addr: cfg.ListenAddr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("server siap", "addr", cfg.ListenAddr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(stop); err != nil {
		return srv.Close()
	}
	return nil
}

// runRetention jalan saat mulai, lalu tiap jam, sampai server berhenti.
func runRetention(ctx context.Context, job *retention.Job) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		r, err := job.Run(ctx)
		if r.Expired+r.Early > 0 {
			slog.Info("rekaman lama dihapus", "kedaluwarsa", r.Expired, "lebih_awal_karena_drive_penuh", r.Early)
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("hapus otomatis gagal", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// runAlerts memeriksa tiap menit. Putaran pertama ditunda supaya STB sempat mengirim heartbeat:
// sesudah server mati, semua catatan tampak basi.
func runAlerts(ctx context.Context, job *alert.Job) {
	wait := time.NewTimer(3 * time.Minute)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		if err := job.Run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("peringatan gagal", "err", err)
		}
		wait.Reset(time.Minute)
	}
}

// alertTest mengirim satu pesan untuk memastikan token dan chat benar.
func alertTest(ctx context.Context, _ []string) error {
	cfg := config.Read()
	if cfg.TelegramToken == "" || cfg.TelegramChatID == "" {
		return errors.New("TELEGRAM_TOKEN dan TELEGRAM_CHAT_ID belum diisi")
	}
	err := alert.Telegram(cfg.TelegramAPI, cfg.TelegramToken, cfg.TelegramChatID)(ctx, "Tes peringatan NETRA berhasil.")
	if err == nil {
		fmt.Println("pesan terkirim")
	}
	return err
}

func createAdmin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ExitOnError)
	name := fs.String("name", "", "nama")
	email := fs.String("email", "", "email")
	fs.Parse(args)
	if *name == "" || *email == "" {
		return errors.New("--name dan --email wajib diisi")
	}
	pw, err := readPassword("Password (minimal 12 karakter): ")
	if err != nil {
		return err
	}
	again, err := readPassword("Ulangi password: ")
	if err != nil {
		return err
	}
	if pw != again {
		return errors.New("password tidak sama")
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	_, s, err := openStore()
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := s.CreateUser(ctx, store.User{Name: *name, Email: *email, PasswordHash: hash, IsSuperAdmin: true}); err != nil {
		return err
	}
	fmt.Println("Super Admin dibuat:", *email)
	return nil
}

func readPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return string(b), err
}

func driveLogin(ctx context.Context, _ []string) error {
	cfg := config.Read()
	if err := drive.Login(ctx, cfg.DriveClientFile, cfg.DriveTokenFile, os.Stdout); err != nil {
		return err
	}
	fmt.Println("Token tersimpan di", cfg.DriveTokenFile)
	return nil
}

func driveCheck(ctx context.Context, _ []string) error {
	cfg := config.Read()
	c, err := drive.NewClient(ctx, cfg.DriveClientFile, cfg.DriveTokenFile)
	if err != nil {
		return err
	}
	return drive.Check(ctx, c, http.DefaultClient, os.Stdout)
}
