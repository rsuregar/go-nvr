package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/api"
	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const linkLife = 24 * time.Hour

func invite(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("invite", flag.ExitOnError)
	name := fs.String("name", "", "nama (hanya untuk akun baru)")
	email := fs.String("email", "", "email")
	base := fs.String("url", os.Getenv("PUBLIC_URL"), "alamat web, mis. https://netra.alakhyar.sch.id")
	fs.Parse(args)
	_, s, err := openStore()
	if err != nil {
		return err
	}
	defer s.Close()
	link, err := inviteLink(ctx, s, *name, *email, *base, time.Now())
	if err != nil {
		return err
	}
	fmt.Println("Buka link ini untuk membuat kata sandi (sekali pakai, berlaku 24 jam):")
	fmt.Println(link)
	return nil
}

// inviteLink membuat link "buat kata sandi". Akun yang belum ada dibuat sebagai Super Admin,
// tanpa kata sandi; akun yang sudah ada tidak diubah.
func inviteLink(ctx context.Context, s *store.Store, name, email, base string, now time.Time) (string, error) {
	base = strings.TrimRight(base, "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", errors.New("alamat web kosong atau salah: isi --url atau PUBLIC_URL")
	}
	var u store.User
	if kind := api.UserFields(&u, nil, &email); kind != "" {
		return "", errors.New("email tidak sah")
	}
	found, err := s.UserByEmail(ctx, u.Email)
	switch {
	case err == nil:
		u.ID = found.ID
	case errors.Is(err, store.ErrNotFound):
		if kind := api.UserFields(&u, &name, nil); kind != "" {
			return "", errors.New("--name wajib diisi untuk akun baru")
		}
		u.PasswordHash, u.IsSuperAdmin = "!", true // "!" bukan hash bcrypt: tidak cocok dengan sandi apa pun
		if u.ID, err = s.CreateUser(ctx, u); err != nil {
			return "", fmt.Errorf("buat akun (email ini mungkin dipakai akun nonaktif): %w", err)
		}
	default:
		return "", err
	}
	token, hash := auth.NewToken()
	if err := s.SetPasswordLink(ctx, u.ID, hash, now.Add(linkLife)); err != nil {
		return "", err
	}
	return base + "/#sandi=" + token, nil
}
