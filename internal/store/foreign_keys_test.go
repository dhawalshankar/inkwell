package store

import (
	"context"
	"database/sql"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"testing/fstest"
)

func names(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func rowCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range names(t, db, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'") {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM "` + table + `"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

// demoBefore is the demo seed without the files from number on, which need
// columns of migrations after 020.
func demoBefore(t *testing.T, number string) fs.FS {
	t.Helper()
	dir := os.DirFS("../../testdata/demo")
	all, err := fs.Glob(dir, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, name := range all {
		if name >= number {
			continue
		}
		data, err := fs.ReadFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestForeignKeyMigration(t *testing.T) {
	all, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(all)
	at := slices.Index(all, "migrations/020_foreign_keys.sql")
	if at < 0 {
		t.Fatal("020_foreign_keys.sql missing")
	}
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "fk.db")))
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	defer s.Close()
	if err := s.migrateFirst(at); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.SeedDemo(ctx, demoBefore(t, "015")); err != nil {
		t.Fatal(err)
	}
	var judged, recorded int
	db.QueryRow("SELECT count(*) FROM matches WHERE judge_id IS NOT NULL").Scan(&judged)
	db.QueryRow("SELECT count(*) FROM games WHERE recorded_by IS NOT NULL").Scan(&recorded)
	if judged == 0 {
		t.Fatal("the demo seed has no judged match to keep")
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			UPDATE matches SET judge_id = 9999 WHERE id = (SELECT min(id) FROM matches WHERE judge_id IS NULL);
			UPDATE games SET recorded_by = 9999 WHERE rowid = (SELECT min(rowid) FROM games WHERE recorded_by IS NULL);
			UPDATE pages SET updated_by = 9999 WHERE slug = 'regelwerk';
			UPDATE pages SET updated_by = (SELECT min(id) FROM accounts) WHERE slug = 'impressum'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	countsBefore := rowCounts(t, db)
	schemaQuery := "SELECT type || ' ' || name FROM sqlite_master WHERE type IN ('index', 'trigger') ORDER BY 1"
	schemaBefore := names(t, db, schemaQuery)

	// Only 020 itself: later migrations add tables of their own.
	if err := s.migrateFirst(at + 1); err != nil {
		t.Fatal(err)
	}

	for table, col := range map[string]string{"matches": "judge_id", "games": "recorded_by", "pages": "updated_by"} {
		var parent, onDelete string
		err := db.QueryRow(`SELECT "table", on_delete FROM pragma_foreign_key_list(?) WHERE "from" = ?`, table, col).Scan(&parent, &onDelete)
		if err != nil || parent != "accounts" || onDelete != "SET NULL" {
			t.Errorf("%s.%s references %q on delete %q (%v)", table, col, parent, onDelete, err)
		}
	}
	if got := rowCounts(t, db); !maps.Equal(got, countsBefore) {
		t.Errorf("row counts changed:\nbefore %v\nafter  %v", countsBefore, got)
	}
	schemaAfter := names(t, db, schemaQuery)
	for _, n := range schemaBefore {
		if !slices.Contains(schemaAfter, n) {
			t.Errorf("%s lost", n)
		}
	}
	var stillJudged, stillRecorded, bad int
	db.QueryRow("SELECT count(*) FROM matches WHERE judge_id IS NOT NULL").Scan(&stillJudged)
	db.QueryRow("SELECT count(*) FROM games WHERE recorded_by IS NOT NULL").Scan(&stillRecorded)
	db.QueryRow(`SELECT (SELECT count(*) FROM matches WHERE judge_id = 9999) + (SELECT count(*) FROM games WHERE recorded_by = 9999)
		+ (SELECT count(*) FROM pages WHERE updated_by = 9999)`).Scan(&bad)
	if stillJudged != judged || stillRecorded != recorded || bad != 0 {
		t.Errorf("judged %d → %d, recorded %d → %d, %d bad references left", judged, stillJudged, recorded, stillRecorded, bad)
	}
	var impressum *int64
	db.QueryRow("SELECT updated_by FROM pages WHERE slug = 'impressum'").Scan(&impressum)
	if impressum == nil {
		t.Error("a valid pages.updated_by was nulled")
	}
	if v := names(t, db, "SELECT \"table\" FROM pragma_foreign_key_check"); len(v) != 0 {
		t.Errorf("foreign key violations in %v", v)
	}

	if _, err := db.Exec("UPDATE matches SET judge_id = 9999 WHERE id = (SELECT min(id) FROM matches)"); err == nil {
		t.Error("matches.judge_id accepts an unknown account")
	}
	var deck struct{ match, team, player int64 }
	if err := db.QueryRow("SELECT match_id, team_id, player_id FROM deck_submissions LIMIT 1").Scan(&deck.match, &deck.team, &deck.player); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO deck_submissions (match_id, team_id, slot, player_id, inks, list)
		VALUES (?, (SELECT max(id) + 1 FROM teams), 99, ?, 'amber', '')`, deck.match, deck.player); err == nil {
		t.Error("the deck_submissions trigger no longer checks the match's teams")
	}
	if _, err := db.Exec("DELETE FROM matches WHERE id = ?", deck.match); err != nil {
		t.Fatal(err)
	}
	var left int
	db.QueryRow("SELECT count(*) FROM deck_submissions WHERE match_id = ?", deck.match).Scan(&left)
	if left != 0 {
		t.Error("deleting a match no longer cascades to its decks")
	}
}
