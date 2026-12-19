package store

import "context"

// DachQualifierTournaments lists the dach2027 qualifiers rated for a season
// (tournaments.rating_season_id).
func (s *Store) DachQualifierTournaments(ctx context.Context, seasonID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM tournaments WHERE rating_season_id = ? AND competition_format = 'dach2027' ORDER BY id`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DachQualifierPlayers lists everyone named on a table of the current Bo3
// revision of a confirmed pairing of the qualifiers rated for seasonID, under
// the team of their first such pairing, so that a player who played only the
// qualifier can be ranked. Division is the team's in that season, 0 if the
// team isn't in it; Qualifier is always set.
func (s *Store) DachQualifierPlayers(ctx context.Context, seasonID int64) ([]SeasonPlayer, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH cur AS (
			SELECT s.id, s.pairing_id FROM qualifier_bo3_submissions s
			WHERE s.revision = (SELECT max(revision) FROM qualifier_bo3_submissions WHERE pairing_id = s.pairing_id)
		), sides AS (
			SELECT p.id AS pairing_id, r.started_at, qt.table_no, qt.player_a AS a, qt.player_b AS b,
			       pa.team_id AS team_a, pb.team_id AS team_b
			FROM tournaments t
			JOIN t_pairings p ON p.tournament_id = t.id
			JOIN rounds r ON r.tournament_id = p.tournament_id AND r.no = p.round_no
			JOIN cur ON cur.pairing_id = p.id
			JOIN qualifier_bo3_tables qt ON qt.submission_id = cur.id
			JOIN participants pa ON pa.id = p.a_participant
			JOIN participants pb ON pb.id = p.b_participant
			WHERE t.rating_season_id = ?1 AND t.competition_format = 'dach2027' AND p.status = 'confirmed'
			  AND qt.kind = 'table'
		), played AS (
			SELECT a AS player_id, team_a AS team_id, started_at, pairing_id, table_no FROM sides WHERE a IS NOT NULL
			UNION ALL
			SELECT b, team_b, started_at, pairing_id, table_no FROM sides WHERE b IS NOT NULL
		)
		SELECT pl.id, pl.slug, pl.name, pl.nickname, `+shownPhoto+`, tm.slug, tm.name, tm.logo_path IS NOT NULL,
		       coalesce(st.division, 0)
		FROM played e
		JOIN players pl ON pl.id = e.player_id
		JOIN teams tm ON tm.id = e.team_id
		LEFT JOIN season_teams st ON st.season_id = ?1 AND st.team_id = e.team_id
		ORDER BY e.started_at, e.pairing_id, e.table_no`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	out := []SeasonPlayer{}
	for rows.Next() {
		p := SeasonPlayer{Qualifier: true}
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Nickname, &p.Photo, &p.Team.Slug, &p.Team.Name, &p.Team.HasLogo,
			&p.Division); err != nil {
			return nil, err
		}
		if !seen[p.ID] {
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	return out, rows.Err()
}
