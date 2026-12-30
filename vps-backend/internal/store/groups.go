package store

import (
	"context"
	"database/sql"
	"errors"
)

// ErrNoCamera berarti salah satu kamera yang dimasukkan ke kelompok tidak ada.
var ErrNoCamera = errors.New("no such camera")

// Group adalah daftar kamera dari gedung mana saja yang dibagikan sekaligus.
type Group struct {
	ID      int64
	Name    string
	Cameras []GroupCamera
}

type GroupCamera struct{ ID, WorkspaceID int64 }

// Groups memuat semua kelompok beserta isinya, urut nama.
func (s *Store) Groups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT g.id, g.name, c.id, c.workspace_id FROM camera_groups g
		 LEFT JOIN camera_group_members m ON m.group_id = g.id
		 LEFT JOIN cameras c ON c.id = m.camera_id
		 ORDER BY g.name, g.id, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		var g Group
		var camera, workspace sql.NullInt64
		if err := rows.Scan(&g.ID, &g.Name, &camera, &workspace); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != g.ID {
			out = append(out, g)
		}
		if camera.Valid {
			last := &out[len(out)-1]
			last.Cameras = append(last.Cameras, GroupCamera{camera.Int64, workspace.Int64})
		}
	}
	return out, rows.Err()
}

func (s *Store) GroupExists(ctx context.Context, id int64) error {
	var found int64
	return notFound(s.db.QueryRowContext(ctx, `SELECT id FROM camera_groups WHERE id = ?`, id).Scan(&found))
}

// GroupCameras memuat daftar anggota satu kelompok, atau ErrNotFound bila kelompok tidak ada.
func (s *Store) GroupCameras(ctx context.Context, id int64) ([]GroupCamera, error) {
	if err := s.GroupExists(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.workspace_id FROM camera_group_members m
		 JOIN cameras c ON c.id = m.camera_id
		 WHERE m.group_id = ?
		 ORDER BY c.id`, id)
	return collect(rows, err, func(r scanner) (c GroupCamera, err error) {
		err = r.Scan(&c.ID, &c.WorkspaceID)
		return c, err
	})
}

func (s *Store) CreateGroup(ctx context.Context, name string, cameras []int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO camera_groups (name) VALUES (?)`, name)
	if err != nil {
		return 0, duplicate(err)
	}
	id, err := res.LastInsertId()
	if err == nil {
		err = addMembers(ctx, tx, id, cameras)
	}
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// UpdateGroup mengganti nama dan isi kelompok; nil berarti tidak diubah.
func (s *Store) UpdateGroup(ctx context.Context, id int64, name *string, cameras []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Dikunci agar dua perubahan isi tidak saling menimpa separuh.
	var found int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM camera_groups WHERE id = ? FOR UPDATE`, id).Scan(&found); err != nil {
		return notFound(err)
	}
	if name != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE camera_groups SET name = ? WHERE id = ?`, *name, id); err != nil {
			return duplicate(err)
		}
	}
	if cameras != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM camera_group_members WHERE group_id = ?`, id); err != nil {
			return err
		}
		if err := addMembers(ctx, tx, id, cameras); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteGroup ikut menghapus isi dan izinnya; kameranya sendiri tidak tersentuh.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	return s.deleteOne(ctx, `DELETE FROM camera_groups WHERE id = ?`, id)
}

func addMembers(ctx context.Context, tx *sql.Tx, group int64, cameras []int64) error {
	for _, camera := range cameras {
		_, err := tx.ExecContext(ctx, `INSERT INTO camera_group_members (group_id, camera_id) VALUES (?, ?)`, group, camera)
		if err != nil {
			return mapMySQL(err, 1452, ErrNoCamera) // 1452: kunci asing tidak ditemukan
		}
	}
	return nil
}
