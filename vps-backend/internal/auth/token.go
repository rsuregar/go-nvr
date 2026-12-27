package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// NewToken membuat token acak 32 byte. Hanya hash-nya yang boleh disimpan.
func NewToken() (string, [32]byte) {
	b := make([]byte, 32)
	rand.Read(b) // tidak pernah gagal sejak Go 1.24
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) [32]byte { return sha256.Sum256([]byte(token)) }
