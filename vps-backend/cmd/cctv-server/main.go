// cctv-server adalah server pusat: API, database, dan penghubung ke Google Drive.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

var commands = map[string]func(ctx context.Context, args []string) error{
	"create-admin": createAdmin,
	"drive-login":  driveLogin,
	"drive-check":  driveCheck,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "pakai: cctv-server <create-admin|drive-login|drive-check> [opsi]")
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
