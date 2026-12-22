package store

import (
	"context"
	"database/sql"
)

// CopyTo writes a consistent copy of the database to path, which must not exist.
func (s *Store) CopyTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// HasDemoSeed is whether the demo seed filled the database (see SeedDemo).
func (s *Store) HasDemoSeed(ctx context.Context) (bool, error) { return DemoSeeded(ctx, s.db) }

type DemoLogin struct {
	Name, Email, Password string
	// The test group it belongs to; "" outside of one.
	Group string
}

// DemoLogins are the demo seed's accounts that can still log in; none in a
// database the seed didn't fill.
func (s *Store) DemoLogins(ctx context.Context) ([]DemoLogin, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.name, a.email, j.value ->> 'password', coalesce(j.value ->> 'group', '')
		FROM meta m, json_each(m.value) j JOIN accounts a ON a.email = j.value ->> 'email'
		WHERE m.key = 'demo_logins' AND a.disabled_at IS NULL AND EXISTS (SELECT 1 FROM meta WHERE key = ?)
		ORDER BY j.key`, demoMarker)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DemoLogin
	for rows.Next() {
		var l DemoLogin
		if err := rows.Scan(&l.Name, &l.Email, &l.Password, &l.Group); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DemoSeeded is HasDemoSeed inside a transaction (a *sql.Tx is a Querier).
func DemoSeeded(ctx context.Context, q Querier) (bool, error) {
	var demo bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM meta WHERE key = ?)", demoMarker).Scan(&demo)
	return demo, err
}
