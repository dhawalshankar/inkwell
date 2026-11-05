package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestCopyToMakesAnOpenableCopy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, "test.db"))
	defer s.Close()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO seasons (id, name) VALUES (7, 'Saison 7')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "copy.db")
	if err := s.CopyTo(ctx, copyPath); err != nil {
		t.Fatal(err)
	}
	c := open(t, copyPath)
	defer c.Close()
	if err := c.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE seasons SET name = 'changed'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := s.db.QueryRow("SELECT name FROM seasons WHERE id = 7").Scan(&name); err != nil || name != "Saison 7" {
		t.Fatalf("original season = %q (%v) after writing the copy", name, err)
	}
	if err := c.db.QueryRow("SELECT name FROM seasons WHERE id = 7").Scan(&name); err != nil || name != "changed" {
		t.Fatalf("copied season = %q (%v)", name, err)
	}
	if err := s.CopyTo(ctx, copyPath); err == nil {
		t.Fatal("CopyTo over an existing file succeeded")
	}
}
