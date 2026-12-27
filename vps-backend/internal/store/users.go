package store

import (
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

// ErrDuplicate berarti nilai yang harus unik sudah dipakai.
var ErrDuplicate = errors.New("duplicate")

// ErrInUse berarti baris masih dirujuk data lain.
var ErrInUse = errors.New("in use")

// ErrIPTaken berarti IP WireGuard itu sudah dipakai gedung lain.
var ErrIPTaken = errors.New("ip taken")

func duplicate(err error) error { return mapMySQL(err, 1062, ErrDuplicate) }

func inUse(err error) error { return mapMySQL(err, 1451, ErrInUse) }

func mapMySQL(err error, number uint16, to error) error {
	var m *mysql.MySQLError
	if errors.As(err, &m) && m.Number == number {
		return to
	}
	return err
}

type User struct {
	ID                        int64
	Name, Email, PasswordHash string
	IsSuperAdmin, Disabled    bool
}

func (s *Store) CreateUser(ctx context.Context, u User) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (name, email, password_hash, is_super_admin) VALUES (?, ?, ?, ?)`,
		u.Name, u.Email, u.PasswordHash, u.IsSuperAdmin)
	if err != nil {
		return 0, duplicate(err)
	}
	return res.LastInsertId()
}

const userCols = `SELECT id, name, email, password_hash, is_super_admin, disabled_at IS NOT NULL FROM users `

func scanUser(r scanner) (u User, err error) {
	err = r.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.IsSuperAdmin, &u.Disabled)
	return u, notFound(err)
}

// UserByEmail hanya mengembalikan user yang tidak dinonaktifkan.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, userCols+`WHERE email = ? AND disabled_at IS NULL`, email))
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, userCols+`WHERE id = ?`, id))
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, userCols+`ORDER BY name, id`)
	return collect(rows, err, scanUser)
}

// UpdateUser menyimpan semua kolom u. Waktu nonaktif pertama dipertahankan.
func (s *Store) UpdateUser(ctx context.Context, u User, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET name = ?, email = ?, password_hash = ?, is_super_admin = ?,
		 disabled_at = IF(?, COALESCE(disabled_at, ?), NULL) WHERE id = ?`,
		u.Name, u.Email, u.PasswordHash, u.IsSuperAdmin, u.Disabled, now.UTC(), u.ID)
	return duplicate(err)
}

// DeleteUser ikut menghapus sesi dan izinnya.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	return s.deleteOne(ctx, `DELETE FROM users WHERE id = ?`, id)
}
