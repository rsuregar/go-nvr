// Package storetest menyediakan database kosong untuk tiap tes.
package storetest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

// New membuat database baru berisi skema dan menghapusnya di akhir tes.
func New(t testing.TB) *store.Store {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Fatal("TEST_DB_DSN kosong: jalankan lewat testkit/testdb.sh")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MultiStatements = true

	name := "t_" + hex.EncodeToString(randomBytes(8))
	exec(t, cfg, "CREATE DATABASE "+name)
	t.Cleanup(func() { exec(t, cfg, "DROP DATABASE "+name) })

	_, self, _, _ := runtime.Caller(0)
	schema, err := os.ReadFile(filepath.Join(filepath.Dir(self), "../../../../database/schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	withDB := cfg.Clone()
	withDB.DBName = name
	exec(t, withDB, string(schema))

	withDB.MultiStatements = false
	s, err := store.Open(withDB.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func exec(t testing.TB, cfg *mysql.Config, query string) {
	t.Helper()
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), query); err != nil {
		t.Fatal(err)
	}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}
