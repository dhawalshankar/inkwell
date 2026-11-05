package store

import "context"

// CopyTo writes a consistent copy of the database to path, which must not exist.
func (s *Store) CopyTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// HasDemoSeed is whether the demo seed filled the database (see SeedDemo).
func (s *Store) HasDemoSeed(ctx context.Context) (bool, error) {
	var demo bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM meta WHERE key = ?)", demoMarker).Scan(&demo)
	return demo, err
}
