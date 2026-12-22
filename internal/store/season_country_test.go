package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSeasonCountryMigrationCopiesTheTeams(t *testing.T) {
	const before = 41
	path := filepath.Join(t.TempDir(), "test.db")
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	db := rawDB(t, path)
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY"); err != nil {
		t.Fatal(err)
	}
	for _, f := range files[:before] {
		sql, err := migrations.ReadFile("migrations/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(sql)); err != nil {
			t.Fatalf("%s: %v", f.Name(), err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf(`
		INSERT INTO seasons (id, name, is_current, competition_format) VALUES (4, 'Saison 4', 1, 'dach2027');
		INSERT INTO teams (id, slug, name, country) VALUES (1, 'crows', 'Crows', 'AT'), (2, 'bears', 'Bears', NULL);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1);
		PRAGMA user_version = %d;`, before)); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := open(t, path)
	defer s.Close()
	if got := rows(t, s, "SELECT team_id, country FROM season_teams ORDER BY team_id"); got != "1 AT\n2 <nil>" {
		t.Fatalf("countries after the migration: %q", got)
	}
}
