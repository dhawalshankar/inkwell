package jobs

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"inkwell/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func put(t *testing.T, dir, rel string, mtime time.Time) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(full, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestSweepFiles(t *testing.T) {
	s := newStore(t)
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO teams (id, slug, name, logo_path) VALUES (1, 'a', 'A', 'uploads/teams/used.png'), (2, 'b', 'B', NULL);
			INSERT INTO players (id, slug, name, image_path) VALUES (1, 'kim', 'Kim', 'private/players/used.jpg'), (2, 'lou', 'Lou', NULL);
			INSERT INTO streamers (id, slug, name, photo_path, created_at) VALUES (1, 'sina', 'Sina', 'uploads/streamers/used.png', '2026-11-08T14:00:00Z')`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	fresh := now.Add(-10 * time.Minute)
	put(t, dir, "uploads/teams/used.png", old)
	put(t, dir, "private/players/used.jpg", old)
	put(t, dir, "uploads/teams/orphan.png", old)
	put(t, dir, "uploads/streamers/used.png", old)
	put(t, dir, "uploads/streamers/orphan.png", old)
	put(t, dir, "private/players/orphan.jpg", old)
	put(t, dir, "private/players/.upload-123", old)
	put(t, dir, "uploads/teams/fresh.png", fresh)
	put(t, dir, "private/players/fresh.jpg", fresh)
	put(t, dir, "cache/cards/abc.avif", old)
	put(t, dir, "inkwell.db-backup", old)

	removed, err := SweepFiles(context.Background(), s, dir, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(removed)
	want := []string{"private/players/.upload-123", "private/players/orphan.jpg", "uploads/streamers/orphan.png", "uploads/teams/orphan.png"}
	if !slices.Equal(removed, want) {
		t.Fatalf("removed = %v, want %v", removed, want)
	}
	for _, rel := range want {
		if exists(dir, rel) {
			t.Errorf("%s kept", rel)
		}
	}
	for _, rel := range []string{"uploads/teams/used.png", "private/players/used.jpg", "uploads/streamers/used.png", "uploads/teams/fresh.png",
		"private/players/fresh.jpg", "cache/cards/abc.avif", "inkwell.db-backup"} {
		if !exists(dir, rel) {
			t.Errorf("%s removed", rel)
		}
	}
}

func TestSweepFilesWithoutMediaDirs(t *testing.T) {
	removed, err := SweepFiles(context.Background(), newStore(t), t.TempDir(), time.Hour, time.Now())
	if err != nil || len(removed) != 0 {
		t.Fatalf("removed %v, %v", removed, err)
	}
}

func TestSweepFilesLeavesSymlinkedDirs(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	put(t, outside, "teams/orphan.png", time.Now().Add(-48*time.Hour))
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "teams"), filepath.Join(dir, "uploads", "teams")); err != nil {
		t.Skip(err)
	}
	if _, err := SweepFiles(context.Background(), newStore(t), dir, time.Hour, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !exists(outside, "teams/orphan.png") {
		t.Fatal("followed a symlink out of the data directory")
	}
}

func TestNextNight(t *testing.T) {
	loc := time.FixedZone("x", 3600)
	for _, c := range []struct{ now, want string }{
		{"2026-11-06T01:00:00", "2026-11-06T03:00:00"},
		{"2026-11-06T03:00:00", "2026-11-07T03:00:00"},
		{"2026-11-06T22:30:00", "2026-11-07T03:00:00"},
	} {
		now, _ := time.ParseInLocation("2006-01-02T15:04:05", c.now, loc)
		want, _ := time.ParseInLocation("2006-01-02T15:04:05", c.want, loc)
		if got := nextNight(now); !got.Equal(want) {
			t.Errorf("nextNight(%s) = %s, want %s", c.now, got, want)
		}
	}
}
