package sanitize

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"inkwell/internal/api"
	"inkwell/internal/store"
)

const manifestName = "sanitized-export.json"

type Report struct {
	Seed          uint64 `json:"seed"`
	SchemaVersion int    `json:"schemaVersion"`
	// Leak terms searched for, and those dropped as card or app vocabulary.
	LeakTerms int          `json:"leakTerms"`
	AppTerms  int          `json:"appTerms"`
	Tables    []TableCount `json:"tables"`
	Checks    []Check      `json:"checks"`
	// Where a source value turned up: term class and place, never the value.
	Leaks []string `json:"leaks"`
}

type TableCount struct {
	Table  string `json:"table"`
	Source int    `json:"source"`
	Export int    `json:"export"`
}

type Check struct {
	Name     string   `json:"name"`
	OK       bool     `json:"ok"`
	Detail   string   `json:"detail,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

func (r *Report) Failed() bool {
	if len(r.Leaks) > 0 {
		return true
	}
	for _, c := range r.Checks {
		if !c.OK {
			return true
		}
	}
	return false
}

func (r *Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "sanitized export, seed %d, schema version %d\n\n", r.Seed, r.SchemaVersion)
	fmt.Fprintf(&b, "%-22s %8s %8s\n", "copied table", "source", "export")
	for _, t := range r.Tables {
		fmt.Fprintf(&b, "%-22s %8d %8d\n", t.Table, t.Source, t.Export)
	}
	b.WriteString("\n")
	for _, c := range r.Checks {
		mark := "ok  "
		if !c.OK {
			mark = "FAIL"
		}
		fmt.Fprintf(&b, "%s %s", mark, c.Name)
		if c.Detail != "" {
			fmt.Fprintf(&b, ": %s", c.Detail)
		}
		b.WriteString("\n")
		for _, p := range c.Problems {
			fmt.Fprintf(&b, "       %s\n", p)
		}
	}
	if len(r.Leaks) > 0 {
		fmt.Fprintf(&b, "FAIL leaks: source values found (class in place, count):\n")
		for _, l := range r.Leaks {
			fmt.Fprintf(&b, "       %s\n", l)
		}
	} else {
		fmt.Fprintf(&b, "ok   leaks: none of %d source values in the database or the public API (%d skipped as app vocabulary)\n",
			r.LeakTerms, r.AppTerms)
	}
	if r.Failed() {
		b.WriteString("\nFAILED\n")
	} else {
		b.WriteString("\nPASSED\n")
	}
	return b.String()
}

type verifyInput struct {
	src, dst     *sql.DB
	srcStore     *store.Store
	dstPath, out string
	schema       map[string][]string
	baseline     map[string]int
	mapping      *mapping
	terms        []term
}

const maxProblems = 10

type checker struct {
	name     string
	problems []string
	total    int
}

func (c *checker) fail(format string, args ...any) {
	c.total++
	if len(c.problems) < maxProblems {
		c.problems = append(c.problems, fmt.Sprintf(format, args...))
	}
}

func (c *checker) result(detail string) Check {
	if c.total > maxProblems {
		c.problems = append(c.problems, fmt.Sprintf("… %d more", c.total-maxProblems))
	}
	return Check{Name: c.name, OK: c.total == 0, Detail: detail, Problems: c.problems}
}

func verify(ctx context.Context, in verifyInput) (*Report, error) {
	r := &Report{}
	if err := in.dst.QueryRowContext(ctx, "PRAGMA user_version").Scan(&r.SchemaVersion); err != nil {
		return nil, err
	}
	steps := []func(context.Context, verifyInput, *Report) error{
		checkIntegrity, checkCounts, checkSourceIDs, checkLogos, checkDecklists,
	}
	for _, step := range steps {
		if err := step(ctx, in, r); err != nil {
			return nil, err
		}
	}

	dstStore, err := store.Open(in.dstPath)
	if err != nil {
		return nil, err
	}
	defer dstStore.Close()
	for _, step := range []func(context.Context, verifyInput, *store.Store, *Report) error{
		checkStandings, checkKnockouts, checkElo, checkRostersAndMatches, checkAPI,
	} {
		if err := step(ctx, in, dstStore, r); err != nil {
			return nil, err
		}
	}
	finder := newLeakFinder(in.terms)
	if err := finder.scanDatabase(ctx, in.dst); err != nil {
		return nil, err
	}
	r.Leaks = append(r.Leaks, finder.report()...)
	sort.Strings(r.Leaks)
	return r, nil
}

func checkIntegrity(ctx context.Context, in verifyInput, r *Report) error {
	c := &checker{name: "integrity and foreign keys"}
	var ok string
	if err := in.dst.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&ok); err != nil {
		return err
	}
	if ok != "ok" {
		c.fail("integrity_check: %s", ok)
	}
	rows, err := in.dst.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, parent string
		var rowid sql.NullInt64
		var fk int
		if err := rows.Scan(&table, &rowid, &parent, &fk); err != nil {
			return err
		}
		c.fail("%s row %d points to a missing %s", table, rowid.Int64, parent)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	r.Checks = append(r.Checks, c.result(""))
	return nil
}

func checkCounts(ctx context.Context, in verifyInput, r *Report) error {
	c := &checker{name: "row counts"}
	srcCounts, err := countTables(ctx, in.src, in.schema)
	if err != nil {
		return err
	}
	dstCounts, err := countTables(ctx, in.dst, in.schema)
	if err != nil {
		return err
	}
	for _, t := range copyOrder {
		r.Tables = append(r.Tables, TableCount{Table: t, Source: srcCounts[t], Export: dstCounts[t]})
		if srcCounts[t] != dstCounts[t] {
			c.fail("%s: %d in the source, %d in the export", t, srcCounts[t], dstCounts[t])
		}
	}
	tables := make([]string, 0, len(excluded)+len(unsupported))
	for t := range excluded {
		tables = append(tables, t)
	}
	for t := range unsupported {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	for _, t := range tables {
		if t == "meta" {
			continue
		}
		if dstCounts[t] != in.baseline[t] {
			c.fail("uncopied table %s has %d rows, a fresh database %d", t, dstCounts[t], in.baseline[t])
		}
	}
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d tables copied, %d excluded, %d unsupported and empty",
		len(copyOrder), len(excluded), len(unsupported))))
	return nil
}

func checkSourceIDs(ctx context.Context, in verifyInput, r *Report) error {
	c := &checker{name: "no legacy source ids"}
	for t, cols := range in.schema {
		if !slices.Contains(cols, "source_id") {
			continue
		}
		var n int
		if err := in.dst.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %q WHERE source_id IS NOT NULL", t)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			c.fail("%s: %d rows keep source_id", t, n)
		}
	}
	r.Checks = append(r.Checks, c.result(""))
	return nil
}

func checkLogos(ctx context.Context, in verifyInput, r *Report) error {
	c := &checker{name: "fixture media"}
	rows, err := in.dst.QueryContext(ctx, "SELECT slug, logo_path FROM teams WHERE logo_path IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var slug, rel string
		if err := rows.Scan(&slug, &rel); err != nil {
			return err
		}
		n++
		if _, err := os.Stat(filepath.Join(in.out, filepath.FromSlash(rel))); err != nil {
			c.fail("logo of %s is missing", slug)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var photos int
	if err := in.dst.QueryRowContext(ctx, "SELECT COUNT(*) FROM players WHERE image_path IS NOT NULL").Scan(&photos); err != nil {
		return err
	}
	if photos > 0 {
		c.fail("%d players keep a photo", photos)
	}
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d fixture logos, no photos", n)))
	return nil
}

func checkStandings(ctx context.Context, in verifyInput, dst *store.Store, r *Report) error {
	c := &checker{name: "standings"}
	seasons, err := in.srcStore.Seasons(ctx)
	if err != nil {
		return err
	}
	rows := 0
	for _, se := range seasons {
		a, err := in.srcStore.Standings(ctx, se.ID)
		if err != nil {
			return err
		}
		b, err := dst.Standings(ctx, se.ID)
		if err != nil {
			return err
		}
		if len(a) != len(b) {
			c.fail("season %d: %d divisions, export %d", se.ID, len(a), len(b))
			continue
		}
		for i := range a {
			if a[i].Division != b[i].Division || len(a[i].Rows) != len(b[i].Rows) {
				c.fail("season %d: division %d differs in shape", se.ID, a[i].Division)
				continue
			}
			for j, x := range a[i].Rows {
				y := b[i].Rows[j]
				rows++
				same := y.Team.Slug == in.mapping.teamSlugs[x.Team.Slug] && x.Rank == y.Rank && x.Played == y.Played &&
					x.Wins == y.Wins && x.Draws == y.Draws && x.Losses == y.Losses && x.GameWins == y.GameWins &&
					x.GameLosses == y.GameLosses && x.Points == y.Points && x.PointDeduction == y.PointDeduction &&
					slices.Equal(x.Form, y.Form)
				if !same {
					c.fail("season %d division %d place %d differs (export: %s)", se.ID, a[i].Division, j+1, y.Team.Slug)
				}
			}
		}
	}
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d seasons, %d table rows", len(seasons), rows)))
	return nil
}

func checkKnockouts(ctx context.Context, in verifyInput, dst *store.Store, r *Report) error {
	c := &checker{name: "playoffs and relegations"}
	seasons, err := in.srcStore.Seasons(ctx)
	if err != nil {
		return err
	}
	n := 0
	for _, se := range seasons {
		a, err := in.srcStore.Knockouts(ctx, se.ID)
		if err != nil {
			return err
		}
		b, err := dst.Knockouts(ctx, se.ID)
		if err != nil {
			return err
		}
		if len(a) != len(b) {
			c.fail("season %d: %d knockout matches, export %d", se.ID, len(a), len(b))
			continue
		}
		for i, x := range a {
			y := b[i]
			n++
			same := x.ID == y.ID && x.Stage == y.Stage && x.Division == y.Division &&
				in.mapping.teamSlugs[x.TeamA.Slug] == y.TeamA.Slug && in.mapping.teamSlugs[x.TeamB.Slug] == y.TeamB.Slug &&
				equalPtr(x.ScheduledAt, y.ScheduledAt) && x.Published == y.Published && x.HasResult == y.HasResult &&
				x.GamesA == y.GamesA && x.GamesB == y.GamesB && x.Deciders == y.Deciders && x.Winner() == y.Winner()
			if !same {
				c.fail("season %d: match %d (%s) differs", se.ID, y.ID, y.Stage)
			}
		}
	}
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d matches", n)))
	return nil
}

func equalPtr(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func checkElo(ctx context.Context, in verifyInput, dst *store.Store, r *Report) error {
	c := &checker{name: "ELO games and players"}
	seasons, err := in.srcStore.Seasons(ctx)
	if err != nil {
		return err
	}
	games := 0
	for _, se := range seasons {
		cfg, err := in.srcStore.EloSettings(ctx, se.ID)
		if err != nil {
			return err
		}
		a, err := in.srcStore.EloGames(ctx, se.ID, cfg.IncludesPlayoffs)
		if err != nil {
			return err
		}
		b, err := dst.EloGames(ctx, se.ID, cfg.IncludesPlayoffs)
		if err != nil {
			return err
		}
		if len(a) != len(b) {
			c.fail("season %d: %d games, export %d", se.ID, len(a), len(b))
			continue
		}
		for i, x := range a {
			y := b[i]
			games++
			if in.mapping.playerIDs[x.PlayerA] != y.PlayerA || in.mapping.playerIDs[x.PlayerB] != y.PlayerB || x.Winner != y.Winner {
				c.fail("season %d: game %d differs", se.ID, i+1)
			}
		}
		pa, err := in.srcStore.SeasonPlayers(ctx, se.ID, cfg.IncludesPlayoffs)
		if err != nil {
			return err
		}
		pb, err := dst.SeasonPlayers(ctx, se.ID, cfg.IncludesPlayoffs)
		if err != nil {
			return err
		}
		if len(pa) != len(pb) {
			c.fail("season %d: %d players, export %d", se.ID, len(pa), len(pb))
			continue
		}
		for i, x := range pa {
			y := pb[i]
			if in.mapping.playerIDs[x.ID] != y.ID || in.mapping.teamSlugs[x.Team.Slug] != y.Team.Slug ||
				x.Division != y.Division || x.Qualifier != y.Qualifier {
				c.fail("season %d: player %s differs", se.ID, y.Slug)
			}
		}
	}
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d games in replay order", games)))
	return nil
}

// checkRostersAndMatches compares rosters with captains, and every match's
// date, teams and result, through the id mapping.
func checkRostersAndMatches(ctx context.Context, in verifyInput, _ *store.Store, r *Report) error {
	c := &checker{name: "rosters, captains, match dates and results"}
	m := in.mapping
	team := func(v int64) int64 { return m.teamIDs[v] }
	player := func(v int64) int64 { return m.playerIDs[v] }
	same := func(v int64) int64 { return v }
	queries := []struct {
		name, sql string
		maps      []func(int64) int64
	}{
		{"rosters", "SELECT season_id, player_id, team_id, role FROM rosters", []func(int64) int64{same, player, team}},
		{"season teams", "SELECT season_id, team_id, division, is_qualifier FROM season_teams", []func(int64) int64{same, team, same, same}},
		{"matches", `SELECT id, season_id, team_a, team_b, COALESCE(matchday_id, 0), stage, COALESCE(scheduled_at, ''),
			published, has_result, COALESCE(score_a, -1), COALESCE(score_b, -1) FROM matches`,
			[]func(int64) int64{same, same, team, team, same}},
		{"pairings", "SELECT match_id, table_no, COALESCE(player_a, 0), COALESCE(player_b, 0), COALESCE(ink_a, ''), COALESCE(ink_b, '') FROM pairings",
			[]func(int64) int64{same, same, nullable(player), nullable(player)}},
		{"games", "SELECT match_id, table_no, game_no, winner, awarded, overtime FROM games", []func(int64) int64{same, same, same}},
	}
	for _, q := range queries {
		a, err := tuples(ctx, in.src, q.sql, q.maps)
		if err != nil {
			return err
		}
		b, err := tuples(ctx, in.dst, q.sql, nil)
		if err != nil {
			return err
		}
		if !slices.Equal(a, b) {
			diff := 0
			for i := range min(len(a), len(b)) {
				if a[i] != b[i] {
					diff++
				}
			}
			c.fail("%s: %d rows differ (%d source, %d export)", q.name, diff+abs(len(a)-len(b)), len(a), len(b))
		}
	}
	r.Checks = append(r.Checks, c.result(""))
	return nil
}

func nullable(f func(int64) int64) func(int64) int64 {
	return func(v int64) int64 {
		if v == 0 {
			return 0
		}
		return f(v)
	}
}

func abs(n int) int { return max(n, -n) }

// tuples renders each row sorted; maps[i] remaps column i's ids.
func tuples(ctx context.Context, db *sql.DB, query string, maps []func(int64) int64) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	var out []string
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		parts := make([]string, len(cols))
		for i, v := range vals {
			if i < len(maps) {
				if n, ok := v.(int64); ok {
					v = maps[i](n)
				}
			}
			parts[i] = fmt.Sprint(v)
		}
		out = append(out, strings.Join(parts, "|"))
	}
	sort.Strings(out)
	return out, rows.Err()
}

type endpoint struct{ src, dst string }

var globalEndpoints = []string{"/api/teams", "/api/players/index", "/api/public/site", "/api/public/recap",
	"/api/public/decklists-status", "/api/public/postseason", "/api/public/matches", "/api/public/elo",
	"/api/public/stats", "/api/public/decks", "/api/public/news", "/calendar.ics"}

// checkAPI requests every public page's data from the source and the export:
// both must answer alike, and the export's answers are scanned for leaks.
func checkAPI(ctx context.Context, in verifyInput, dst *store.Store, r *Report) error {
	c := &checker{name: "public API parity"}
	eps, err := endpoints(ctx, in)
	if err != nil {
		return err
	}
	finder := newLeakFinder(in.terms)
	failing, logos := 0, 0
	// The API logs a failed request with its path and error, which for the
	// source hold real slugs and values: only the count may reach the output.
	logged := withholdLog(func() {
		srcAPI := api.New(in.srcStore, "https://source.invalid")
		defer srcAPI.Close()
		dstAPI := api.New(dst, "https://staging.invalid").WithDataDir(in.out)
		defer dstAPI.Close()
		for _, ep := range eps {
			a := get(ctx, srcAPI, ep.src)
			b := get(ctx, dstAPI, ep.dst)
			if a.Code != b.Code {
				c.fail("%s: %d, source %d", ep.dst, b.Code, a.Code)
			}
			if a.Code >= 500 || b.Code >= 500 {
				failing++
			}
			finder.scanJSON("api "+pattern(ep.dst), b.Body.Bytes())
		}
		for id := range in.mapping.logos {
			path := "/media/teams/" + in.mapping.teams[id].Slug
			if res := get(ctx, dstAPI, path); res.Code != http.StatusOK {
				c.fail("%s: %d", path, res.Code)
			}
			logos++
		}
	})
	if failing > 0 {
		c.fail("%d requests failed with a server error", failing)
	}
	if logged > 0 {
		c.fail("the API logged %d lines, withheld because they may hold source values", logged)
	}
	r.Leaks = append(r.Leaks, finder.report()...)
	r.Checks = append(r.Checks, c.result(fmt.Sprintf("%d requests, %d logos", len(eps), logos)))
	return nil
}

func get(ctx context.Context, h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return rec
}

// pattern names an endpoint without its slug or id, so a leak report groups
// by page type.
func pattern(p string) string {
	parts := strings.Split(strings.SplitN(p, "?", 2)[0], "/")
	for i, s := range parts {
		if i >= 3 && (strings.HasPrefix(s, "testspieler-") || strings.Contains(s, "-") || isNumber(s)) {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func endpoints(ctx context.Context, in verifyInput) ([]endpoint, error) {
	var out []endpoint
	both := func(p string) { out = append(out, endpoint{p, p}) }
	for _, p := range globalEndpoints {
		both(p)
	}
	seasons, err := intList(ctx, in.src, "SELECT id FROM seasons ORDER BY id")
	if err != nil {
		return nil, err
	}
	for _, s := range seasons {
		for _, p := range []string{"/api/public/postseason", "/api/public/matches", "/api/public/elo",
			"/api/public/stats", "/api/public/decks", "/api/teams"} {
			both(fmt.Sprintf("%s?season=%d", p, s))
		}
		divs, err := intList(ctx, in.src, "SELECT DISTINCT division FROM season_teams WHERE season_id = ? ORDER BY 1", s)
		if err != nil {
			return nil, err
		}
		for _, d := range divs {
			both(fmt.Sprintf("/api/table/%d?season=%d", d, s))
		}
	}
	matches, err := intList(ctx, in.src, "SELECT id FROM matches ORDER BY id")
	if err != nil {
		return nil, err
	}
	for _, id := range matches {
		both(fmt.Sprintf("/api/public/match/%d", id))
	}
	decks, err := intList(ctx, in.src, "SELECT id FROM deck_submissions ORDER BY id")
	if err != nil {
		return nil, err
	}
	for _, id := range decks {
		both(fmt.Sprintf("/api/public/deck/%d", id))
	}
	slugs := func(m map[string]string, prefix string) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, endpoint{prefix + k, prefix + m[k]})
		}
	}
	slugs(in.mapping.teamSlugs, "/api/public/team/")
	slugs(in.mapping.playerSlugs, "/api/player/")
	return out, nil
}

func intList(ctx context.Context, db *sql.DB, query string, args ...any) ([]int64, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func writeManifest(out string, r *Report) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, manifestName), append(data, '\n'), 0o644)
}
