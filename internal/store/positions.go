package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"inkwell/internal/league"
)

// divisionPlay is what a division's table is computed from. matchdays holds the
// matchday each entry of played belongs to.
type divisionPlay[T any] struct {
	teams     []league.Team
	played    []T
	matchdays []int
}

func (d *divisionPlay[T]) upTo(matchday int) []T {
	var out []T
	for i, p := range d.played {
		if d.matchdays[i] <= matchday {
			out = append(out, p)
		}
	}
	return out
}

// TablePosition is a team's rank by the results of the matchdays up to and
// including Matchday.
type TablePosition struct {
	Matchday int `json:"matchday"`
	Rank     int `json:"rank"`
}

// TablePositions is a team's rank after each matchday of the season its division
// has results from. A postponed match counts for its own matchday, so it can
// change earlier positions once it is played.
func (s *Store) TablePositions(ctx context.Context, seasonID int64, division int, slug string) ([]TablePosition, error) {
	format, err := s.SeasonCompetitionFormat(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	deductions, err := s.datedDeductions(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if format == league.FormatDACH2027 {
		policy := league.DefaultDACH2027Policy()
		divisions, _, err := s.dachPlay(ctx, seasonID, policy)
		if err != nil {
			return nil, err
		}
		return positions(divisions[division], deductions, slug, func(teams []league.Team, duels []league.Duel) ([]league.StandingRow, error) {
			ranked, err := league.ComputeDACH2027Standings(teams, duels, policy)
			rows := make([]league.StandingRow, len(ranked))
			for i, r := range ranked {
				rows[i] = r.StandingRow
			}
			return rows, err
		})
	}
	divisions, err := s.legacyPlay(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	return positions(divisions[division], deductions, slug, func(teams []league.Team, results []league.MatchResult) ([]league.StandingRow, error) {
		return league.ComputeStandings(teams, results), nil
	})
}

func positions[T any](d *divisionPlay[T], deductions []datedDeduction, slug string,
	rank func([]league.Team, []T) ([]league.StandingRow, error)) ([]TablePosition, error) {
	out := []TablePosition{}
	if d == nil {
		return out, nil
	}
	played := slices.Compact(slices.Sorted(slices.Values(d.matchdays)))
	for i, no := range played {
		teams := slices.Clone(d.teams)
		if i < len(played)-1 {
			for j := range teams {
				teams[j].Deduction = 0
				for _, x := range deductions {
					if x.slug == teams[j].Slug && x.matchday > 0 && x.matchday <= no {
						teams[j].Deduction += x.points
					}
				}
			}
		}
		rows, err := rank(teams, d.upTo(no))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Team.Slug == slug {
				out = append(out, TablePosition{no, r.Rank})
			}
		}
	}
	return out, nil
}

// datedDeduction counts from the first matchday that ends on or after the day it
// was issued (in Germany); without one (0), only in the newest position.
type datedDeduction struct {
	slug     string
	points   int
	matchday int
}

func (s *Store) datedDeductions(ctx context.Context, seasonID int64) ([]datedDeduction, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.slug, d.points, d.created_at
		FROM point_deductions d JOIN teams t ON t.id = d.team_id WHERE d.season_id = ?`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []datedDeduction
	var issued []string
	for rows.Next() {
		var d datedDeduction
		var at string
		if err := rows.Scan(&d.slug, &d.points, &at); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, err
		}
		out, issued = append(out, d), append(issued, t.In(scheduleZone).Format(time.DateOnly))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.db.QueryRowContext(ctx, "SELECT coalesce(min(no), 0) FROM matchdays WHERE season_id = ? AND date_to >= ?",
			seasonID, issued[i]).Scan(&out[i].matchday); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// MatchdayProgress is how far a division has got: its newest matchday with a
// published result, of the season's Matchdays, and how many of its matches have one.
type MatchdayProgress struct {
	Matchday  int `json:"matchday"`
	Matchdays int `json:"matchdays"`
	Played    int `json:"played"`
	Matches   int `json:"matches"`
}

// MatchdayProgress is nil before the division's first result.
func (s *Store) MatchdayProgress(ctx context.Context, seasonID int64, division int) (*MatchdayProgress, error) {
	var p MatchdayProgress
	err := s.db.QueryRowContext(ctx, `
		SELECT md.no, (SELECT max(no) FROM matchdays WHERE season_id = ?1), sum(m.has_result AND m.published) AS played, count(*)
		FROM matches m
		JOIN matchdays md ON md.id = m.matchday_id
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		WHERE m.season_id = ?1 AND m.stage = 'regular' AND sa.division = ?2 AND sb.division = ?2
		GROUP BY md.no HAVING played > 0
		ORDER BY md.no DESC LIMIT 1`, seasonID, division).Scan(&p.Matchday, &p.Matchdays, &p.Played, &p.Matches)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
