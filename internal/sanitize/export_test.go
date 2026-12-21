package sanitize

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"inkwell/internal/decks"
	"inkwell/internal/store"
)

// The demo league stands in for real data: its names, handles and texts are
// the values that must not reach the export, alongside the canaries below.
var canaries = []struct{ sql, value string }{
	{"UPDATE players SET nickname = ?, discord = ? WHERE id = (SELECT MIN(id) FROM players)", "canary-nickname"},
	{"UPDATE teams SET instagram = ?, discord = ? WHERE id = (SELECT MIN(id) FROM teams)", "https://instagram.example/canary-insta"},
	{"UPDATE warnings SET note = ? || ? WHERE id = (SELECT MIN(id) FROM warnings)", "canary warning note"},
	{"UPDATE deck_submissions SET name = ? || ? WHERE id = (SELECT MIN(id) FROM deck_submissions)", "canary deck name"},
	{"UPDATE matches SET stream_url = ? || ? WHERE id = (SELECT MIN(id) FROM matches)", "https://twitch.example/canary-stream"},
	{"UPDATE players SET role = ? || ? WHERE id = (SELECT MAX(id) FROM players)", "canary role text"},
	{"UPDATE teams SET founded = ? || ? WHERE id = (SELECT MAX(id) FROM teams)", "canary founded"},
	{"UPDATE teams SET logo_path = ? || ? WHERE id IN (SELECT id FROM teams ORDER BY id LIMIT 3)", "uploads/teams/canary-logo.png"},
	{"UPDATE players SET image_path = ? || ? WHERE id IN (SELECT id FROM players ORDER BY id LIMIT 3)", "uploads/players/canary-photo.jpg"},
	{`INSERT INTO team_staff (season_id, team_id, account_id, role, display_name, designated_at)
		SELECT season_id, team_id, (SELECT MIN(id) FROM accounts), 'staff', ? || ?, '2026-01-01T00:00:00Z'
		FROM season_teams ORDER BY season_id, team_id LIMIT 1`, "canary staff name"},
	{`INSERT INTO player_accounts (player_id, account_id, reason, verified_at)
		SELECT MIN(id), (SELECT MIN(id) FROM accounts), ? || ?, '2026-01-01T00:00:00Z' FROM players`, "canary account reason"},
	{`INSERT INTO team_deputies (season_id, team_id, account_id, player_id, permissions, granted_at)
		SELECT r.season_id, r.team_id, (SELECT MIN(id) FROM accounts), r.player_id, '["' || ? || ? || '"]', '2026-01-01T00:00:00Z'
		FROM rosters r ORDER BY r.season_id, r.player_id LIMIT 1`, "canary-permission"},
}

// s4Personal fills the season 4 tables the export drops whatever they hold:
// they must neither block a legacy export nor reach it.
var s4Personal = []string{
	`INSERT INTO player_attestations (player_id, kind, attested_at, attested_by)
		SELECT id, 'min_age_13', '2026-01-01T00:00:00Z', (SELECT MIN(id) FROM accounts) FROM players`,
	"UPDATE teams SET country = 'AT' WHERE id = (SELECT MIN(id) FROM teams)",
}

func sourceDB(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "inkwell.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SeedDemo(ctx, os.DirFS("../../testdata/demo")); err != nil {
		t.Fatal(err)
	}
	st.Close()
	db := rawDB(t, path)
	defer db.Close()
	if _, err := db.Exec("DELETE FROM meta WHERE key = 'demo_seed'"); err != nil {
		t.Fatal(err)
	}
	for _, c := range canaries {
		if _, err := db.Exec(c.sql, c.value, ""); err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
	}
	for _, q := range s4Personal {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	addCardCatalogue(t, db)
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	return path
}

// addCardCatalogue gives every card the source's decklists name a synthetic
// catalogue entry, since decklists without card data fail the export.
func addCardCatalogue(t *testing.T, db *sql.DB) {
	t.Helper()
	keys := map[string]bool{}
	for _, table := range decklistTables {
		for _, list := range column(t, db, "SELECT list FROM "+table+" WHERE list IS NOT NULL") {
			for _, l := range decks.Parse(list).Lines {
				keys[l.Key] = true
			}
		}
	}
	if _, err := db.Exec("INSERT INTO sets (code, lorcast_id, name) VALUES ('T1', 'set_test', 'Testset')"); err != nil {
		t.Fatal(err)
	}
	i := 0
	for k := range keys {
		i++
		if _, err := db.Exec(`INSERT INTO cards (id, set_code, collector_number, name, match_key, cost, inkable, types, rarity)
			VALUES (?, 'T1', ?, ?, ?, 1, 1, 'Character', 'Common')`, fmt.Sprintf("crd_test_%d", i), i, k, k); err != nil {
			t.Fatal(err)
		}
	}
}

func rawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn(path, ""))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func export(t *testing.T, source string, seed uint64) (string, *Report) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "export")
	r, err := Export(context.Background(), Options{Source: source, Out: out, Seed: seed, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if r.Failed() {
		t.Fatalf("checks failed:\n%s", r)
	}
	return out, r
}

func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func fileHash(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

func TestPolicyCoversTheSchema(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "inkwell.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	db := rawDB(t, path)
	defer db.Close()
	schema, err := readSchema(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if problems := checkPolicy(schema); len(problems) > 0 {
		t.Fatalf("a migration changed the schema; decide in policy.go what the staging export does with it:\n%s",
			strings.Join(problems, "\n"))
	}
	if len(copyOrder) != len(copied) {
		t.Fatalf("copyOrder has %d tables, copied %d", len(copyOrder), len(copied))
	}
	for table := range copied {
		if _, ok := excluded[table]; ok {
			t.Errorf("%s is both copied and excluded", table)
		}
		if _, ok := unsupported[table]; ok {
			t.Errorf("%s is both copied and unsupported", table)
		}
	}
	for table := range unsupported {
		if _, ok := excluded[table]; ok {
			t.Errorf("%s is both excluded and unsupported", table)
		}
	}
}

func TestExportSanitizesTheDemoLeague(t *testing.T) {
	t.Parallel()
	source := sourceDB(t)
	before := fileHash(t, source)
	src := rawDB(t, source)
	realValues := column(t, src, `
		SELECT name FROM teams UNION SELECT slug FROM teams
		UNION SELECT name FROM players WHERE length(name) >= 4 UNION SELECT slug FROM players
		UNION SELECT email FROM accounts UNION SELECT name FROM streamers`)
	var teams, players, matches int
	src.QueryRow("SELECT (SELECT COUNT(*) FROM teams), (SELECT COUNT(*) FROM players), (SELECT COUNT(*) FROM matches)").
		Scan(&teams, &players, &matches)
	src.Close()

	out, r := export(t, source, 7)
	if fileHash(t, source) != before {
		t.Fatal("the export changed the source database")
	}

	files := map[string][]byte{}
	filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			data, _ := os.ReadFile(p)
			files[p] = bytes.ToLower(data)
		}
		return nil
	})
	if len(files) != 5 {
		t.Fatalf("export has %d files, want the database, the manifest and 3 logos", len(files))
	}
	for _, c := range canaries {
		for p, data := range files {
			if bytes.Contains(data, []byte(c.value)) {
				t.Errorf("canary %q is in %s", c.value, filepath.Base(p))
			}
		}
	}
	for _, v := range realValues {
		for p, data := range files {
			if bytes.Contains(data, []byte(strings.ToLower(v))) {
				t.Errorf("source value %q is in %s", v, filepath.Base(p))
			}
		}
	}
	if report := r.String(); strings.Contains(report, "canary") {
		t.Error("the report shows a source value")
	}

	dst := rawDB(t, filepath.Join(out, "inkwell.db"))
	defer dst.Close()
	var dTeams, dPlayers, dMatches, accounts, streamers, sessions, aliases int
	dst.QueryRow(`SELECT (SELECT COUNT(*) FROM teams), (SELECT COUNT(*) FROM players), (SELECT COUNT(*) FROM matches),
		(SELECT COUNT(*) FROM accounts), (SELECT COUNT(*) FROM streamers), (SELECT COUNT(*) FROM sessions),
		(SELECT COUNT(*) FROM player_aliases)`).
		Scan(&dTeams, &dPlayers, &dMatches, &accounts, &streamers, &sessions, &aliases)
	if dTeams != teams || dPlayers != players || dMatches != matches {
		t.Errorf("export has %d teams, %d players, %d matches; source %d, %d, %d", dTeams, dPlayers, dMatches, teams, players, matches)
	}
	if accounts+streamers+sessions+aliases != 0 {
		t.Errorf("export keeps %d accounts, %d streamers, %d sessions, %d aliases", accounts, streamers, sessions, aliases)
	}
	var staff, links, deputies, attestations int
	dst.QueryRow(`SELECT (SELECT COUNT(*) FROM team_staff), (SELECT COUNT(*) FROM player_accounts),
		(SELECT COUNT(*) FROM team_deputies), (SELECT COUNT(*) FROM player_attestations)`).
		Scan(&staff, &links, &deputies, &attestations)
	if staff+links+deputies+attestations != 0 {
		t.Errorf("export keeps %d staff, %d player accounts, %d deputies, %d attestations", staff, links, deputies, attestations)
	}
	if got := column(t, dst, "SELECT DISTINCT competition_format FROM seasons UNION SELECT DISTINCT competition_format FROM matches"); !reflect.DeepEqual(got, []string{"legacy"}) {
		t.Errorf("competition formats = %q, want legacy only", got)
	}
	if got := column(t, dst, "SELECT country FROM teams WHERE country IS NOT NULL"); !reflect.DeepEqual(got, []string{"AT"}) {
		t.Errorf("team countries = %q, want the one set", got)
	}
	for _, name := range column(t, dst, "SELECT name FROM players") {
		if !strings.HasPrefix(name, "Testspieler ") {
			t.Errorf("player name %q isn't synthetic", name)
		}
	}
	var marker, demo int
	dst.QueryRow("SELECT (SELECT COUNT(*) FROM meta WHERE key = 'sanitized_export'), (SELECT COUNT(*) FROM meta WHERE key = 'demo_seed')").
		Scan(&marker, &demo)
	if marker != 1 || demo != 0 {
		t.Errorf("meta: sanitized_export %d, demo_seed %d", marker, demo)
	}
	if _, err := os.Stat(filepath.Join(out, manifestName)); err != nil {
		t.Error(err)
	}
	for _, name := range []string{"inkwell.db-wal", "inkwell.db-shm"} {
		if _, err := os.Stat(filepath.Join(out, name)); err == nil {
			t.Errorf("export leaves %s behind", name)
		}
	}
	names := map[string]bool{}
	for _, c := range r.Checks {
		names[c.Name] = true
	}
	for _, want := range []string{"standings", "playoffs and relegations", "ELO games and players", "public API parity", "row counts"} {
		if !names[want] {
			t.Errorf("report has no %q check", want)
		}
	}
}

func dump(t *testing.T, path string) map[string][]string {
	t.Helper()
	db := rawDB(t, path)
	defer db.Close()
	out := map[string][]string{}
	for _, table := range copyOrder {
		rows, err := tuples(context.Background(), db, "SELECT * FROM "+table, nil)
		if err != nil {
			t.Fatal(err)
		}
		out[table] = rows
	}
	return out
}

func TestExportIsRepeatable(t *testing.T) {
	t.Parallel()
	source := sourceDB(t)
	a, _ := export(t, source, 42)
	b, _ := export(t, source, 42)
	c, _ := export(t, source, 43)
	da, db, dc := dump(t, filepath.Join(a, "inkwell.db")), dump(t, filepath.Join(b, "inkwell.db")), dump(t, filepath.Join(c, "inkwell.db"))
	if !reflect.DeepEqual(da, db) {
		t.Error("two exports with the same seed differ")
	}
	if reflect.DeepEqual(da["teams"], dc["teams"]) {
		t.Error("another seed gave the same team names")
	}
	if !reflect.DeepEqual(da["games"], dc["games"]) || !reflect.DeepEqual(da["matches"], dc["matches"]) {
		t.Error("the seed changed results")
	}
}

func TestExportRefusesADemoDatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "inkwell.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SeedDemo(context.Background(), os.DirFS("../../testdata/demo")); err != nil {
		t.Fatal(err)
	}
	st.Close()
	out := filepath.Join(t.TempDir(), "export")
	_, err = Export(context.Background(), Options{Source: path, Out: out, WorkDir: t.TempDir()})
	if !errors.Is(err, ErrDemoSource) {
		t.Fatalf("err = %v, want ErrDemoSource", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a refused export left its directory")
	}
}

func TestExportRefusesAnUncoveredColumn(t *testing.T) {
	t.Parallel()
	source := sourceDB(t)
	db := rawDB(t, source)
	if _, err := db.Exec("ALTER TABLE teams ADD COLUMN mobile TEXT"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, err := Export(context.Background(), Options{Source: source, Out: filepath.Join(t.TempDir(), "x"), WorkDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "teams.mobile") {
		t.Fatalf("err = %v, want one naming teams.mobile", err)
	}
}

func TestExportRefusesSeasonFourData(t *testing.T) {
	t.Parallel()
	base := sourceDB(t)
	cases := map[string]struct{ setup, want string }{
		"calendar event": {
			`INSERT INTO season_events (season_id, kind, name, date_from, date_to)
				SELECT MIN(id), 'extension', 'Erweiterung', '2027-03-01', '2027-03-07' FROM seasons`,
			"season_events has 1 rows"},
		"dach2027 season": {
			"UPDATE seasons SET competition_format = 'dach2027' WHERE id = (SELECT MAX(id) FROM seasons)",
			"1 seasons not in the legacy format"},
		"dach2027 match": {
			`UPDATE matches SET competition_format = 'dach2027'
				WHERE id = (SELECT MIN(id) FROM matches WHERE id NOT IN (SELECT match_id FROM room_events))`,
			"1 matches not in the legacy format"},
		"dach2027 tournament": {
			"UPDATE tournaments SET competition_format = 'dach2027' WHERE id = (SELECT MIN(id) FROM tournaments)",
			"1 tournaments not in the legacy format"},
		"calendar window": {
			"UPDATE matchdays SET report_by = date_to WHERE id = (SELECT MIN(id) FROM matchdays)",
			"1 matchdays laid out by a season calendar"},
		"season 4 roster": {
			`INSERT INTO roster_memberships (season_id, team_id, player_id, kind, joined_at)
				SELECT season_id, team_id, player_id, 'initial', '2027-01-01T00:00:00Z' FROM rosters LIMIT 1`,
			"roster_memberships has 1 rows"},
		"duel result": {
			`INSERT INTO dach_results (match_id, revision, source, source_revision, digest, tables_a, tables_b,
				tables_drawn, games_a, games_b, points_a, points_b, winner, decided_by, published_at)
				SELECT MIN(id), 1, 'admin', 0, 'x', 3, 1, 0, 6, 2, 3, 0, 'a', 'tables', '2027-01-01T00:00:00Z' FROM matches`,
			"dach_results has 1 rows"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			source := filepath.Join(t.TempDir(), "inkwell.db")
			data, err := os.ReadFile(base)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(source, data, 0o600); err != nil {
				t.Fatal(err)
			}
			db := rawDB(t, source)
			res, err := db.Exec(c.setup)
			if err != nil {
				t.Fatal(err)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				t.Fatalf("setup changed %d rows, want 1", n)
			}
			db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
			db.Close()
			out := filepath.Join(t.TempDir(), "export")
			r, err := Export(context.Background(), Options{Source: source, Out: out, WorkDir: t.TempDir()})
			if !errors.Is(err, ErrUnsupportedData) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want ErrUnsupportedData naming %q", err, c.want)
			}
			if r != nil {
				t.Error("a refused export has a report")
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("a refused export left its directory")
			}
		})
	}
}

func TestUnsupportedValuesStopTheCopy(t *testing.T) {
	t.Parallel()
	m := &mapping{}
	for _, c := range []struct {
		r  rule
		v  any
		ok bool
	}{
		{legacyFormat, "legacy", true}, {legacyFormat, nil, true}, {legacyFormat, "dach2027", false},
		{mustBeNull, nil, true}, {mustBeNull, "2027-03-07", false},
	} {
		if _, err := m.apply(c.r, 1, c.v); (err == nil) != c.ok {
			t.Errorf("rule %d on %v: err = %v", c.r, c.v, err)
		}
	}
}

func TestExportRefusesANonEmptyOut(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	os.WriteFile(filepath.Join(out, "keep.txt"), []byte("x"), 0o644)
	_, err := Export(context.Background(), Options{Source: "unused", Out: out})
	if err == nil {
		t.Fatal("export into a non-empty directory")
	}
	if _, err := os.Stat(filepath.Join(out, "keep.txt")); err != nil {
		t.Error("the refused export touched the directory")
	}
}

func plantLeak(t *testing.T, source string) string {
	t.Helper()
	db := rawDB(t, source)
	defer db.Close()
	var name string
	if err := db.QueryRow("SELECT name FROM players WHERE name LIKE '% %' ORDER BY id LIMIT 1").Scan(&name); err != nil {
		t.Fatal(err)
	}
	// Decklists are kept as typed, so a name in one is a leak; the no-break
	// space must not hide it.
	spaced := strings.ReplaceAll(name, " ", "\u00a0")
	if _, err := db.Exec("UPDATE deck_submissions SET list = list || char(10) || '1 ' || ? WHERE id = (SELECT MIN(id) FROM deck_submissions)", spaced); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestALeakFailsAndRemovesTheExport(t *testing.T) {
	t.Parallel()
	source := sourceDB(t)
	name := plantLeak(t, source)
	out := filepath.Join(t.TempDir(), "export")
	work := t.TempDir()
	r, err := Export(context.Background(), Options{Source: source, Out: out, WorkDir: work})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Failed() || len(r.Leaks) == 0 {
		t.Fatalf("leak not found:\n%s", r)
	}
	if !strings.Contains(strings.Join(r.Leaks, "\n"), "players.name in db deck_submissions.list") {
		t.Errorf("leaks = %v", r.Leaks)
	}
	if strings.Contains(strings.ToLower(r.String()), strings.ToLower(name)) {
		t.Error("the report shows the leaked value")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed export was kept")
	}
	if left, _ := os.ReadDir(work); len(left) > 0 {
		t.Errorf("the work dir keeps %d entries, the source snapshot among them", len(left))
	}
}

func TestKeepFailedKeepsTheExport(t *testing.T) {
	t.Parallel()
	source := sourceDB(t)
	plantLeak(t, source)
	out := filepath.Join(t.TempDir(), "export")
	r, err := Export(context.Background(), Options{Source: source, Out: out, WorkDir: t.TempDir(), KeepFailed: true})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Failed() {
		t.Fatal("leak not found")
	}
	if _, err := os.Stat(filepath.Join(out, "inkwell.db")); err != nil {
		t.Error("--keep-failed removed the export")
	}
	if _, err := os.Stat(filepath.Join(out, manifestName)); err == nil {
		t.Error("a failed export has a manifest, which marks a passed one")
	}
}

func TestTermVariants(t *testing.T) {
	t.Parallel()
	cases := []struct {
		value string
		want  []string
	}{
		{"https://www.Max-Mustermann.de/", []string{"https://www.max-mustermann.de", "max-mustermann.de"}},
		{"https://instagram.com/teamfoo/", []string{"https://instagram.com/teamfoo", "teamfoo"}},
		{"Max\u00a0 Mustermann", []string{"max mustermann"}},
		{"Ben", nil},
		{"2024", nil},
	}
	for _, c := range cases {
		if got := termVariants(c.value); !reflect.DeepEqual(got, c.want) {
			t.Errorf("termVariants(%q) = %q, want %q", c.value, got, c.want)
		}
	}
}

func TestMatcherFindsWholeWords(t *testing.T) {
	t.Parallel()
	m := newMatcher([]term{{text: "luca"}, {text: "kim lee"}, {text: "https://x.example/team"}})
	cases := map[string]int{
		"luca":                        1,
		"lucas":                       0,
		"by luca!":                    1,
		"kim lee wins":                1,
		"kim leeway":                  0,
		"see https://x.example/team.": 1,
		"see https://x.example/teams": 0,
		"testspieler-001 vs. ðluca":   0, // ð is a letter, so this is one word
		"luca kim lee":                2,
	}
	for text, want := range cases {
		if got := len(m.find(text)); got != want {
			t.Errorf("find(%q) = %d hits, want %d", text, got, want)
		}
	}
}

func TestCardNamesArentLeakTerms(t *testing.T) {
	t.Parallel()
	if !isWholeLine("4 Stitch - Rock Star\n2 Be Prepared", "stitch") {
		t.Error("a card name isn't card vocabulary")
	}
	if isWholeLine("4 Stitch - Rock Star", "rock") {
		t.Error("part of a card name counts as card vocabulary")
	}
}
