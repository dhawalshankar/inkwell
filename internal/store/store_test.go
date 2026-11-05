package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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

func openAt(t *testing.T, path string, upTo int, script string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for i := range upTo {
		if err := applyMigration(ctx, conn, names[i], i+1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, script); err != nil {
		t.Fatal(err)
	}
}

const v2League = `
	INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 1', 1);
	INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Ink Crows'), (2, 'bears', 'Battle Bears');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
	INSERT INTO matches (id, season_id, matchday, team_a, team_b, published, has_result) VALUES
		(10, 1, 1, 1, 2, 1, 1), (11, 1, 2, 2, 1, 0, 0), (12, 1, 2, 1, 2, 0, 0);
	INSERT INTO pairings (match_id, table_no) VALUES (10, 1);
	INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES (10, 1, 1, 1, 'a');
`

func TestMigrate003MovesMatchesOntoMatchdays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	openAt(t, path, 2, v2League)
	s := open(t, path)
	defer s.Close()

	rows, err := s.db.Query(`
		SELECT m.id, md.no, m.stage FROM matches m JOIN matchdays md ON md.id = m.matchday_id ORDER BY m.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id, no int
		var stage string
		if err := rows.Scan(&id, &no, &stage); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d:%d:%s", id, no, stage))
	}
	if want := "10:1:regular 11:2:regular 12:2:regular"; strings.Join(got, " ") != want {
		t.Fatalf("matches = %v, want %s", got, want)
	}
	var matchdays, gamesLeft int
	if err := s.db.QueryRow("SELECT (SELECT COUNT(*) FROM matchdays), (SELECT COUNT(*) FROM games)").Scan(&matchdays, &gamesLeft); err != nil {
		t.Fatal(err)
	}
	if matchdays != 2 || gamesLeft != 1 {
		t.Fatalf("matchdays = %d, games = %d, want 2 and 1", matchdays, gamesLeft)
	}

	var published, hasResult bool
	if err := s.db.QueryRow("SELECT published, has_result FROM matches WHERE id = 10").Scan(&published, &hasResult); err != nil || !published || !hasResult {
		t.Fatalf("match 10 published = %v, has_result = %v (%v), want both kept", published, hasResult, err)
	}
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO seasons (id, name) VALUES (2, 'Saison 2'); INSERT INTO season_teams (season_id, team_id, division) VALUES (2, 1, 1), (2, 2, 1)")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO matches (season_id, matchday_id, team_a, team_b) SELECT 2, id, 1, 2 FROM matchdays LIMIT 1")
		return err
	})
	if err == nil {
		t.Fatal("accepted a match on another season's matchday")
	}
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM matches WHERE id = 10")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var pairingsLeft int
	if err := s.db.QueryRow("SELECT (SELECT COUNT(*) FROM pairings), (SELECT COUNT(*) FROM games)").Scan(&pairingsLeft, &gamesLeft); err != nil {
		t.Fatal(err)
	}
	if pairingsLeft != 0 || gamesLeft != 0 {
		t.Fatalf("after deleting match 10: %d pairings, %d games, want the cascade to remove them", pairingsLeft, gamesLeft)
	}
}

func TestMigrate003RefusesPlayoffMatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	openAt(t, path, 2, v2League+"UPDATE matches SET is_playoff = 1 WHERE id = 12;")
	s, err := Open(path)
	if err == nil {
		s.Close()
		t.Fatal("migrated a playoff match without knowing its stage")
	}
	if !strings.Contains(err.Error(), "matches_new.stage") {
		t.Fatalf("error = %v, want the NOT NULL failure on stage", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, playoffs int
	if err := db.QueryRow("SELECT (SELECT user_version FROM pragma_user_version), (SELECT COUNT(*) FROM matches WHERE is_playoff)").Scan(&version, &playoffs); err != nil {
		t.Fatal(err)
	}
	if version != 2 || playoffs != 1 {
		t.Fatalf("after the failed migration: user_version = %d, %d playoff rows, want 2 and 1 (rolled back)", version, playoffs)
	}
}

func seeded(t *testing.T) *Store {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { s.Close() })
	if _, err := s.SeedDemo(context.Background(), os.DirFS("../../testdata/demo")); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSeedPostseasonFollowsTheTable(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	tables, err := s.Standings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 {
		t.Fatalf("Saison 1 has %d divisions, want 2", len(tables))
	}
	rank := map[int][]string{}
	for _, d := range tables {
		for _, r := range d.Rows {
			if r.Played != 9 {
				t.Errorf("Saison 1 %s played %d, want 9", r.Team.Slug, r.Played)
			}
			rank[d.Division] = append(rank[d.Division], r.Team.Slug)
		}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT m.stage, sa.division, ta.slug, tb.slug
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN teams ta ON ta.id = m.team_a JOIN teams tb ON tb.id = m.team_b
		WHERE m.season_id = 1 AND m.stage IN ('semi1', 'semi2', 'div1_relegation', 'qualifier_relegation')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var stage, a, b string
		var div int
		if err := rows.Scan(&stage, &div, &a, &b); err != nil {
			t.Fatal(err)
		}
		got[fmt.Sprintf("%s %d %s-%s", stage, div, a, b)] = true
	}
	d1, d2 := rank[1], rank[2]
	want := []string{
		"semi1 1 " + d1[0] + "-" + d1[3], "semi2 1 " + d1[1] + "-" + d1[2],
		"semi1 2 " + d2[0] + "-" + d2[3], "semi2 2 " + d2[1] + "-" + d2[2],
		"div1_relegation 1 " + d1[8] + "-" + d2[1],
		"qualifier_relegation 2 " + d2[8] + "-morgentau-muenster",
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("missing %q; seeded: %v", w, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("seeded %d semis/relegation matches, want %d", len(got), len(want))
	}
}

func TestSeedKnockoutMatchesEndWithAWinner(t *testing.T) {
	s := seeded(t)
	rows, err := s.db.QueryContext(context.Background(), `
		WITH tables AS (
			SELECT m.id,
			       COUNT(CASE WHEN g.table_no <= 3 AND g.winner = 'a' THEN 1 END) AS a,
			       COUNT(CASE WHEN g.table_no <= 3 AND g.winner = 'b' THEN 1 END) AS b,
			       COUNT(DISTINCT CASE WHEN g.table_no > 3 THEN g.table_no END) AS deciders
			FROM matches m JOIN games g ON g.match_id = m.id
			WHERE m.stage <> 'regular' GROUP BY m.id
		)
		SELECT t.id, t.a, t.b, t.deciders,
		       (SELECT winner FROM games WHERE match_id = t.id ORDER BY table_no DESC, game_no DESC LIMIT 1)
		FROM tables t`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n, withDecider := 0, 0
	for rows.Next() {
		var id, a, b, deciders int
		var last string
		if err := rows.Scan(&id, &a, &b, &deciders, &last); err != nil {
			t.Fatal(err)
		}
		n++
		if deciders > 0 {
			withDecider++
		}
		if (a == b) != (deciders > 0) || (deciders > 0 && last == "draw") {
			t.Errorf("match %d: tables %d:%d, %d deciders, last decider %s", id, a, b, deciders, last)
		}
	}
	if n != 10 || withDecider < 2 {
		t.Fatalf("%d knockout matches, %d with a decider; want 10 and at least 2", n, withDecider)
	}
	var regularDeciders int
	err = s.db.QueryRow(`
		SELECT COUNT(*) FROM pairings p JOIN matches m ON m.id = p.match_id
		WHERE m.stage = 'regular' AND p.is_decider`).Scan(&regularDeciders)
	if err != nil || regularDeciders != 0 {
		t.Fatalf("%d decider pairings in regular matches (%v), want none", regularDeciders, err)
	}
}

func TestSeedRunningSeasonCountsOnlyPublishedResults(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	var counted int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM matches
		WHERE season_id = 2 AND stage = 'regular' AND has_result AND published`).Scan(&counted)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := s.Standings(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	played := 0
	for _, d := range tables {
		for _, r := range d.Rows {
			played += r.Played
		}
	}
	if played != 2*counted {
		t.Fatalf("standings count %d team results, want %d", played, 2*counted)
	}
	var live, unpublished int
	err = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE is_live), COUNT(*) FILTER (WHERE has_result AND NOT published)
		FROM matches WHERE season_id = 2`).Scan(&live, &unpublished)
	if err != nil || live != 1 || unpublished != 1 {
		t.Fatalf("live = %d, unpublished = %d (%v), want one each", live, unpublished, err)
	}
}

func demoFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, body := range files {
		m[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return m
}

func TestSeedDemoAddsNewFilesToADemoDatabase(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	dir := demoFS(map[string]string{
		"001_league.sql": "INSERT INTO teams (slug, name) VALUES ('a', 'A')",
		"README.md":      "not a demo file",
	})
	if got, err := s.SeedDemo(ctx, dir); err != nil || fmt.Sprint(got) != "[001_league.sql]" {
		t.Fatalf("first seed = %v, %v", got, err)
	}
	before, _ := s.DataVersion(ctx)
	if got, err := s.SeedDemo(ctx, dir); err != nil || got != nil {
		t.Fatalf("seed without new files = %v, %v; want nothing", got, err)
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("data_version moved from %d to %d with nothing to seed", before, after)
	}

	// A later file reaches the demo database; the loaded one isn't run again
	// (it would fail on the unique slug).
	dir["003_more.sql"] = &fstest.MapFile{Data: []byte("INSERT INTO teams (slug, name) VALUES ('b', 'B')")}
	if got, err := s.SeedDemo(ctx, dir); err != nil || fmt.Sprint(got) != "[003_more.sql]" {
		t.Fatalf("seed with a new file = %v, %v", got, err)
	}
	// A file numbered below the last one loaded is never picked up.
	dir["002_late.sql"] = &fstest.MapFile{Data: []byte("INSERT INTO teams (slug, name) VALUES ('c', 'C')")}
	if got, err := s.SeedDemo(ctx, dir); err != nil || got != nil {
		t.Fatalf("seed with a file below the marker = %v, %v", got, err)
	}
	var teams int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM teams").Scan(&teams); err != nil || teams != 2 {
		t.Fatalf("teams = %d (%v), want 2", teams, err)
	}
}

func TestSeedDemoRefusesOtherData(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	// Real data: never seeded from empty, so it has no demo marker.
	err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO teams (slug, name) VALUES ('real', 'Real Team')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.DataVersion(ctx)
	dir := demoFS(map[string]string{"001_x.sql": "INSERT INTO seasons (name) VALUES ('Demo')"})
	if _, err := s.SeedDemo(ctx, dir); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("seed into real data: %v, want ErrNotEmpty", err)
	}
	var seasons int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM seasons").Scan(&seasons); err != nil || seasons != 0 {
		t.Fatalf("seasons = %d (%v), want none", seasons, err)
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("data_version moved from %d to %d on a refused seed", before, after)
	}
}

func TestSeedDemoFailsWhole(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	dir := demoFS(map[string]string{
		"001_ok.sql":     "INSERT INTO teams (slug, name) VALUES ('a', 'A')",
		"002_broken.sql": "INSERT INTO nope VALUES (1)",
	})
	if _, err := s.SeedDemo(ctx, dir); err == nil || !strings.Contains(err.Error(), "002_broken.sql") {
		t.Fatalf("broken seed: %v, want an error naming the file", err)
	}
	var teams, marked int
	s.db.QueryRow("SELECT COUNT(*) FROM teams").Scan(&teams)
	s.db.QueryRow("SELECT COUNT(*) FROM meta WHERE key = 'demo_seed'").Scan(&marked)
	if teams != 0 || marked != 0 {
		t.Fatalf("after a failed seed: %d teams, marker %d; want everything rolled back", teams, marked)
	}
	if _, err := s.SeedDemo(ctx, demoFS(map[string]string{"001_a.sql": "", "001_b.sql": ""})); err == nil {
		t.Fatal("two files with one number accepted")
	}
}

func TestDrawsAndDecidersAreConstrained(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	openAt(t, path, 2, v2League)
	s := open(t, path)
	defer s.Close()
	for _, tc := range []struct {
		stmt string
		ok   bool
	}{
		{"INSERT INTO games (match_id, table_no, game_no, a_on_play, winner, overtime) VALUES (10, 1, 2, 0, 'draw', 1)", true},
		{"INSERT INTO pairings (match_id, table_no) VALUES (10, 2); INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES (10, 2, 1, 1, 'draw')", false},
		{"INSERT INTO pairings (match_id, table_no) VALUES (10, 4)", true},
		{"INSERT INTO pairings (match_id, table_no, is_decider) VALUES (10, 5, 1)", false},
	} {
		err := s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(tc.stmt)
			return err
		})
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok = %v", tc.stmt, err, tc.ok)
		}
	}
	var deciders string
	if err := s.db.QueryRow("SELECT group_concat(table_no || ':' || is_decider) FROM (SELECT * FROM pairings WHERE match_id = 10 ORDER BY table_no)").Scan(&deciders); err != nil || deciders != "1:0,4:1" {
		t.Fatalf("pairings = %q (%v), want 1:0,4:1", deciders, err)
	}
}

func TestSeedRostersHaveFiveToEightPlayers(t *testing.T) {
	s := seeded(t)
	var bad int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM (SELECT COUNT(*) AS n FROM rosters GROUP BY season_id, team_id)
		WHERE n NOT BETWEEN 5 AND 8`).Scan(&bad)
	if err != nil || bad != 0 {
		t.Fatalf("%d rosters outside 5-8 players (%v), want none (Regelwerk §1.2)", bad, err)
	}
}

func TestSeasonsCarryTheirRules(t *testing.T) {
	s := seeded(t)
	seasons, err := s.Seasons(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(seasons)
	if want := "[{2 Saison 2 true {2 2}} {1 Saison 1 false {2 1}}]"; got != want {
		t.Fatalf("seasons = %s, want %s", got, want)
	}
	current, ok, err := s.CurrentSeason(context.Background())
	if err != nil || !ok || current != seasons[0] {
		t.Fatalf("current = %+v %v %v", current, ok, err)
	}
}

func TestKnockoutsScoreDecidersAndHideUnpublished(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	knockouts, err := s.Knockouts(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]Knockout{}
	for _, k := range knockouts {
		byID[k.ID] = k
	}
	if len(knockouts) != 10 {
		t.Fatalf("Saison 1 has %d knockout matches, want 10", len(knockouts))
	}
	for _, tc := range []struct {
		id                 int64
		stage, winner      string
		division, deciders int
	}{
		{93, "final", "b", 1, 1},
		{95, "semi1", "a", 2, 2},
		{99, "div1_relegation", byID[99].Winner(), 1, 1},
		{100, "qualifier_relegation", byID[100].Winner(), 2, 1},
	} {
		k := byID[tc.id]
		if k.Stage != tc.stage || k.Winner() != tc.winner || k.Winner() == "" || k.Division != tc.division || k.Deciders != tc.deciders {
			t.Errorf("match %d = %+v (winner %q), want %s in division %d won by %q with %d deciders",
				tc.id, k, k.Winner(), tc.stage, tc.division, tc.winner, tc.deciders)
		}
	}

	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE matches SET published = 0 WHERE id = 93")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	knockouts, err = s.Knockouts(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range knockouts {
		if k.ID == 93 && (k.Final() || k.Winner() != "") {
			t.Errorf("unpublished final = %+v, want no winner", k)
		}
	}
}

// v4League has skeleton decks: one used twice (match 10 table 1 and match 11
// table 2), one only by side B, one unused.
const v4League = `
	INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 1', 1);
	INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Ink Crows'), (2, 'bears', 'Battle Bears');
	INSERT INTO players (id, slug, name) VALUES (1, 'anna', 'Anna'), (2, 'bo', 'Bo');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
	INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
	INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (10, 1, 1, 1, 2), (11, 1, 1, 2, 1);
	INSERT INTO decks (id, player_id, inks, list) VALUES
		(1, 1, 'amber_steel', '4 A'), (2, 2, 'ruby_sapphire', '4 B'), (3, 2, 'emerald_ruby', '4 C');
	INSERT INTO pairings (match_id, table_no, player_a, player_b, deck_a, deck_b) VALUES
		(10, 1, 1, 2, 1, 2), (11, 2, 2, 1, NULL, 1);
`

func TestMigrate005FoldsDecksIntoSubmissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	openAt(t, path, 4, v4League)
	s := open(t, path)
	defer s.Close()

	rows, err := s.db.Query(`SELECT id, match_id, team_id, slot, list FROM deck_submissions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id int
		var match, team, slot sql.NullInt64
		var list string
		if err := rows.Scan(&id, &match, &team, &slot, &list); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d:%v/%v/%v:%s", id, match.Int64, team.Int64, slot.Int64, list))
	}
	if want := "1:10/1/1:4 A 2:10/2/1:4 B 3:0/0/0:4 C"; strings.Join(got, " ") != want {
		t.Fatalf("submissions = %v, want %s", got, want)
	}
	// The pairings' foreign keys follow the rename.
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE pairings SET deck_a = 99 WHERE match_id = 10")
		return err
	})
	if err == nil {
		t.Fatal("a pairing accepted a deck that doesn't exist")
	}
	var synced int64
	if err := s.db.QueryRow("SELECT value FROM meta WHERE key = 'cards_synced_at'").Scan(&synced); err != nil || synced != 0 {
		t.Fatalf("cards_synced_at = %d, %v", synced, err)
	}
}
