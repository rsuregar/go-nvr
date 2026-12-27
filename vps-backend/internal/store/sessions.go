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

// Sessions adalah perangkat seorang user yang sesinya masih berlaku.
func (s *Store) Sessions(ctx context.Context, userID int64, now time.Time) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, kind, device_name, last_used_at FROM sessions WHERE user_id = ? AND expires_at > ? ORDER BY id`,
		userID, now.UTC())
	return collect(rows, err, func(r scanner) (v Session, err error) {
		return v, r.Scan(&v.ID, &v.Kind, &v.DeviceName, &v.LastUsedAt)
	})
}

// DeleteUserSession hanya mengenai sesi milik user itu.
func (s *Store) DeleteUserSession(ctx context.Context, userID, sessionID int64) error {
	return s.deleteOne(ctx, `DELETE FROM sessions WHERE id = ? AND user_id = ?`, sessionID, userID)
}

// DeleteUserSessions memutus semua perangkat user, kecuali sesi keep (0 berarti tidak ada).
func (s *Store) DeleteUserSessions(ctx context.Context, userID, keep int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id <> ?`, userID, keep)
	return err
}
