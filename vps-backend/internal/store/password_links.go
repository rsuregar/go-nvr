package store

import (
	"context"
	"time"
)

// SetPasswordLink menyimpan link "buat kata sandi" milik user; link sebelumnya hangus.
func (s *Store) SetPasswordLink(ctx context.Context, userID int64, hash [32]byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO password_links (user_id, token_hash, expires_at) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE token_hash = VALUES(token_hash), expires_at = VALUES(expires_at)`,
		userID, hash[:], expires.UTC())
	return err
}

// DeletePasswordLink menghanguskan link user yang belum dipakai, bila ada.
func (s *Store) DeletePasswordLink(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM password_links WHERE user_id = ?`, userID)
	return err
}

// Link hanya berlaku selama belum kedaluwarsa dan akunnya aktif.
const validLink = `SELECT l.user_id FROM password_links l JOIN users u ON u.id = l.user_id
	WHERE l.token_hash = ? AND l.expires_at > ? AND u.disabled_at IS NULL`

// PasswordLinkUser mengembalikan pemilik link yang masih berlaku, atau ErrNotFound.
func (s *Store) PasswordLinkUser(ctx context.Context, hash [32]byte, now time.Time) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, validLink, hash[:], now.UTC()).Scan(&id)
	return id, notFound(err)
}

// UsePasswordLink memasang kata sandi baru, menghanguskan link, dan memutus semua perangkat user.
func (s *Store) UsePasswordLink(ctx context.Context, hash [32]byte, now time.Time, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	// FOR UPDATE: dua pemakaian bersamaan tidak boleh sama-sama berhasil.
	if err := tx.QueryRowContext(ctx, validLink+` FOR UPDATE`, hash[:], now.UTC()).Scan(&id); err != nil {
		return notFound(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM password_links WHERE user_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
