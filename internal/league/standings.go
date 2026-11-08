package league

import (
	"slices"
	"strings"
)

type Team struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	HasLogo bool   `json:"-"`
	// Table points the judges took off this season.
	Deduction int `json:"-"`
}

type MatchResult struct {
	TeamA, TeamB   string
	GamesA, GamesB int
}

type Result string

const (
	Win  Result = "W"
	Draw Result = "D"
	Loss Result = "L"
)

type StandingRow struct {
	Rank       int      `json:"rank"`
	Team       Team     `json:"team"`
	Played     int      `json:"played"`
	Wins       int      `json:"wins"`
	Draws      int      `json:"draws"`
	Losses     int      `json:"losses"`
	GameWins   int      `json:"gameWins"`
	GameLosses int      `json:"gameLosses"`
	Points     int      `json:"points"`
	Form       []Result `json:"form"`

	// Already taken off Points, which the rank goes by.
	PointDeduction int `json:"pointDeduction"`

	h2hPoints, h2hDiff int
}

func (r StandingRow) GameDiff() int { return r.GameWins - r.GameLosses }

const formLength = 5

// ComputeStandings ranks by points, game difference and head to head (Regelwerk §3.5 (2)),
// then by games won as the original does. Results must be in the order they were played,
// since the form shows the last five.
func ComputeStandings(teams []Team, results []MatchResult) []StandingRow {
	rows := make(map[string]*StandingRow, len(teams))
	for _, t := range teams {
		rows[t.Slug] = &StandingRow{Team: t, Form: []Result{}, Points: -t.Deduction, PointDeduction: t.Deduction}
	}
	for _, m := range results {
		a, b := rows[m.TeamA], rows[m.TeamB]
		if a == nil || b == nil {
			continue
		}
		record(a, m.GamesA, m.GamesB)
		record(b, m.GamesB, m.GamesA)
	}

	out := make([]StandingRow, 0, len(rows))
	for _, r := range rows {
		if len(r.Form) > formLength {
			r.Form = r.Form[len(r.Form)-formLength:]
		}
		out = append(out, *r)
	}
	slices.SortFunc(out, compareTable)
	for start := 0; start < len(out); {
		end := start + 1
		for end < len(out) && compareTable(out[start], out[end]) == 0 {
			end++
		}
		if end-start > 1 {
			headToHead(out[start:end], results)
		}
		start = end
	}
	slices.SortStableFunc(out, compareAll)
	for i := range out {
		out[i].Rank = i + 1
		if i > 0 && compareTied(out[i-1], out[i]) == 0 {
			out[i].Rank = out[i-1].Rank
		}
	}
	return out
}

// headToHead scores a group level on points and game difference by a mini table of
// the matches among them: points first, then game difference.
func headToHead(group []StandingRow, results []MatchResult) {
	index := make(map[string]int, len(group))
	for i, r := range group {
		index[r.Team.Slug] = i
	}
	for _, m := range results {
		i, okA := index[m.TeamA]
		j, okB := index[m.TeamB]
		if !okA || !okB {
			continue
		}
		group[i].h2hDiff += m.GamesA - m.GamesB
		group[j].h2hDiff += m.GamesB - m.GamesA
		switch {
		case m.GamesA > m.GamesB:
			group[i].h2hPoints += 3
		case m.GamesA < m.GamesB:
			group[j].h2hPoints += 3
		default:
			group[i].h2hPoints++
			group[j].h2hPoints++
		}
	}
}

func compareTable(a, b StandingRow) int {
	if a.Points != b.Points {
		return b.Points - a.Points
	}
	return b.GameDiff() - a.GameDiff()
}

func compareTied(a, b StandingRow) int {
	if c := compareTable(a, b); c != 0 {
		return c
	}
	if a.h2hPoints != b.h2hPoints {
		return b.h2hPoints - a.h2hPoints
	}
	if a.h2hDiff != b.h2hDiff {
		return b.h2hDiff - a.h2hDiff
	}
	return b.GameWins - a.GameWins
}

func compareAll(a, b StandingRow) int {
	if c := compareTied(a, b); c != 0 {
		return c
	}
	return strings.Compare(strings.ToLower(a.Team.Name), strings.ToLower(b.Team.Name))
}

func record(r *StandingRow, won, lost int) {
	r.Played++
	r.GameWins += won
	r.GameLosses += lost
	switch {
	case won > lost:
		r.Wins++
		r.Points += 3
		r.Form = append(r.Form, Win)
	case won == lost:
		r.Draws++
		r.Points++
		r.Form = append(r.Form, Draw)
	default:
		r.Losses++
		r.Form = append(r.Form, Loss)
	}
}
