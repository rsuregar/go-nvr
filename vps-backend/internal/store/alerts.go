package store

import (
	"context"
	"time"
)

// AlertKey menunjuk satu keadaan yang sudah diberitahukan.
type AlertKey struct {
	Kind    string
	Subject int64 // id gedung atau kamera; 0 untuk Drive
}

type Alert struct {
	Value int64
	At    time.Time
}

func (s *Store) Alerts(ctx context.Context) (map[AlertKey]Alert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, subject, value, at FROM alerts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[AlertKey]Alert{}
	for rows.Next() {
		var k AlertKey
		var a Alert
		if err := rows.Scan(&k.Kind, &k.Subject, &a.Value, &a.At); err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, rows.Err()
}

func (s *Store) SetAlert(ctx context.Context, k AlertKey, value int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO alerts (kind, subject, value, at) VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE value = VALUES(value), at = VALUES(at)`,
		k.Kind, k.Subject, value, at.UTC())
	return err
}

func (s *Store) DeleteAlert(ctx context.Context, k AlertKey) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM alerts WHERE kind = ? AND subject = ?`, k.Kind, k.Subject)
	return err
}
