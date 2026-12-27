package store

import (
	"context"
	"time"
)

func (s *Store) CreateSession(ctx context.Context, userID int64, hash [32]byte, kind string, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, kind, last_used_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		userID, hash[:], kind, now.UTC(), expires.UTC())
	return err
}

// SessionUser mengembalikan pemilik sesi yang masih berlaku dan kapan sesi terakhir dipakai.
func (s *Store) SessionUser(ctx context.Context, hash [32]byte, now time.Time) (u User, lastUsed time.Time, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT u.id, u.name, u.email, u.password_hash, u.is_super_admin, s.last_used_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ? AND s.expires_at > ? AND u.disabled_at IS NULL`, hash[:], now.UTC()).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.IsSuperAdmin, &lastUsed)
	return u, lastUsed, notFound(err)
}

func (s *Store) TouchSession(ctx context.Context, hash [32]byte, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET last_used_at = ?, expires_at = ? WHERE token_hash = ?`, now.UTC(), expires.UTC(), hash[:])
	return err
}

func (s *Store) DeleteSession(ctx context.Context, hash [32]byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash[:])
	return err
}
