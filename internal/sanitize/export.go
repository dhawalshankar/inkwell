package sanitize

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"inkwell/internal/store"
)

type Options struct {
	// Source is the database with real data. It is only read.
	Source string
	// Out is the directory the export becomes, a DATA_DIR for staging. It
	// must not exist yet, or be empty.
	Out string
	// Seed picks the synthetic team names; the same source and seed give the
	// same export.
	Seed uint64
	// WorkDir holds a private snapshot of the source while the export runs
	// (default: the system's temporary directory). It is removed afterwards.
	WorkDir string
	// KeepFailed keeps an export whose checks failed, for a local look.
	KeepFailed bool
	Log        func(format string, args ...any)
}

// ErrDemoSource refuses a database the demo seed filled: its fixtures must
// never be mixed into historical data.
var ErrDemoSource = errors.New("source is a demo database (meta.demo_seed)")

// ErrUnsupportedData refuses a source with season 4 (dach2027) data the
// export can't carry over yet, rather than dropping its results.
var ErrUnsupportedData = errors.New("source holds season 4 data the export doesn't support yet")

// Export writes a sanitized copy of opts.Source to opts.Out and checks it.
// A report that Failed means the export was removed (unless KeepFailed).
func Export(ctx context.Context, opts Options) (*Report, error) {
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if err := checkOut(opts.Out); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(opts.WorkDir, "inkwell-export-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	logf("snapshotting the source")
	snapshot := filepath.Join(work, "source.db")
	if err := snapshotSource(ctx, opts.Source, snapshot); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	srcStore, err := store.Open(snapshot)
	if err != nil {
		return nil, fmt.Errorf("source: %w", err)
	}
	defer srcStore.Close()
	if demo, err := srcStore.HasDemoSeed(ctx); err != nil {
		return nil, err
	} else if demo {
		return nil, ErrDemoSource
	}
	src, err := sql.Open("sqlite", dsn(snapshot, ""))
	if err != nil {
		return nil, err
	}
	defer src.Close()
	schema, err := readSchema(ctx, src)
	if err != nil {
		return nil, err
	}
	if problems := checkPolicy(schema); len(problems) > 0 {
		return nil, fmt.Errorf("the export policy doesn't cover this schema:\n  %s", strings.Join(problems, "\n  "))
	}
	if problems, err := unsupportedData(ctx, src); err != nil {
		return nil, err
	} else if len(problems) > 0 {
		return nil, fmt.Errorf("%w:\n  %s", ErrUnsupportedData, strings.Join(problems, "\n  "))
	}

	if err := os.MkdirAll(opts.Out, 0o700); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok && !opts.KeepFailed {
			removeExport(opts.Out)
		}
	}()
	dstPath := filepath.Join(opts.Out, "inkwell.db")
	fresh, err := store.Open(dstPath)
	if err != nil {
		return nil, err
	}
	fresh.Close()
	dst, err := sql.Open("sqlite", dsn(dstPath, ""))
	if err != nil {
		return nil, err
	}
	defer dst.Close()
	defaultCategories, err := categoryNames(ctx, dst)
	if err != nil {
		return nil, err
	}
	baseline, err := countTables(ctx, dst, schema)
	if err != nil {
		return nil, err
	}

	logf("building synthetic identities")
	terms, err := leakTerms(ctx, src)
	if err != nil {
		return nil, err
	}
	m, err := buildMapping(ctx, src, opts.Seed, terms)
	if err != nil {
		return nil, err
	}
	m.defaultCategories = defaultCategories
	scanTerms, appTerms, err := appVocabulary(ctx, work, terms)
	if err != nil {
		return nil, err
	}
	if err := m.writeLogos(opts.Out); err != nil {
		return nil, err
	}

	logf("copying %d tables", len(copyOrder))
	if err := copyTables(ctx, src, dst, schema, m); err != nil {
		return nil, err
	}

	logf("checking the export")
	report, err := verify(ctx, verifyInput{
		src: src, dst: dst, srcStore: srcStore, dstPath: dstPath, out: opts.Out,
		schema: schema, baseline: baseline, mapping: m, terms: scanTerms,
	})
	if err != nil {
		return nil, err
	}
	report.Seed, report.LeakTerms, report.AppTerms = opts.Seed, len(scanTerms), appTerms
	// One self-contained file to hand over; staging's store.Open turns WAL back on.
	if _, err := dst.ExecContext(ctx, "PRAGMA journal_mode = DELETE"); err != nil {
		return nil, err
	}
	if err := dst.Close(); err != nil {
		return nil, err
	}
	if !report.Failed() {
		if err := writeManifest(opts.Out, report); err != nil {
			return nil, err
		}
		ok = true
	}
	return report, nil
}

func dsn(path, params string) string {
	d := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)"
	if params != "" {
		d += "&" + params
	}
	return d
}

func checkOut(out string) error {
	if out == "" {
		return errors.New("no output directory")
	}
	entries, err := os.ReadDir(out)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s isn't empty; the export goes into a new directory", out)
	}
	return nil
}

// removeExport deletes only what Export writes, never the directory's
// other contents.
func removeExport(out string) {
	for _, name := range []string{"inkwell.db", "inkwell.db-wal", "inkwell.db-shm", manifestName} {
		os.Remove(filepath.Join(out, name))
	}
	os.RemoveAll(filepath.Join(out, "uploads"))
	os.Remove(out)
}

// snapshotSource copies the source through a read-only connection, so the
// source file is never written, not even by migrations.
func snapshotSource(ctx context.Context, source, snapshot string) error {
	if _, err := os.Stat(source); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", dsn(source, "mode=ro"))
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", snapshot)
	return err
}

// readSchema lists each table's columns, without generated ones.
func readSchema(ctx context.Context, db *sql.DB) (map[string][]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, t := range tables {
		cols, err := columns(ctx, db, t)
		if err != nil {
			return nil, err
		}
		out[t] = cols
	}
	return out, nil
}

func columns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT name FROM pragma_table_info(?) ORDER BY cid", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func primaryKey(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("%q", c))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("table %s has no primary key to order by", table)
	}
	return out, rows.Err()
}

// unsupportedData lists what in the source the export would lose: rows in
// unsupported tables, and seasons, matches, tournaments or matchday windows
// set up for the dach2027 format or its calendar.
func unsupportedData(ctx context.Context, src *sql.DB) ([]string, error) {
	tables := make([]string, 0, len(unsupported))
	for t := range unsupported {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	var problems []string
	for _, t := range tables {
		var n int
		if err := src.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %q", t)).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			problems = append(problems, fmt.Sprintf("%s has %d rows (%s)", t, n, unsupported[t]))
		}
	}
	for _, q := range []struct{ what, query string }{
		{"seasons not in the legacy format", "SELECT COUNT(*) FROM seasons WHERE competition_format <> 'legacy'"},
		{"matches not in the legacy format", "SELECT COUNT(*) FROM matches WHERE coalesce(competition_format, 'legacy') <> 'legacy'"},
		{"tournaments not in the legacy format", "SELECT COUNT(*) FROM tournaments WHERE coalesce(competition_format, 'legacy') <> 'legacy'"},
		{"tournaments rated for a season's ELO", "SELECT COUNT(*) FROM tournaments WHERE rating_season_id IS NOT NULL"},
		{"matchdays laid out by a season calendar", "SELECT COUNT(*) FROM matchdays WHERE report_by IS NOT NULL OR extended_by IS NOT NULL"},
	} {
		var n int
		if err := src.QueryRowContext(ctx, q.query).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			problems = append(problems, fmt.Sprintf("%d %s", n, q.what))
		}
	}
	return problems, nil
}

func countTables(ctx context.Context, db *sql.DB, schema map[string][]string) (map[string]int, error) {
	out := map[string]int{}
	for t := range schema {
		var n int
		if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %q", t)).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}

func copyTables(ctx context.Context, src, dst *sql.DB, schema map[string][]string, m *mapping) error {
	conn, err := dst.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range copyOrder {
		if err := copyTable(ctx, src, tx, table, schema[table], m); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	var synced sql.NullInt64
	err = src.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'cards_synced_at'").Scan(&synced)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if synced.Valid {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES ('cards_synced_at', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, synced.Int64); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES ('sanitized_export', 1)
		ON CONFLICT (key) DO UPDATE SET value = 1`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	return err
}

func copyTable(ctx context.Context, src *sql.DB, tx *sql.Tx, table string, cols []string, m *mapping) error {
	rules := copied[table]
	pk, err := primaryKey(ctx, src, table)
	if err != nil {
		return err
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = fmt.Sprintf("%q", c)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %q", table)); err != nil {
		return err
	}
	insert, err := tx.PrepareContext(ctx, fmt.Sprintf("INSERT INTO %q (%s) VALUES (%s)",
		table, strings.Join(quoted, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ")))
	if err != nil {
		return err
	}
	defer insert.Close()
	rows, err := src.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %q ORDER BY %s",
		strings.Join(quoted, ", "), table, strings.Join(pk, ", ")))
	if err != nil {
		return err
	}
	defer rows.Close()
	idCol := -1
	for i, c := range cols {
		if c == "id" {
			idCol = i
		}
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		var rowID int64
		if idCol >= 0 {
			rowID, _ = vals[idCol].(int64)
		}
		out := make([]any, len(cols))
		for i, c := range cols {
			v, err := m.apply(rules[c], rowID, vals[i])
			if err != nil {
				return fmt.Errorf("%s: %w", c, err)
			}
			out[i] = v
		}
		if _, err := insert.ExecContext(ctx, out...); err != nil {
			return err
		}
	}
	return rows.Err()
}

type mapping struct {
	teamIDs, playerIDs map[int64]int64
	teams, players     map[int64]identity
	// Original team id → fixture logo path, for teams that had a logo.
	logos     map[int64]string
	logoFiles map[string][]byte
	// Warning category names the migrations write; others are custom.
	defaultCategories map[string]bool
	// Original slug → synthetic slug, for the checks.
	teamSlugs, playerSlugs map[string]string
}

func buildMapping(ctx context.Context, src *sql.DB, seed uint64, terms []term) (*mapping, error) {
	teams, logoIDs, err := originals(ctx, src, "SELECT id, name, slug, logo_path IS NOT NULL FROM teams")
	if err != nil {
		return nil, err
	}
	players, _, err := originals(ctx, src, "SELECT id, name, slug, 0 FROM players")
	if err != nil {
		return nil, err
	}
	avoid := make([]string, len(terms))
	for i, t := range terms {
		avoid[i] = t.text
	}
	m := &mapping{teamSlugs: map[string]string{}, playerSlugs: map[string]string{}, logos: map[int64]string{}, logoFiles: map[string][]byte{}}
	if m.teams, err = teamIdentities(teams, seed, avoid); err != nil {
		return nil, err
	}
	m.players = playerIdentities(players)
	m.teamIDs = denseIDs(ids(teams))
	m.playerIDs = denseIDs(ids(players))
	for _, t := range teams {
		m.teamSlugs[t.Slug] = m.teams[t.ID].Slug
	}
	for _, p := range players {
		m.playerSlugs[p.Slug] = m.players[p.ID].Slug
	}
	for _, id := range logoIDs {
		rel, data, err := fixtureLogo(m.teams[id])
		if err != nil {
			return nil, err
		}
		m.logos[id] = rel
		m.logoFiles[rel] = data
	}
	return m, nil
}

func originals(ctx context.Context, db *sql.DB, query string) ([]original, []int64, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []original
	var flagged []int64
	for rows.Next() {
		var o original
		var flag bool
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &flag); err != nil {
			return nil, nil, err
		}
		out = append(out, o)
		if flag {
			flagged = append(flagged, o.ID)
		}
	}
	return out, flagged, rows.Err()
}

func ids(list []original) []int64 {
	out := make([]int64, len(list))
	for i, o := range list {
		out[i] = o.ID
	}
	return out
}

func (m *mapping) apply(r rule, rowID int64, v any) (any, error) {
	switch r {
	case keep:
		return v, nil
	case null:
		return nil, nil
	case empty:
		return "", nil
	case teamRef:
		return remap(m.teamIDs, v, "team")
	case playerRef:
		return remap(m.playerIDs, v, "player")
	case teamName:
		return m.teams[rowID].Name, nil
	case teamSlug:
		return m.teams[rowID].Slug, nil
	case teamShort:
		return m.teams[rowID].Short, nil
	case teamLogo:
		if v == nil {
			return nil, nil
		}
		return m.logos[rowID], nil
	case playerName:
		return m.players[rowID].Name, nil
	case playerSlug:
		return m.players[rowID].Slug, nil
	case tournamentReport:
		return sanitizeReport(v)
	case tournamentName:
		return fmt.Sprintf("Turnier %d", rowID), nil
	case tournamentSlug:
		return fmt.Sprintf("turnier-%d", rowID), nil
	case legacyFormat:
		if v == nil || v == "legacy" {
			return v, nil
		}
		return nil, ErrUnsupportedData
	case seasonName, categoryName, decklist:
		return m.applyPrivacy(r, rowID, v)
	case mustBeNull:
		if v == nil {
			return nil, nil
		}
		return nil, ErrUnsupportedData
	}
	return nil, fmt.Errorf("no rule %d", r)
}

func remap(ids map[int64]int64, v any, what string) (any, error) {
	if v == nil {
		return nil, nil
	}
	id, ok := v.(int64)
	if !ok {
		return nil, fmt.Errorf("a %s id is a %T, not an integer", what, v)
	}
	n, ok := ids[id]
	if !ok {
		return nil, fmt.Errorf("%s %d doesn't exist", what, id)
	}
	return n, nil
}

// sanitizeReport keeps a tournament result report's score and drops who sent it.
func sanitizeReport(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	var s string
	switch v := v.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return nil, fmt.Errorf("report %T isn't text", v)
	}
	var r struct {
		GamesA          int    `json:"gamesA"`
		GamesB          int    `json:"gamesB"`
		IntentionalDraw bool   `json:"intentionalDraw"`
		By              *int64 `json:"by"`
		At              string `json:"at"`
	}
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return nil, fmt.Errorf("report: %w", err)
	}
	r.By = nil
	out, err := json.Marshal(r)
	return string(out), err
}

func (m *mapping) writeLogos(out string) error {
	paths := make([]string, 0, len(m.logoFiles))
	for p := range m.logoFiles {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		full := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, m.logoFiles[rel], 0o644); err != nil {
			return err
		}
	}
	return nil
}
