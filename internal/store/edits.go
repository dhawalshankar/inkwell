package store

import (
	"context"
	"database/sql"
)

// AdminEdits is what admins changed in imported rows, which an import run keeps
// (migration 006).
type AdminEdits struct {
	Teams []EditedTeam
	// By source_id.
	Players map[string]string
	// Seasons whose settings, or a team's entry in which, an admin changed.
	Settings, Entries map[int64]bool
	// By season: the teams whose roster an admin changed, and the slugs of the
	// players on those rosters.
	RosterTeams   map[int64][]EditedTeam
	RosterPlayers map[int64]map[string]bool
}

type EditedTeam struct{ SourceID, Slug, Name string }

func (s *Store) AdminEdits(ctx context.Context) (AdminEdits, error) {
	e := AdminEdits{Players: map[string]string{}, Settings: map[int64]bool{}, Entries: map[int64]bool{},
		RosterTeams: map[int64][]EditedTeam{}, RosterPlayers: map[int64]map[string]bool{}}
	each := func(query string, dest []any, fn func()) error {
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				return err
			}
			fn()
		}
		return rows.Err()
	}
	var season int64
	var source sql.NullString
	var slug, name string
	var entry, roster bool
	err := each("SELECT source_id, slug, name FROM teams WHERE edited_at IS NOT NULL", []any{&source, &slug, &name}, func() {
		e.Teams = append(e.Teams, EditedTeam{source.String, slug, name})
	})
	if err == nil {
		err = each("SELECT source_id, slug FROM players WHERE edited_at IS NOT NULL AND source_id IS NOT NULL",
			[]any{&source, &slug}, func() { e.Players[source.String] = slug })
	}
	if err == nil {
		err = each("SELECT id FROM seasons WHERE edited_at IS NOT NULL", []any{&season}, func() { e.Settings[season] = true })
	}
	if err == nil {
		err = each(`SELECT st.season_id, st.edited_at IS NOT NULL, st.roster_edited_at IS NOT NULL, t.source_id, t.slug, t.name
			FROM season_teams st JOIN teams t ON t.id = st.team_id
			WHERE st.edited_at IS NOT NULL OR st.roster_edited_at IS NOT NULL`,
			[]any{&season, &entry, &roster, &source, &slug, &name}, func() {
				if entry {
					e.Entries[season] = true
				}
				if roster {
					e.RosterTeams[season] = append(e.RosterTeams[season], EditedTeam{source.String, slug, name})
				}
			})
	}
	if err == nil {
		err = each(`SELECT r.season_id, p.slug FROM rosters r JOIN players p ON p.id = r.player_id
			JOIN season_teams st ON st.season_id = r.season_id AND st.team_id = r.team_id
			WHERE st.roster_edited_at IS NOT NULL`, []any{&season, &slug}, func() {
			if e.RosterPlayers[season] == nil {
				e.RosterPlayers[season] = map[string]bool{}
			}
			e.RosterPlayers[season][slug] = true
		})
	}
	return e, err
}
