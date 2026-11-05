// Package elo rates players by single games, as the original league site does:
// standard ELO with a 400-point scale, everyone starting a season at the same
// rating, a drawn (overtime) game scoring half for both.
package elo

import "math"

type Config struct {
	Start float64
	K     float64
}

// Game is one game between players A and B. Score is A's result: 1 for a win,
// 0 for a loss, 0.5 for a draw.
type Game struct {
	A, B  int64
	Score float64
}

type Rating struct {
	// Exact, so ratings only get rounded for display (rounding per game drifts
	// away from the original's values).
	Rating float64
	// The highest rating reached, starting at Config.Start.
	Peak   float64
	Games  int
	Wins   int
	Losses int
	Draws  int
}

// Expected is A's expected score against B.
func Expected(a, b float64) float64 { return 1 / (1 + math.Pow(10, (b-a)/400)) }

// Replay rates the games in the order given, which must be the order they were
// played in (by date, match, table and game) for the result to be stable.
func Replay(cfg Config, games []Game) map[int64]*Rating {
	ratings := map[int64]*Rating{}
	get := func(id int64) *Rating {
		r := ratings[id]
		if r == nil {
			r = &Rating{Rating: cfg.Start, Peak: cfg.Start}
			ratings[id] = r
		}
		return r
	}
	for _, g := range games {
		a, b := get(g.A), get(g.B)
		delta := cfg.K * (g.Score - Expected(a.Rating, b.Rating))
		a.Rating += delta
		b.Rating -= delta
		for _, r := range []*Rating{a, b} {
			r.Games++
			r.Peak = max(r.Peak, r.Rating)
		}
		switch g.Score {
		case 1:
			a.Wins++
			b.Losses++
		case 0:
			a.Losses++
			b.Wins++
		default:
			a.Draws++
			b.Draws++
		}
	}
	return ratings
}
