package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"inkwell/internal/elo"
	"inkwell/internal/league"
)

// DachEloStages decides which stages' duels a dach2027 season rates, a
// parameter so a later league decision changes one place.
type DachEloStages func(stage string) bool

var dachStages = []string{"regular", "semi1", "semi2", "final", "div1_relegation", "qualifier_relegation"}

// DachSeason4EloStages rates every Season 4 duel: league, both relegations,
// semifinals and final (season-4.md §3). Unlike legacy seasons it ignores
// elo_includes_playoffs.
func DachSeason4EloStages(stage string) bool { return slices.Contains(dachStages, stage) }

func (rated DachEloStages) stages() []any {
	out := []any{}
	for _, st := range dachStages {
		if rated != nil && rated(st) {
			out = append(out, st)
		}
	}
	return out
}

func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// An undated duel replays after every dated one, as legacy undated matches do.
var dachUndated = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

// DachEloTables lists the tables of a season's current dach2027 results in
// the stages rated, as elo.RateBo3 takes them: captain deciders and forfeits
// included, for RateBo3 to leave out.
func (s *Store) DachEloTables(ctx context.Context, seasonID int64, rated DachEloStages) ([]elo.Bo3, error) {
	stages := rated.stages()
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.match_id, t.table_no, t.kind, r.revision, m.scheduled_at, t.status,
		       coalesce(t.player_a, 0), coalesce(t.player_b, 0), t.games_a, t.games_b, t.outcome
		FROM dach_results r
		JOIN matches m ON m.id = r.match_id
		JOIN dach_result_tables t ON t.result_id = r.id
		WHERE m.season_id = ? AND m.competition_format = 'dach2027' AND r.superseded_at IS NULL
		  AND m.stage IN (`+placeholders(len(stages))+`)
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at, r.match_id, t.table_no`, append([]any{seasonID}, stages...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []elo.Bo3{}
	for rows.Next() {
		var b elo.Bo3
		var scheduled sql.NullString
		var outcome string
		err := rows.Scan(&b.Duel, &b.Table, &b.Kind, &b.Revision, &scheduled, &b.Status,
			&b.PlayerA, &b.PlayerB, &b.GamesA, &b.GamesB, &outcome)
		if err != nil {
			return nil, err
		}
		b.Scheduled = dachUndated
		if scheduled.Valid {
			if b.Scheduled, err = time.Parse(time.RFC3339, scheduled.String); err != nil {
				return nil, fmt.Errorf("matches.scheduled_at of %d: %w", b.Duel, err)
			}
		}
		if b.Status == elo.StatusCompleted {
			b.Winner = elo.Outcome(outcome)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// DachSeasonPlayers is SeasonPlayers for a dach2027 season: its rostered
// players, plus everyone who played a table of a current result in the stages
// rated for a team they aren't rostered with in the season (a player who left,
// or was transferred), under the team of their first such duel.
func (s *Store) DachSeasonPlayers(ctx context.Context, seasonID int64, rated DachEloStages) ([]SeasonPlayer, error) {
	stages := rated.stages()
	in := placeholders(len(stages))
	args := append([]any{seasonID}, stages...)
	args = append(args, stages...)
	rows, err := s.db.QueryContext(ctx, `
		WITH played AS (
			SELECT t.player_a AS player_id, m.team_a AS team_id, m.scheduled_at, m.id AS match_id
			FROM dach_results r JOIN matches m ON m.id = r.match_id JOIN dach_result_tables t ON t.result_id = r.id
			WHERE m.season_id = ?1 AND r.superseded_at IS NULL AND t.kind = 'table' AND t.player_a IS NOT NULL
			  AND m.stage IN (`+in+`)
			UNION ALL
			SELECT t.player_b, m.team_b, m.scheduled_at, m.id
			FROM dach_results r JOIN matches m ON m.id = r.match_id JOIN dach_result_tables t ON t.result_id = r.id
			WHERE m.season_id = ?1 AND r.superseded_at IS NULL AND t.kind = 'table' AND t.player_b IS NOT NULL
			  AND m.stage IN (`+in+`)
		), entries AS (
			SELECT player_id, team_id, 0 AS ord, '' AS scheduled_at, 0 AS match_id
			FROM rosters WHERE season_id = ?1
			UNION ALL
			SELECT player_id, team_id, 1, coalesce(scheduled_at, '~'), match_id
			FROM played
			WHERE player_id NOT IN (SELECT player_id FROM rosters WHERE season_id = ?1)
		)
		SELECT pl.id, pl.slug, pl.name, pl.nickname, `+shownPhoto+`, t.slug, t.name, t.logo_path IS NOT NULL,
		       st.division, st.is_qualifier
		FROM entries e
		JOIN players pl ON pl.id = e.player_id
		JOIN teams t ON t.id = e.team_id
		JOIN season_teams st ON st.season_id = ?1 AND st.team_id = e.team_id
		ORDER BY e.ord, e.scheduled_at, e.match_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	out := []SeasonPlayer{}
	for rows.Next() {
		var p SeasonPlayer
		err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Nickname, &p.Photo, &p.Team.Slug, &p.Team.Name, &p.Team.HasLogo,
			&p.Division, &p.Qualifier)
		if err != nil {
			return nil, err
		}
		if !seen[p.ID] {
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

type DachHeldReason string

const (
	// A team didn't show and the league hasn't set the margin it counts with.
	DachHeldNoShowMargin DachHeldReason = "no_show_margin"
)

// DachHeldDuel is a published league duel the standings leave out until the
// league decides how it counts.
type DachHeldDuel struct {
	MatchID      int64
	Division     int
	TeamA, TeamB string
	Reason       DachHeldReason
}

type DachDivisionTable struct {
	Division int
	Rows     []league.DuelRow
}

// DachStandings ranks each division of a dach2027 season from its current
// league duel results (league.ComputeDACH2027Standings). Duels whose margin
// the policy leaves open are held: left out and returned, so the table stays
// computable while the league decides.
func (s *Store) DachStandings(ctx context.Context, seasonID int64, policy league.DACH2027Policy) ([]DachDivisionTable, []DachHeldDuel, error) {
	divisions, held, err := s.dachPlay(ctx, seasonID, policy)
	if err != nil {
		return nil, nil, err
	}
	out := make([]DachDivisionTable, 0, len(divisions))
	for _, d := range slices.Sorted(maps.Keys(divisions)) {
		ranked, err := league.ComputeDACH2027Standings(divisions[d].teams, divisions[d].played, policy)
		if err != nil {
			return nil, nil, fmt.Errorf("division %d: %w", d, err)
		}
		out = append(out, DachDivisionTable{Division: d, Rows: ranked})
	}
	return out, held, nil
}

// dachPlay is every division's teams and current duel results, in the order
// played, without the duels held.
func (s *Store) dachPlay(ctx context.Context, seasonID int64, policy league.DACH2027Policy) (map[int]*divisionPlay[league.Duel], []DachHeldDuel, error) {
	deductions, err := deductionsBySlug(ctx, s.db, seasonID)
	if err != nil {
		return nil, nil, err
	}
	teamRows, err := s.db.QueryContext(ctx, `
		SELECT st.division, t.slug, t.name, t.logo_path IS NOT NULL
		FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? AND NOT st.is_qualifier`, seasonID)
	if err != nil {
		return nil, nil, err
	}
	defer teamRows.Close()
	divisions := map[int]*divisionPlay[league.Duel]{}
	for teamRows.Next() {
		var div int
		var t league.Team
		if err := teamRows.Scan(&div, &t.Slug, &t.Name, &t.HasLogo); err != nil {
			return nil, nil, err
		}
		t.Deduction = deductions[t.Slug]
		if divisions[div] == nil {
			divisions[div] = &divisionPlay[league.Duel]{}
		}
		divisions[div].teams = append(divisions[div].teams, t)
	}
	if err := teamRows.Err(); err != nil {
		return nil, nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.match_id, sa.division, md.no, ta.slug, tb.slug, coalesce(r.no_show, '')
		FROM dach_results r
		JOIN matches m ON m.id = r.match_id
		JOIN matchdays md ON md.id = m.matchday_id
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		WHERE m.season_id = ? AND m.stage = 'regular' AND m.competition_format = 'dach2027'
		  AND r.superseded_at IS NULL AND sa.division = sb.division
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at, md.no, m.id`, seasonID)
	if err != nil {
		return nil, nil, err
	}
	type pending struct {
		resultID int64
		div      int
		matchday int
		duel     league.Duel
	}
	var played []pending
	held := []DachHeldDuel{}
	for rows.Next() {
		var p pending
		var matchID int64
		var noShow string
		if err := rows.Scan(&p.resultID, &matchID, &p.div, &p.matchday, &p.duel.TeamA, &p.duel.TeamB, &noShow); err != nil {
			rows.Close()
			return nil, nil, err
		}
		p.duel.NoShow = league.Side(noShow)
		if noShow == "" || policy.NoShow != nil {
			played = append(played, p)
			continue
		}
		held = append(held, DachHeldDuel{MatchID: matchID, Division: p.div, TeamA: p.duel.TeamA, TeamB: p.duel.TeamB,
			Reason: DachHeldNoShowMargin})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	for _, p := range played {
		if p.duel.NoShow == league.SideNone {
			if p.duel.Tables, err = dachLeagueTables(ctx, s.db, p.resultID); err != nil {
				return nil, nil, err
			}
		}
		if d := divisions[p.div]; d != nil {
			d.played, d.matchdays = append(d.played, p.duel), append(d.matchdays, p.matchday)
		}
	}
	return divisions, held, nil
}

func dachLeagueTables(ctx context.Context, q querier, resultID int64) ([]league.TableResult, error) {
	rows, err := q.QueryContext(ctx, `SELECT games_a, games_b, outcome, coalesce(forfeit, '') FROM dach_result_tables
		WHERE result_id = ? AND kind = 'table' ORDER BY table_no`, resultID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []league.TableResult{}
	for rows.Next() {
		var t league.TableResult
		var outcome string
		if err := rows.Scan(&t.GamesA, &t.GamesB, &outcome, &t.Forfeit); err != nil {
			return nil, err
		}
		if outcome != "draw" {
			t.Winner = league.Side(outcome)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
