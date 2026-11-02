package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// migrate applies migrations/NNN_*.sql in order; PRAGMA user_version records how many ran.
// Foreign keys are off while a migration runs, so table rebuilds (DROP + RENAME) don't
// cascade-delete rows; foreign_key_check then verifies the result before commit.
func (s *Store) migrate() error {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	var applied int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		return err
	}
	if applied > len(names) {
		return fmt.Errorf("database has %d migrations applied, this build only knows %d", applied, len(names))
	}
	if applied == len(names) {
		return nil
	}

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	for i := applied; i < len(names); i++ {
		if err := applyMigration(ctx, conn, names[i], i+1); err != nil {
			return fmt.Errorf("%s: %w", names[i], err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, conn *sql.Conn, name string, version int) error {
	body, err := migrations.ReadFile(name)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	violation := rows.Next()
	rows.Close()
	if violation {
		return fmt.Errorf("leaves foreign key violations")
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}

type Season struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s *Store) CurrentSeason() (Season, bool, error) {
	var se Season
	err := s.db.QueryRow("SELECT id, name FROM seasons WHERE is_current").Scan(&se.ID, &se.Name)
	if err == sql.ErrNoRows {
		return se, false, nil
	}
	return se, err == nil, err
}

type DivisionTable struct {
	Division int           `json:"division"`
	Rows     []StandingRow `json:"rows"`
}

func (s *Store) Standings(seasonID int64) ([]DivisionTable, error) {
	teamRows, err := s.db.Query(`
		SELECT st.division, t.slug, t.name
		FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ?`, seasonID)
	if err != nil {
		return nil, err
	}
	defer teamRows.Close()
	teams := map[int][]Team{}
	for teamRows.Next() {
		var div int
		var t Team
		if err := teamRows.Scan(&div, &t.Slug, &t.Name); err != nil {
			return nil, err
		}
		teams[div] = append(teams[div], t)
	}
	if err := teamRows.Err(); err != nil {
		return nil, err
	}

	resultRows, err := s.db.Query(`
		SELECT sa.division, ta.slug, tb.slug,
		       COALESCE(m.score_a, COUNT(CASE WHEN g.winner = 'a' THEN 1 END)),
		       COALESCE(m.score_b, COUNT(CASE WHEN g.winner = 'b' THEN 1 END))
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		LEFT JOIN games g ON g.match_id = m.id
		WHERE m.season_id = ? AND m.has_result AND m.published AND NOT m.is_playoff
		  AND sa.division = sb.division
		GROUP BY m.id`, seasonID)
	if err != nil {
		return nil, err
	}
	defer resultRows.Close()
	results := map[int][]MatchResult{}
	for resultRows.Next() {
		var div int
		var r MatchResult
		if err := resultRows.Scan(&div, &r.TeamA, &r.TeamB, &r.GamesA, &r.GamesB); err != nil {
			return nil, err
		}
		results[div] = append(results[div], r)
	}
	if err := resultRows.Err(); err != nil {
		return nil, err
	}

	divs := make([]int, 0, len(teams))
	for d := range teams {
		divs = append(divs, d)
	}
	sort.Ints(divs)
	tables := make([]DivisionTable, 0, len(divs))
	for _, d := range divs {
		tables = append(tables, DivisionTable{Division: d, Rows: ComputeStandings(teams[d], results[d])})
	}
	return tables, nil
}
