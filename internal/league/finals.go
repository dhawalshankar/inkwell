package league

import (
	"errors"
	"fmt"
)

// Pairing is a knockout duel; Home is the higher seed.
type Pairing struct {
	Home, Away string
}

var (
	ErrAmbiguousPosition = errors.New("position not decided by the table")
	ErrIncompleteTable   = errors.New("regular season incomplete")
)

// SeedFinals pairs Liga 1's semifinals, #1 vs #4 and #2 vs #3 (§6), from the frozen
// table. Every team must have played every other, and positions 1–4 and the cut to
// #5 must be decided; otherwise the league resolves the table first.
func SeedFinals(div1 []DuelRow) ([2]Pairing, error) {
	if len(div1) < PlayoffTeams {
		return [2]Pairing{}, fmt.Errorf("%w: %d teams, need %d", ErrIncompleteTable, len(div1), PlayoffTeams)
	}
	for _, r := range div1 {
		if r.Played != len(div1)-1 {
			return [2]Pairing{}, fmt.Errorf("%w: %s played %d of %d", ErrIncompleteTable, r.Team.Slug, r.Played, len(div1)-1)
		}
	}
	for i := range min(PlayoffTeams+1, len(div1)) {
		if div1[i].Rank != i+1 {
			return [2]Pairing{}, fmt.Errorf("%w: #%d (%s)", ErrAmbiguousPosition, i+1, div1[i].Team.Slug)
		}
	}
	seed := func(i int) string { return div1[i-1].Team.Slug }
	return [2]Pairing{{seed(1), seed(4)}, {seed(2), seed(3)}}, nil
}
