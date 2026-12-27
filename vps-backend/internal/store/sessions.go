package store

import (
	"context"
	"time"
)

type Session struct {
	ID         int64
	Kind       string // web, mobile, atau tv
	DeviceName string
	LastUsedAt time.Time
}

func (s *Store) CreateSession(ctx context.Context, userID int64, hash [32]byte, kind, device string, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, kind, device_name, last_used_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, hash[:], kind, device, now.UTC(), expires.UTC())
	return err
}

// SessionUser mengembalikan sesi yang masih berlaku beserta pemiliknya.
func (s *Store) SessionUser(ctx context.Context, hash [32]byte, now time.Time) (u User, ses Session, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT u.id, u.name, u.email, u.password_hash, u.is_super_admin, s.id, s.kind, s.device_name, s.last_used_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ? AND s.expires_at > ? AND u.disabled_at IS NULL`, hash[:], now.UTC()).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.IsSuperAdmin, &ses.ID, &ses.Kind, &ses.DeviceName, &ses.LastUsedAt)
	return u, ses, notFound(err)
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
