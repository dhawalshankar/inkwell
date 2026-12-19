package store

import (
	"context"
	"database/sql"
	"errors"

	"inkwell/internal/league"
)

func seasonCompetitionFormat(ctx context.Context, q querier, seasonID int64) (league.CompetitionFormat, error) {
	var v string
	err := q.QueryRowContext(ctx, "SELECT competition_format FROM seasons WHERE id = ?", seasonID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSeason
	}
	if err != nil {
		return "", err
	}
	return parseCompetitionColumn("seasons", seasonID, v)
}

// formatTeamsPerDivision is how many teams a division of the format has, 0
// for any number.
func formatTeamsPerDivision(f league.CompetitionFormat) int {
	if f == league.FormatDACH2027 {
		return 12
	}
	return 0
}

// RoundRobinCheck is a division's schedule as it would be after generating
// (Ligakonzept 2027 §2, §13): every pair once, every team once per matchday.
type RoundRobinCheck struct {
	Teams int
	// Distinct pairs among the division's regular matches, and how many a
	// single round robin has.
	Pairs, WantPairs int
	// A pair played more than once.
	Repeats int
	// Matches on each of the round robin's matchdays, in number order, and how
	// many each should have.
	PerMatchday     []int
	WantPerMatchday int
	// The fewest and most matches a team has on the round robin's matchdays.
	MinAppearances, MaxAppearances int
	// Regular matches of the division outside the round robin's matchdays.
	Elsewhere int
	// The previous season's relegation matches (§8) have no result yet, so
	// the divisions aren't final: generating waits.
	RelegationPending bool
}

func (c RoundRobinCheck) OK() bool {
	if c.Pairs != c.WantPairs || c.Repeats > 0 || c.Elsewhere > 0 || c.MinAppearances != c.Teams-1 || c.MaxAppearances != c.Teams-1 {
		return false
	}
	for _, n := range c.PerMatchday {
		if n != c.WantPerMatchday {
			return false
		}
	}
	return true
}

func checkRoundRobin(ctx context.Context, q querier, seasonID int64, teams []ScheduleTeam, mds []MatchdayAdmin, planned []PlannedMatch) (RoundRobinCheck, error) {
	n := len(teams)
	c := RoundRobinCheck{Teams: n, WantPairs: n * (n - 1) / 2, WantPerMatchday: n / 2, PerMatchday: make([]int, len(mds)), MinAppearances: -1}
	inDivision := map[int64]bool{}
	for _, t := range teams {
		inDivision[t.ID] = true
	}
	mdIndex := map[int64]int{}
	for i, md := range mds {
		mdIndex[md.ID] = i
	}
	type pair struct{ a, b int64 }
	pairs := map[pair]int{}
	appearances := map[int64]int{}
	add := func(matchday, a, b int64) {
		if !inDivision[a] || !inDivision[b] {
			return
		}
		pairs[pair{min(a, b), max(a, b)}]++
		i, ok := mdIndex[matchday]
		if !ok {
			c.Elsewhere++
			return
		}
		c.PerMatchday[i]++
		appearances[a]++
		appearances[b]++
	}
	rows, err := q.QueryContext(ctx, "SELECT coalesce(matchday_id, 0), team_a, team_b FROM matches WHERE season_id = ? AND stage = 'regular'", seasonID)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var md, a, b int64
		if err := rows.Scan(&md, &a, &b); err != nil {
			rows.Close()
			return c, err
		}
		add(md, a, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, err
	}
	for _, m := range planned {
		add(m.MatchdayID, m.TeamA.ID, m.TeamB.ID)
	}
	c.Pairs = len(pairs)
	for _, k := range pairs {
		c.Repeats += k - 1
	}
	for _, t := range teams {
		k := appearances[t.ID]
		if c.MinAppearances < 0 || k < c.MinAppearances {
			c.MinAppearances = k
		}
		c.MaxAppearances = max(c.MaxAppearances, k)
	}
	c.RelegationPending, err = relegationPending(ctx, q, seasonID)
	return c, err
}

// relegationPending says whether the divisions the season starts with still
// wait for the relegations before it (Ligakonzept 2027 §8: L1 #10 against L2
// #3, L2 #10 against qualifier #5). A transition into the season decides by
// being published; without one, the previous season (by start) must have
// both relegation matches, each with a result.
func relegationPending(ctx context.Context, q querier, seasonID int64) (bool, error) {
	var published bool
	err := q.QueryRowContext(ctx, "SELECT published_at IS NOT NULL FROM league_transitions WHERE to_season_id = ?", seasonID).Scan(&published)
	if err == nil {
		return !published, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var prev sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT p.id FROM seasons s JOIN seasons p ON p.starts_on < s.starts_on
		WHERE s.id = ? ORDER BY p.starts_on DESC, p.id DESC LIMIT 1`, seasonID).Scan(&prev)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var stages, open int
	err = q.QueryRowContext(ctx, `SELECT count(DISTINCT stage), count(*) FILTER (WHERE NOT has_result AND score_a IS NULL)
		FROM matches WHERE season_id = ? AND stage IN ('div1_relegation', 'qualifier_relegation')`, prev.Int64).Scan(&stages, &open)
	return stages < 2 || open > 0, err
}
