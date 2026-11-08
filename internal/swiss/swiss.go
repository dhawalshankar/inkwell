// Package swiss pairs and ranks a Swiss tournament of team matches: pairing
// by points without rematches, a bye for the lowest-ranked team that had
// none, drops, and the tiebreakers OMW%, GW% and OGW% with a 33 % floor.
package swiss

import (
	"cmp"
	"errors"
	"math"
	"slices"
)

const (
	WinPoints  = 3
	DrawPoints = 1
	// Floor is the lowest match- or game-win percentage a team counts with.
	Floor = 1.0 / 3
)

type Team struct {
	ID      int64
	Seed    int
	Dropped bool
}

// Match is one pairing of a round. B 0 is a bye. Only Done matches count;
// a level score is a draw, 0:0 an intentional one.
type Match struct {
	Round          int
	A, B           int64
	GamesA, GamesB int
	Done           bool
}

func (m Match) Bye() bool { return m.B == 0 }

type Standing struct {
	ID      int64
	Seed    int
	Rank    int
	Dropped bool
	// Played, Wins and MatchPoints include byes.
	Played, Wins, Losses, Draws, Byes int
	MatchPoints                       int
	// Games of matches against an opponent.
	GamesWon, GamesPlayed int
	OMW, GW, OGW          float64
}

type record struct {
	Standing
	opponents []int64
	// Match points and matches against an opponent, for the match-win percentage.
	points, matches int
}

func (r *record) mwp() float64 {
	if r.matches == 0 {
		return Floor
	}
	return math.Max(Floor, float64(r.points)/float64(WinPoints*r.matches))
}

func (r *record) gwp() float64 {
	if r.GamesPlayed == 0 {
		return Floor
	}
	return math.Max(Floor, float64(r.GamesWon)/float64(r.GamesPlayed))
}

func (r *record) score(won, lost int, opponent int64) {
	r.Played++
	pts := 0
	switch {
	case won > lost:
		r.Wins++
		pts = WinPoints
	case won < lost:
		r.Losses++
	default:
		r.Draws++
		pts = DrawPoints
	}
	r.MatchPoints += pts
	r.points += pts
	r.matches++
	r.GamesWon += won
	r.GamesPlayed += won + lost
	r.opponents = append(r.opponents, opponent)
}

const eps = 1e-9

func compareFloat(a, b float64) int {
	if math.Abs(a-b) < eps {
		return 0
	}
	return cmp.Compare(a, b)
}

// Standings ranks every team, dropped ones too, by match points, OMW%, GW%,
// OGW% and then seed.
func Standings(teams []Team, matches []Match) []Standing {
	recs := make(map[int64]*record, len(teams))
	for _, t := range teams {
		recs[t.ID] = &record{Standing: Standing{ID: t.ID, Seed: t.Seed, Dropped: t.Dropped}}
	}
	for _, m := range matches {
		a := recs[m.A]
		if !m.Done || a == nil {
			continue
		}
		if m.Bye() {
			a.Played++
			a.Wins++
			a.Byes++
			a.MatchPoints += WinPoints
			continue
		}
		b := recs[m.B]
		if b == nil {
			continue
		}
		a.score(m.GamesA, m.GamesB, m.B)
		b.score(m.GamesB, m.GamesA, m.A)
	}
	out := make([]Standing, 0, len(teams))
	for _, t := range teams {
		r := recs[t.ID]
		r.GW = r.gwp()
		if n := len(r.opponents); n > 0 {
			var omw, ogw float64
			for _, o := range r.opponents {
				omw += recs[o].mwp()
				ogw += recs[o].gwp()
			}
			r.OMW, r.OGW = omw/float64(n), ogw/float64(n)
		}
		out = append(out, r.Standing)
	}
	slices.SortStableFunc(out, func(a, b Standing) int {
		return cmp.Or(
			cmp.Compare(b.MatchPoints, a.MatchPoints),
			compareFloat(b.OMW, a.OMW),
			compareFloat(b.GW, a.GW),
			compareFloat(b.OGW, a.OGW),
			cmp.Compare(a.Seed, b.Seed),
			cmp.Compare(a.ID, b.ID),
		)
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// Pairing is one match of a round, A the higher-ranked team; B 0 is a bye.
type Pairing struct{ A, B int64 }

var ErrNoTeams = errors.New("no teams to pair")

// maxSteps bounds the backtracking; past it, rematches are allowed.
const maxSteps = 200_000

// Pair pairs the next round from the matches so far: the teams that haven't
// dropped, in standings order, each with the next one it hasn't played, which
// pairs within a points group and floats the rest down. With an odd number
// the lowest-ranked team without a bye gets one. A rematch, or a second bye,
// happens only when there is no other way. The bye comes last.
func Pair(teams []Team, matches []Match) ([]Pairing, error) {
	var active []int64
	for _, s := range Standings(teams, matches) {
		if !s.Dropped {
			active = append(active, s.ID)
		}
	}
	if len(active) == 0 {
		return nil, ErrNoTeams
	}
	played := map[[2]int64]bool{}
	hadBye := map[int64]bool{}
	for _, m := range matches {
		if m.Bye() {
			hadBye[m.A] = true
		} else {
			played[key(m.A, m.B)] = true
		}
	}
	if len(active)%2 == 0 {
		for _, rematch := range []bool{false, true} {
			p := pairer{played: played, rematch: rematch}
			if ps, ok := p.pair(active); ok {
				return ps, nil
			}
		}
	}
	anyBye := !slices.ContainsFunc(active, func(id int64) bool { return !hadBye[id] })
	for _, rematch := range []bool{false, true} {
		for i := len(active) - 1; i >= 0; i-- {
			if hadBye[active[i]] && !anyBye {
				continue
			}
			rest := slices.Delete(slices.Clone(active), i, i+1)
			p := pairer{played: played, rematch: rematch}
			if ps, ok := p.pair(rest); ok {
				return append(ps, Pairing{active[i], 0}), nil
			}
		}
	}
	return nil, errors.New("swiss: no pairing found")
}

func key(a, b int64) [2]int64 {
	if a > b {
		a, b = b, a
	}
	return [2]int64{a, b}
}

type pairer struct {
	played  map[[2]int64]bool
	rematch bool
	steps   int
}

func (p *pairer) pair(ids []int64) ([]Pairing, bool) {
	if len(ids) == 0 {
		return []Pairing{}, true
	}
	p.steps++
	if p.steps > maxSteps && !p.rematch {
		return nil, false
	}
	first := ids[0]
	for j := 1; j < len(ids); j++ {
		if !p.rematch && p.played[key(first, ids[j])] {
			continue
		}
		rest := make([]int64, 0, len(ids)-2)
		rest = append(rest, ids[1:j]...)
		rest = append(rest, ids[j+1:]...)
		if ps, ok := p.pair(rest); ok {
			return append([]Pairing{{first, ids[j]}}, ps...), true
		}
	}
	return nil, false
}
