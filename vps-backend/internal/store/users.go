package store

import "context"

type User struct {
	ID                        int64
	Name, Email, PasswordHash string
	IsSuperAdmin              bool
}

func (s *Store) CreateUser(ctx context.Context, u User) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (name, email, password_hash, is_super_admin) VALUES (?, ?, ?, ?)`,
		u.Name, u.Email, u.PasswordHash, u.IsSuperAdmin)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UserByEmail hanya mengembalikan user yang tidak dinonaktifkan.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, email, password_hash, is_super_admin FROM users WHERE email = ? AND disabled_at IS NULL`, email).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.IsSuperAdmin)
	return u, notFound(err)
}
