package decks

import (
	"slices"
	"strings"
)

const (
	MinCards  = 60
	MaxCopies = 4
	MaxInks   = 2
)

// Printing is one set a card was printed in, with Lorcast's core legality of
// that printing ('legal', 'not_legal' or 'banned').
type Printing struct {
	Set  string
	Core string
}

// Format is a season's deck format. LegalSets nil: Lorcast's core legality
// decides; else a card is legal if a printing of it is in one of the sets.
// BannedCards are names, matched by Key.
type Format struct {
	LegalSets   []string
	BannedCards []string
}

type Problem struct {
	Code  string `json:"code"`
	Card  string `json:"card,omitempty"`
	Count int    `json:"count,omitempty"`
}

type CardCheck struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Known bool   `json:"known"`
	Legal bool   `json:"legal"`
}

type Check struct {
	Valid bool
	Total int
	// The sorted combo id of every ink the known cards have.
	Ink      string
	Problems []Problem
	Cards    []CardCheck
}

// Validate checks a list against the league's deck rules (Regelwerk §1.10 (2):
// at least 60 cards, at most 4 of a card, at most 2 inks) and the season's
// format. printings are by Key, as cards are.
func Validate(l List, cards map[string]Card, printings map[string][]Printing, f Format) Check {
	c := Check{Total: l.Total(), Problems: []Problem{}, Cards: []CardCheck{}}
	banned := map[string]bool{}
	for _, name := range f.BannedCards {
		banned[Key(name)] = true
	}
	var inks []string
	var copies, legality []Problem
	for _, line := range l.Lines {
		card, known := cards[line.Key]
		name := line.Name
		if known {
			name = card.FullName()
			for ink := range strings.SplitSeq(card.Ink, "_") {
				if ink != "" && !slices.Contains(inks, ink) {
					inks = append(inks, ink)
				}
			}
		} else {
			c.Problems = append(c.Problems, Problem{Code: "unknown_card", Card: name})
		}
		if line.Count > MaxCopies {
			copies = append(copies, Problem{Code: "too_many_copies", Card: name, Count: line.Count})
		}
		legal := known
		if known {
			if code := illegal(line.Key, printings[line.Key], f, banned); code != "" {
				legal = false
				legality = append(legality, Problem{Code: code, Card: name})
			}
		}
		c.Cards = append(c.Cards, CardCheck{Name: name, Count: line.Count, Known: known, Legal: legal})
	}
	if c.Total < MinCards {
		c.Problems = append(c.Problems, Problem{Code: "too_few", Count: c.Total})
	}
	c.Problems = append(c.Problems, copies...)
	if len(inks) < 1 || len(inks) > MaxInks {
		c.Problems = append(c.Problems, Problem{Code: "inks", Count: len(inks)})
	}
	c.Problems = append(c.Problems, legality...)
	slices.Sort(inks)
	c.Ink = strings.Join(inks, "_")
	c.Valid = len(c.Problems) == 0
	return c
}

// illegal is the problem code of a card the format doesn't allow, or "".
func illegal(key string, printings []Printing, f Format, banned map[string]bool) string {
	if banned[key] {
		return "banned"
	}
	legal := false
	for _, p := range printings {
		if f.LegalSets == nil {
			if p.Core == "banned" {
				return "banned"
			}
			legal = legal || p.Core == "legal"
		} else {
			legal = legal || slices.Contains(f.LegalSets, p.Set)
		}
	}
	if !legal {
		return "not_legal"
	}
	return ""
}
