package league

import (
	"fmt"
	"slices"
	"strings"
)

// DuelRow is a DACH 2027 table row. The embedded StandingRow counts duels in
// Wins/Draws/Losses and games over all tables in GameWins/GameLosses.
type DuelRow struct {
	StandingRow
	TableWins   int `json:"tableWins"`
	TableDraws  int `json:"tableDraws"`
	TableLosses int `json:"tableLosses"`
	// Duels lost by not turning up, also counted in Losses.
	NoShows int `json:"noShows"`
	// The defined criteria leave this row level with a neighbour: its Rank is shared
	// and its place needs an admin decision (multiway ties, a drawn head to head or
	// teams that have not met yet).
	Unresolved bool `json:"unresolved"`
}

func (r DuelRow) MatchDiff() int { return r.TableWins - r.TableLosses }

// ComputeDACH2027Standings ranks by points, match differential, game differential
// and head to head (§5.3). Head to head breaks a tie between two teams by their
// duel; a drawn or missing duel and any tie of three or more teams stay Unresolved,
// ordered by name. Duels must be in the order they were played, for the form.
// Duels involving teams not given are skipped, as in ComputeStandings.
func ComputeDACH2027Standings(teams []Team, duels []Duel, policy DACH2027Policy) ([]DuelRow, error) {
	if err := policy.validate(); err != nil {
		return nil, err
	}
	rows := make(map[string]*DuelRow, len(teams))
	for _, t := range teams {
		if _, dup := rows[t.Slug]; dup {
			return nil, fmt.Errorf("team %q listed twice", t.Slug)
		}
		rows[t.Slug] = &DuelRow{StandingRow: StandingRow{Team: t, Form: []Result{}, Points: -t.Deduction, PointDeduction: t.Deduction}}
	}
	scores := make([]DuelScore, len(duels))
	for i, d := range duels {
		a, b := rows[d.TeamA], rows[d.TeamB]
		if a == nil || b == nil {
			continue
		}
		s, err := duelScore(d, policy)
		if err != nil {
			return nil, fmt.Errorf("%s vs %s: %w", d.TeamA, d.TeamB, err)
		}
		scores[i] = s
		recordDuel(a, s.TablesA, s.TablesB, s.DrawnTables, s.GamesA, s.GamesB, s.PointsA, d.NoShow == SideA)
		recordDuel(b, s.TablesB, s.TablesA, s.DrawnTables, s.GamesB, s.GamesA, s.PointsB, d.NoShow == SideB)
	}

	out := make([]DuelRow, 0, len(rows))
	for _, r := range rows {
		if len(r.Form) > formLength {
			r.Form = r.Form[len(r.Form)-formLength:]
		}
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b DuelRow) int {
		if c := compareDuelTable(a, b); c != 0 {
			return c
		}
		return compareNames(a, b)
	})
	for start := 0; start < len(out); {
		end := start + 1
		for end < len(out) && compareDuelTable(out[start], out[end]) == 0 {
			end++
		}
		group := out[start:end]
		for i := range group {
			group[i].Rank = start + 1
		}
		switch len(group) {
		case 1:
		case 2:
			switch headToHeadWinner(group[0].Team.Slug, group[1].Team.Slug, duels, scores) {
			case group[0].Team.Slug:
				group[1].Rank = start + 2
			case group[1].Team.Slug:
				group[0], group[1] = group[1], group[0]
				group[1].Rank = start + 2
			default:
				group[0].Unresolved, group[1].Unresolved = true, true
			}
		default:
			for i := range group {
				group[i].Unresolved = true
			}
		}
		start = end
	}
	return out, nil
}

func duelScore(d Duel, policy DACH2027Policy) (DuelScore, error) {
	if d.NoShow == SideNone {
		return ScoreDuel(d)
	}
	if d.NoShow != SideA && d.NoShow != SideB {
		return DuelScore{}, fmt.Errorf("%w: no-show %q", ErrInvalidDuel, d.NoShow)
	}
	if len(d.Tables) != 0 {
		return DuelScore{}, fmt.Errorf("%w: no-show duel with tables", ErrInvalidDuel)
	}
	if policy.NoShow == nil {
		return DuelScore{}, fmt.Errorf("%w: no-show margin", ErrPolicyUndefined)
	}
	n := *policy.NoShow
	s := DuelScore{TablesA: n.Tables, GamesA: n.Games, Winner: SideA, PointsA: 3}
	if d.NoShow == SideA {
		s = DuelScore{TablesB: n.Tables, GamesB: n.Games, Winner: SideB, PointsB: 3}
	}
	return s, nil
}

// headToHeadWinner is the team with more points from the duels between a and b, or
// "" when level or they have not met.
func headToHeadWinner(a, b string, duels []Duel, scores []DuelScore) string {
	var pa, pb int
	for i, d := range duels {
		switch {
		case d.TeamA == a && d.TeamB == b:
			pa += scores[i].PointsA
			pb += scores[i].PointsB
		case d.TeamA == b && d.TeamB == a:
			pa += scores[i].PointsB
			pb += scores[i].PointsA
		}
	}
	switch {
	case pa > pb:
		return a
	case pb > pa:
		return b
	}
	return ""
}

func compareDuelTable(a, b DuelRow) int {
	if a.Points != b.Points {
		return b.Points - a.Points
	}
	if a.MatchDiff() != b.MatchDiff() {
		return b.MatchDiff() - a.MatchDiff()
	}
	return b.GameDiff() - a.GameDiff()
}

func compareNames(a, b DuelRow) int {
	return strings.Compare(strings.ToLower(a.Team.Name), strings.ToLower(b.Team.Name))
}

func recordDuel(r *DuelRow, tablesWon, tablesLost, tablesDrawn, gamesWon, gamesLost, points int, noShow bool) {
	r.Played++
	r.TableWins += tablesWon
	r.TableLosses += tablesLost
	r.TableDraws += tablesDrawn
	r.GameWins += gamesWon
	r.GameLosses += gamesLost
	r.Points += points
	switch points {
	case 3:
		r.Wins++
		r.Form = append(r.Form, Win)
	case 1:
		r.Draws++
		r.Form = append(r.Form, Draw)
	default:
		r.Losses++
		r.Form = append(r.Form, Loss)
	}
	if noShow {
		r.NoShows++
	}
}
