package store

import (
	"context"
	"database/sql"

	"inkwell/internal/league"
)

// RosterSpot is a player on a team's roster in one season.
type RosterSpot struct {
	Season     Season
	Team       league.Team
	TeamShort  *string
	Division   int
	RosterRole string
}

type PlayerListing struct {
	Player
	Role *string
	RosterSpot
}

// seasonRosters is who is on a team's roster in each season: the legacy
// rosters, and the running memberships of dach2027 seasons, which know no
// captain or substitutes.
const seasonRosters = `(SELECT season_id, team_id, player_id, role FROM rosters
	WHERE season_id NOT IN (SELECT id FROM seasons WHERE competition_format = 'dach2027')
	UNION ALL SELECT season_id, team_id, player_id, 'player' FROM roster_memberships WHERE left_at IS NULL)`

// Players lists a season's rostered players by name.
func (s *Store) Players(ctx context.Context, seasonID int64) ([]PlayerListing, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pl.slug, pl.name, pl.nickname, `+shownPhoto+`, pl.role,
		       t.slug, t.name, t.logo_path IS NOT NULL, t.short, st.division, r.role
		FROM `+seasonRosters+` r
		JOIN players pl ON pl.id = r.player_id
		JOIN teams t ON t.id = r.team_id
		JOIN season_teams st ON st.season_id = r.season_id AND st.team_id = r.team_id
		WHERE r.season_id = ?
		ORDER BY lower(pl.name), pl.slug`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlayerListing{}
	for rows.Next() {
		var p PlayerListing
		err := rows.Scan(&p.Slug, &p.Name, &p.Nickname, &p.Photo, &p.Role,
			&p.Team.Slug, &p.Team.Name, &p.Team.HasLogo, &p.TeamShort, &p.Division, &p.RosterRole)
		if err != nil {
			return nil, err
		}
		p.Season.ID = seasonID
		out = append(out, p)
	}
	return out, rows.Err()
}

type PlayerProfile struct {
	Player
	Role *string
	// Newest season first.
	History []RosterSpot
}

// PlayerProfile is nil if no player has this slug or the slug's alias target.
// A player with the slug itself wins over the alias: until the importer merges
// them, the old player still has its own rows.
func (s *Store) PlayerProfile(ctx context.Context, slug string) (*PlayerProfile, error) {
	p := &PlayerProfile{History: []RosterSpot{}}
	var id int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id, slug, name, nickname, `+shownPhoto+`, role FROM players pl
		WHERE slug = ?1 OR slug = (SELECT slug FROM player_aliases WHERE alias = ?1)
		ORDER BY slug = ?1 DESC LIMIT 1`, slug).
		Scan(&id, &p.Slug, &p.Name, &p.Nickname, &p.Photo, &p.Role)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.name, s.is_current, s.competition_format IS 'dach2027', s.playoff_divisions, s.direct_moves,
		       t.slug, t.name, t.logo_path IS NOT NULL, t.short, st.division, r.role
		FROM `+seasonRosters+` r
		JOIN seasons s ON s.id = r.season_id
		JOIN teams t ON t.id = r.team_id
		JOIN season_teams st ON st.season_id = r.season_id AND st.team_id = r.team_id
		WHERE r.player_id = ?
		ORDER BY s.starts_on DESC, s.id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h RosterSpot
		err := rows.Scan(&h.Season.ID, &h.Season.Name, &h.Season.Current, &h.Season.DACH, &h.Season.Rules.PlayoffDivisions,
			&h.Season.Rules.DirectMoves, &h.Team.Slug, &h.Team.Name, &h.Team.HasLogo, &h.TeamShort, &h.Division, &h.RosterRole)
		if err != nil {
			return nil, err
		}
		p.History = append(p.History, h)
	}
	return p, rows.Err()
}
