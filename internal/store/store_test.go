package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMigrateIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for range 2 {
		open(t, path).Close()
	}
}

func TestMigrateRefusesNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := open(t, path)
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("opened a database with more migrations than this build knows")
	}
}

func TestWriteBumpsDataVersionOnlyOnCommit(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	version := func() int64 {
		t.Helper()
		v, err := s.DataVersion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	before := version()
	err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO teams (slug, name) VALUES ('crows', 'Ink Crows')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := version(); got != before+1 {
		t.Fatalf("data_version after write = %d, want %d", got, before+1)
	}

	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO teams (slug, name) VALUES ('crows', 'Duplicate')")
		return err
	})
	if err == nil {
		t.Fatal("duplicate slug was accepted")
	}
	if got := version(); got != before+1 {
		t.Fatalf("data_version after failed write = %d, want %d", got, before+1)
	}
}
