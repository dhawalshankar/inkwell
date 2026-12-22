package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func demoLeague(teams ...string) func(context.Context, *Store) error {
	return func(ctx context.Context, next *Store) error {
		files := demoFS(map[string]string{"001_league.sql": `INSERT INTO accounts (email, name) VALUES ('new@example.org', 'Neu'), ('kept@example.org', 'Bleibt')`})
		if _, err := next.SeedDemo(ctx, files); err != nil {
			return err
		}
		return next.Write(ctx, func(tx *sql.Tx) error {
			for _, slug := range teams {
				if _, err := tx.ExecContext(ctx, "INSERT INTO teams (slug, name) VALUES (?1, ?1)", slug); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

func slugs(t *testing.T, s *Store) (out []string) {
	t.Helper()
	teams, err := s.Teams(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range teams {
		out = append(out, tm.Team.Slug)
	}
	return out
}

func TestReplaceDemo(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, "test.db"))
	defer s.Close()
	if err := s.ReplaceDemo(ctx, demoLeague("a")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO settings (key, value, updated_at) VALUES ('discord', '{}', '2026-12-01T00:00:00Z')`)
	mustExec(t, s, `INSERT INTO accounts (id, email, name) VALUES (90, 'gone@example.org', 'Weg')`)
	mustExec(t, s, `INSERT INTO sessions (token_hash, account_id, created_at, last_seen_at, expires_at)
		SELECT x'01', id, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', '2027-12-01T00:00:00Z' FROM accounts WHERE email = 'kept@example.org'`)
	mustExec(t, s, `INSERT INTO sessions (token_hash, account_id, created_at, last_seen_at, expires_at)
		VALUES (x'02', 90, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', '2027-12-01T00:00:00Z')`)
	run, err := s.StartJobRun(ctx, "demo-reset", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.DataVersion(ctx)

	// A reader that began before the swap doesn't stop it.
	rows, err := s.db.Query("SELECT slug FROM teams")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no team")
	}
	if err := s.ReplaceDemo(ctx, demoLeague("b", "c")); err != nil {
		t.Fatal(err)
	}
	var old string
	if err := rows.Scan(&old); err != nil || old != "a" || rows.Next() || rows.Err() != nil {
		t.Errorf("the reader saw %q, %v, %v", old, err, rows.Err())
	}
	rows.Close()
	if got := slugs(t, s); len(got) != 2 || got[0] != "b" {
		t.Errorf("teams = %v", got)
	}
	if after, _ := s.DataVersion(ctx); after <= before {
		t.Errorf("data_version went from %d to %d", before, after)
	}
	var sessions, settings int
	var email string
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM sessions), (SELECT count(*) FROM settings),
		(SELECT a.email FROM sessions se JOIN accounts a ON a.id = se.account_id)`).Scan(&sessions, &settings, &email); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || email != "kept@example.org" || settings != 1 {
		t.Errorf("%d sessions (%s), %d settings", sessions, email, settings)
	}
	if last, err := s.LastJobRuns(ctx); err != nil || last["demo-reset"].ID != run {
		t.Errorf("job runs = %+v, %v", last, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "demo-build-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	// The connection pool writes to the new database.
	mustExec(t, s, "INSERT INTO teams (slug, name) VALUES ('d', 'D')")
}

func TestReplaceDemoKeepsWhatItHasOnFailure(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	if err := s.ReplaceDemo(ctx, demoLeague("a")); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	if err := s.ReplaceDemo(ctx, func(context.Context, *Store) error { return broken }); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
	if err := s.ReplaceDemo(ctx, func(context.Context, *Store) error { return nil }); !errors.Is(err, ErrNotDemo) {
		t.Errorf("a replacement without the marker: %v", err)
	}
	if got := slugs(t, s); len(got) != 1 || got[0] != "a" {
		t.Errorf("teams = %v", got)
	}

	real := open(t, filepath.Join(t.TempDir(), "real.db"))
	defer real.Close()
	mustExec(t, real, "INSERT INTO teams (slug, name) VALUES ('echt', 'Echt')")
	if err := real.ReplaceDemo(ctx, func(context.Context, *Store) error {
		t.Error("built a demo for a database with real data")
		return nil
	}); !errors.Is(err, ErrNotDemo) {
		t.Errorf("err = %v", err)
	}
	if ok, err := real.DemoReplaceable(ctx); err != nil || ok {
		t.Errorf("replaceable = %v, %v", ok, err)
	}
	// An empty database is claimed before the build, which keeps the import out.
	empty := open(t, filepath.Join(t.TempDir(), "empty.db"))
	defer empty.Close()
	if err := empty.ReplaceDemo(ctx, func(ctx context.Context, next *Store) error {
		if demo, err := empty.HasDemoSeed(ctx); err != nil || !demo {
			t.Errorf("claimed = %v, %v", demo, err)
		}
		return demoLeague("a")(ctx, next)
	}); err != nil {
		t.Error(err)
	}
}
