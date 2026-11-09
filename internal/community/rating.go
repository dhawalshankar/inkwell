// Package community rates community players by their placings at store
// events. Each event is a round robin of placings: a player beats everyone
// placed below them and draws with those placed level, and the rating moves by
// the average of these results against expectation, weighted by the event's
// category. Ratings are replayed from the results on every request.
package community

import "inkwell/internal/elo"

const (
	Start = 1000
	K     = 32
)

type Category struct {
	Key    string
	Label  string
	Hint   string
	Factor float64
}

// Categories are the event categories, the weight of their results rising with
// the event's size and standing.
var Categories = []Category{
	{"locals", "Locals", "Wöchentliche Runden und kleine Turniere im Laden", 1},
	{"setchamps", "Set Champs", "Meisterschaften zum Start eines Sets", 1.5},
	{"major", "Großturniere", "Turniere mit 64 oder mehr Teilnehmenden", 2},
	{"dlc", "Challenge", "Challenges und Qualifier für die Meisterschaften", 2.5},
	{"euro", "Europameisterschaft", "Kontinentale Meisterschaften", 3},
	{"worlds", "Weltmeisterschaft", "Das größte Turnier des Jahres", 4},
}

func Factor(category string) float64 {
	for _, c := range Categories {
		if c.Key == category {
			return c.Factor
		}
	}
	return 1
}

func ValidCategory(category string) bool {
	for _, c := range Categories {
		if c.Key == category {
			return true
		}
	}
	return false
}

type Tier struct{ Key, Label string }

var tiers = []struct {
	min float64
	Tier
}{
	{1200, Tier{"master", "Master"}},
	{1150, Tier{"diamond", "Diamant"}},
	{1100, Tier{"platinum", "Platin"}},
	{1050, Tier{"gold", "Gold"}},
	{1000, Tier{"silver", "Silber"}},
}

var Tiers = []Tier{tiers[0].Tier, tiers[1].Tier, tiers[2].Tier, tiers[3].Tier, tiers[4].Tier, {"bronze", "Bronze"}}

func TierFor(rating float64) Tier {
	for _, t := range tiers {
		if rating >= t.min {
			return t.Tier
		}
	}
	return Tiers[len(Tiers)-1]
}

type Result struct {
	Player int64
	Place  int
}

type Event struct {
	ID       int64
	At       string
	Category string
	Counted  bool
	Results  []Result
}

type Rating struct {
	Elo    float64
	Peak   float64
	PeakAt string
	Events int
	Last   string
}

// Replay rates the events in the order given (by start, then id). It returns
// each player's rating and, per counted event with two or more players, each
// player's change.
func Replay(events []Event) (map[int64]*Rating, map[int64]map[int64]float64) {
	ratings := map[int64]*Rating{}
	deltas := map[int64]map[int64]float64{}
	for _, ev := range events {
		if !ev.Counted {
			continue
		}
		for _, r := range ev.Results {
			p := ratings[r.Player]
			if p == nil {
				p = &Rating{Elo: Start, Peak: Start}
				ratings[r.Player] = p
			}
			p.Events++
			p.Last = ev.At
		}
		n := len(ev.Results)
		if n < 2 {
			continue
		}
		k := K * Factor(ev.Category)
		change := make(map[int64]float64, n)
		for _, a := range ev.Results {
			ra := ratings[a.Player].Elo
			sum := 0.0
			for _, b := range ev.Results {
				if a.Player == b.Player {
					continue
				}
				score := 0.5
				if a.Place < b.Place {
					score = 1
				} else if a.Place > b.Place {
					score = 0
				}
				sum += score - elo.Expected(ra, ratings[b.Player].Elo)
			}
			change[a.Player] = k * sum / float64(n-1)
		}
		for id, d := range change {
			p := ratings[id]
			p.Elo += d
			if p.Elo > p.Peak {
				p.Peak, p.PeakAt = p.Elo, ev.At
			}
		}
		deltas[ev.ID] = change
	}
	return ratings, deltas
}
