package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrAliasChain = errors.New("an alias can't point at itself or another alias, or be another alias's target")
	ErrNoAlias    = errors.New("no such alias")
)

type PlayerAlias struct {
	Alias string
	Slug  string
	Note  *string
}

// AddAlias makes alias resolve to the canonical player slug, replacing an
// existing alias of that name. An empty note is stored as NULL.
func (s *Store) AddAlias(ctx context.Context, alias, slug, note string) error {
	if alias == slug {
		return fmt.Errorf("%s → %s: %w", alias, slug, ErrAliasChain)
	}
	return s.Write(ctx, func(tx *sql.Tx) error {
		var chained bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM player_aliases WHERE alias = ? OR slug = ?)`,
			slug, alias).Scan(&chained)
		if err != nil {
			return err
		}
		if chained {
			return fmt.Errorf("%s → %s: %w", alias, slug, ErrAliasChain)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO player_aliases (alias, slug, note) VALUES (?, ?, NULLIF(?, ''))
			ON CONFLICT (alias) DO UPDATE SET slug = excluded.slug, note = excluded.note`, alias, slug, note)
		return err
	})
}

func (s *Store) RemoveAlias(ctx context.Context, alias string) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM player_aliases WHERE alias = ?", alias)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return fmt.Errorf("%s: %w", alias, ErrNoAlias)
		}
		return nil
	})
}

func (s *Store) Aliases(ctx context.Context) (map[string]string, error) {
	list, err := s.AliasList(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, a := range list {
		out[a.Alias] = a.Slug
	}
	return out, nil
}

// AliasList is ordered by alias.
func (s *Store) AliasList(ctx context.Context) ([]PlayerAlias, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT alias, slug, note FROM player_aliases ORDER BY alias")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlayerAlias{}
	for rows.Next() {
		var a PlayerAlias
		if err := rows.Scan(&a.Alias, &a.Slug, &a.Note); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
