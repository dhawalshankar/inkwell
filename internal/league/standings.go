package league

import (
	"sort"
	"strings"
)

type Team struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type MatchResult struct {
	TeamA, TeamB   string
	GamesA, GamesB int
}

type StandingRow struct {
	Rank       int  `json:"rank"`
	Team       Team `json:"team"`
	Played     int  `json:"played"`
	Wins       int  `json:"wins"`
	Draws      int  `json:"draws"`
	Losses     int  `json:"losses"`
	GameWins   int  `json:"gameWins"`
	GameLosses int  `json:"gameLosses"`
	Points     int  `json:"points"`
}

func (r StandingRow) GameDiff() int { return r.GameWins - r.GameLosses }

func ComputeStandings(teams []Team, results []MatchResult) []StandingRow {
	rows := make(map[string]*StandingRow, len(teams))
	for _, t := range teams {
		rows[t.Slug] = &StandingRow{Team: t}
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
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Points != b.Points {
			return a.Points > b.Points
		}
		if a.GameDiff() != b.GameDiff() {
			return a.GameDiff() > b.GameDiff()
		}
		if a.GameWins != b.GameWins {
			return a.GameWins > b.GameWins
		}
		return strings.ToLower(a.Team.Name) < strings.ToLower(b.Team.Name)
	})
	for i := range out {
		out[i].Rank = i + 1
		if i > 0 && sameStanding(out[i-1], out[i]) {
			out[i].Rank = out[i-1].Rank
		}
	}
	return out
}

func record(r *StandingRow, won, lost int) {
	r.Played++
	r.GameWins += won
	r.GameLosses += lost
	switch {
	case won > lost:
		r.Wins++
		r.Points += 3
	case won == lost:
		r.Draws++
		r.Points++
	default:
		r.Losses++
	}
}

func sameStanding(a, b StandingRow) bool {
	return a.Points == b.Points && a.GameDiff() == b.GameDiff() && a.GameWins == b.GameWins
}
