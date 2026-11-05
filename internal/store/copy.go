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

type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DemoSeeded is HasDemoSeed inside a transaction (a *sql.Tx is a Querier).
func DemoSeeded(ctx context.Context, q Querier) (bool, error) {
	var demo bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM meta WHERE key = ?)", demoMarker).Scan(&demo)
	return demo, err
}
