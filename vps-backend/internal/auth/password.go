// Package auth berisi password, token sesi, dan pembatas percobaan login.
package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPassword = 12
	maxPassword = 72 // batas bcrypt dalam byte
	bcryptCost  = 12
)

func HashPassword(pw string) (string, error) {
	if len(pw) < minPassword || len(pw) > maxPassword {
		return "", errors.New("password harus 12 sampai 72 byte")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	return string(h), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}
