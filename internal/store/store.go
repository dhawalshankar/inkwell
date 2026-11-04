package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"

	"inkwell/internal/league"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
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

// Write runs fn in a transaction and bumps meta.data_version with it, so every
// committed change invalidates the ETags of public responses. Transactions start
// IMMEDIATE (see the DSN): a deferred one that reads before writing fails with
// SQLITE_BUSY instead of waiting when another writer commits in between.
func (s *Store) Write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE meta SET value = value + 1 WHERE key = 'data_version'")
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("bump data_version: %d rows, %v", n, err)
	}
	return tx.Commit()
}

var ErrNotEmpty = errors.New("database already has league data")

// Seed runs a fixture script, but only into a database without seasons or teams,
// so it can't mix fake data into a real league.
func (s *Store) Seed(ctx context.Context, script string) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var hasData bool
		err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM seasons) OR EXISTS (SELECT 1 FROM teams)").Scan(&hasData)
		if err != nil {
			return err
		}
		if hasData {
			return ErrNotEmpty
		}
		_, err = tx.ExecContext(ctx, script)
		return err
	})
}

func (s *Store) DataVersion(ctx context.Context) (int64, error) {
	var v int64
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'data_version'").Scan(&v)
	return v, err
}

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

func (s *Store) CurrentSeason(ctx context.Context) (Season, bool, error) {
	var se Season
	err := s.db.QueryRowContext(ctx, "SELECT id, name FROM seasons WHERE is_current").Scan(&se.ID, &se.Name)
	if err == sql.ErrNoRows {
		return se, false, nil
	}
	return se, err == nil, err
}

type DivisionTable struct {
	Division int                  `json:"division"`
	Rows     []league.StandingRow `json:"rows"`
}

func (s *Store) Standings(ctx context.Context, seasonID int64) ([]DivisionTable, error) {
	teamRows, err := s.db.QueryContext(ctx, `
		SELECT st.division, t.slug, t.name
		FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? AND NOT st.is_qualifier`, seasonID)
	if err != nil {
		return nil, err
	}
	defer teamRows.Close()
	teams := map[int][]league.Team{}
	for teamRows.Next() {
		var div int
		var t league.Team
		if err := teamRows.Scan(&div, &t.Slug, &t.Name); err != nil {
			return nil, err
		}
		teams[div] = append(teams[div], t)
	}
	if err := teamRows.Err(); err != nil {
		return nil, err
	}

	resultRows, err := s.db.QueryContext(ctx, `
		SELECT sa.division, ta.slug, tb.slug,
		       COALESCE(m.score_a, COUNT(CASE WHEN g.winner = 'a' THEN 1 END)),
		       COALESCE(m.score_b, COUNT(CASE WHEN g.winner = 'b' THEN 1 END))
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		LEFT JOIN games g ON g.match_id = m.id
		WHERE m.season_id = ? AND m.has_result AND m.published AND m.stage = 'regular'
		  AND sa.division = sb.division
		GROUP BY m.id`, seasonID)
	if err != nil {
		return nil, err
	}
	defer resultRows.Close()
	results := map[int][]league.MatchResult{}
	for resultRows.Next() {
		var div int
		var r league.MatchResult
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
		tables = append(tables, DivisionTable{Division: d, Rows: league.ComputeStandings(teams[d], results[d])})
	}
	return tables, nil
}
