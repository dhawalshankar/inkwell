package store

import "context"

// The admin overview (/admin): what still needs doing, so an admin doesn't have
// to look through every section to find it.

// MinRoster and MaxRoster bound a team's playing members (Regelwerk §1.0:
// 5–8, and at most 10 people with manager and captain).
const (
	MinRoster = 5
	MaxRoster = 8
)

// Named is a team or player as the overview lists it.
type Named struct {
	ID   int64
	Slug string
	Name string
}

// ShortRoster is a team whose roster is below MinRoster.
type ShortRoster struct {
	Named
	Players int
}

// Overview is the overview's to-do lists. The season ones are for seasonID
// and empty when it is 0.
type Overview struct {
	// Photos stored without consent, so nobody sees them (all players).
	PhotosWithoutConsent []Named
	// Teams entered in the season without a logo.
	TeamsWithoutLogo []Named
	// Teams entered in the season with fewer than MinRoster on the roster.
	ShortRosters []ShortRoster
	// Numbers of the season's matchdays that lack a start or end date.
	MatchdaysWithoutDates []int
}

func (s *Store) Overview(ctx context.Context, seasonID int64) (Overview, error) {
	o := Overview{[]Named{}, []Named{}, []ShortRoster{}, []int{}}
	var err error
	if o.PhotosWithoutConsent, err = named(ctx, s.db, `
		SELECT id, slug, name FROM players
		WHERE image_path IS NOT NULL AND image_consent_at IS NULL
		ORDER BY lower(name), id`); err != nil {
		return o, err
	}
	if seasonID == 0 {
		return o, nil
	}
	if o.TeamsWithoutLogo, err = named(ctx, s.db, `
		SELECT t.id, t.slug, t.name FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? AND t.logo_path IS NULL
		ORDER BY st.division, t.sort_order, lower(t.name)`, seasonID); err != nil {
		return o, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name,
		       (SELECT count(*) FROM rosters r WHERE r.season_id = st.season_id AND r.team_id = t.id) AS n
		FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? AND n < ?
		ORDER BY st.division, t.sort_order, lower(t.name)`, seasonID, MinRoster)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var r ShortRoster
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name, &r.Players); err != nil {
			return o, err
		}
		o.ShortRosters = append(o.ShortRosters, r)
	}
	if err := rows.Err(); err != nil {
		return o, err
	}
	md, err := s.db.QueryContext(ctx, `
		SELECT no FROM matchdays WHERE season_id = ? AND (date_from IS NULL OR date_to IS NULL) ORDER BY no`, seasonID)
	if err != nil {
		return o, err
	}
	defer md.Close()
	for md.Next() {
		var no int
		if err := md.Scan(&no); err != nil {
			return o, err
		}
		o.MatchdaysWithoutDates = append(o.MatchdaysWithoutDates, no)
	}
	return o, md.Err()
}

func named(ctx context.Context, q querier, query string, args ...any) ([]Named, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Named{}
	for rows.Next() {
		var n Named
		if err := rows.Scan(&n.ID, &n.Slug, &n.Name); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
