package store

import (
	"context"
	"strconv"
)

// AdminEdits is what admins changed in imported rows, which an import run keeps
// (migration 006).
type AdminEdits struct {
	// By source_id.
	Teams   map[string]EditedTeam
	Players map[string]string
	// Seasons whose settings, team entries or rosters an admin changed.
	Seasons map[int64]bool
}

type EditedTeam struct{ Slug, Name string }

func (s *Store) AdminEdits(ctx context.Context) (AdminEdits, error) {
	e := AdminEdits{Teams: map[string]EditedTeam{}, Players: map[string]string{}, Seasons: map[int64]bool{}}
	rows, err := s.db.QueryContext(ctx, `
		SELECT 't', source_id, slug, name FROM teams WHERE edited_at IS NOT NULL AND source_id IS NOT NULL
		UNION ALL SELECT 'p', source_id, slug, '' FROM players WHERE edited_at IS NOT NULL AND source_id IS NOT NULL
		UNION ALL SELECT 's', id, '', '' FROM seasons WHERE edited_at IS NOT NULL
		UNION ALL SELECT 's', season_id, '', '' FROM season_teams WHERE edited_at IS NOT NULL OR roster_edited_at IS NOT NULL`)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, key, slug, name string
		if err := rows.Scan(&kind, &key, &slug, &name); err != nil {
			return e, err
		}
		switch kind {
		case "t":
			e.Teams[key] = EditedTeam{slug, name}
		case "p":
			e.Players[key] = slug
		case "s":
			id, err := strconv.ParseInt(key, 10, 64)
			if err != nil {
				return e, err
			}
			e.Seasons[id] = true
		}
	}
	return e, rows.Err()
}
