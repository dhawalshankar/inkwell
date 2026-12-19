package league

import (
	"errors"
	"fmt"
	"slices"
)

// TransitionKind is how teams move from one season to the next. It is separate from
// Rules, whose DirectMoves model a symmetric boundary within a season's tables.
type TransitionKind string

const (
	// The one-off 2026 → 2027 expansion from 10 to 12 teams per division (§8).
	TransitionExpansion2027 TransitionKind = "expansion_2027"
	// Every DACH 2027 season boundary from 2027 → 2028 on (§7).
	TransitionRegular TransitionKind = "regular"
)

var ErrNoTransition = errors.New("no transition between these formats")

// TransitionBetween is the transition from a season in format from to one in format
// to. The expansion applies only when a legacy season leads into the first DACH 2027
// season, so it cannot recur once both seasons are DACH 2027.
func TransitionBetween(from, to CompetitionFormat) (TransitionKind, error) {
	switch {
	case from == FormatLegacy && to == FormatDACH2027:
		return TransitionExpansion2027, nil
	case from == FormatDACH2027 && to == FormatDACH2027:
		return TransitionRegular, nil
	}
	return "", fmt.Errorf("%w: %q → %q", ErrNoTransition, from, to)
}

type Level string

const (
	LevelDivision1 Level = "division1"
	LevelDivision2 Level = "division2"
	LevelQualifier Level = "qualifier"
)

// Placement is a team by where it finished: its division table position or its
// qualifier rank.
type Placement struct {
	Level    Level  `json:"level"`
	Position int    `json:"position"`
	Team     string `json:"team"`
}

// RelegationTie is played before the next season (§7): the winner plays in Upper's
// level, the loser one level below (out of the league, or not in, below Liga 2).
type RelegationTie struct {
	ID    string    `json:"id"`
	Upper Placement `json:"upper"`
	Lower Placement `json:"lower"`
}

const (
	TieDivision1Division2 = "division1_division2"
	TieDivision2Qualifier = "division2_qualifier"
)

// TransitionInput is the frozen regular-season tables, in table order with ranks as
// computed, and the finalized qualifier ranking, best first.
type TransitionInput struct {
	Division1, Division2 []StandingRow
	Qualifier            []string
}

// TransitionPreview is everything a transition fixes before its ties are played.
type TransitionPreview struct {
	Kind TransitionKind `json:"kind"`
	// Next season's members certain so far, by origin.
	Division1 []Placement `json:"division1"`
	Division2 []Placement `json:"division2"`
	// Teams leaving the league directly.
	Out  []Placement     `json:"out"`
	Ties []RelegationTie `json:"ties"`
}

var ErrInvalidTransition = errors.New("invalid transition")

type transitionSpec struct {
	teams, qualifiers int
	// Positions 1-based and inclusive.
	div1Stay, div1Down      [2]int
	div2Up, div2Stay        [2]int
	div2Out, qualifierUp    [2]int
	div1Tie, div2Tie        int
	div2TieUp, qualifierTie int
}

var transitionSpecs = map[TransitionKind]transitionSpec{
	TransitionExpansion2027: {
		teams: 10, qualifiers: 5,
		div1Stay: [2]int{1, 9}, div1Tie: 10,
		div2Up: [2]int{1, 2}, div2TieUp: 3, div2Stay: [2]int{4, 9}, div2Tie: 10,
		qualifierUp: [2]int{1, 4}, qualifierTie: 5,
	},
	TransitionRegular: {
		teams: 12, qualifiers: 3,
		div1Stay: [2]int{1, 9}, div1Tie: 10, div1Down: [2]int{11, 12},
		div2Up: [2]int{1, 2}, div2TieUp: 3, div2Stay: [2]int{4, 9}, div2Tie: 10, div2Out: [2]int{11, 12},
		qualifierUp: [2]int{1, 2}, qualifierTie: 3,
	},
}

// PreviewTransition applies kind to the final tables. It refuses tables of the wrong
// size, teams listed twice, a qualifier ranking too short, and shared ranks across
// any position where the outcome changes.
func PreviewTransition(kind TransitionKind, in TransitionInput) (TransitionPreview, error) {
	spec, ok := transitionSpecs[kind]
	if !ok {
		return TransitionPreview{}, fmt.Errorf("%w: kind %q", ErrInvalidTransition, kind)
	}
	if len(in.Division1) != spec.teams || len(in.Division2) != spec.teams {
		return TransitionPreview{}, fmt.Errorf("%w: divisions of %d and %d teams, want %d", ErrInvalidTransition, len(in.Division1), len(in.Division2), spec.teams)
	}
	if len(in.Qualifier) < spec.qualifiers {
		return TransitionPreview{}, fmt.Errorf("%w: %d qualifier teams ranked, need %d", ErrInvalidTransition, len(in.Qualifier), spec.qualifiers)
	}
	seen := map[string]bool{}
	var all []string
	for _, rows := range [][]StandingRow{in.Division1, in.Division2} {
		for _, r := range rows {
			all = append(all, r.Team.Slug)
		}
	}
	all = append(all, in.Qualifier...)
	for _, slug := range all {
		if slug == "" {
			return TransitionPreview{}, fmt.Errorf("%w: team without slug", ErrInvalidTransition)
		}
		if seen[slug] {
			return TransitionPreview{}, fmt.Errorf("%w: %s listed twice", ErrInvalidTransition, slug)
		}
		seen[slug] = true
	}
	if err := checkCuts(LevelDivision1, in.Division1, spec.div1Stay[1], spec.div1Tie); err != nil {
		return TransitionPreview{}, err
	}
	if err := checkCuts(LevelDivision2, in.Division2, spec.div2Up[1], spec.div2TieUp, spec.div2Stay[1], spec.div2Tie); err != nil {
		return TransitionPreview{}, err
	}

	place := func(level Level, position int) Placement {
		var team string
		switch level {
		case LevelDivision1:
			team = in.Division1[position-1].Team.Slug
		case LevelDivision2:
			team = in.Division2[position-1].Team.Slug
		default:
			team = in.Qualifier[position-1]
		}
		return Placement{Level: level, Position: position, Team: team}
	}
	span := func(level Level, r [2]int) []Placement {
		var out []Placement
		for p := r[0]; p >= 1 && p <= r[1]; p++ {
			out = append(out, place(level, p))
		}
		return out
	}
	return TransitionPreview{
		Kind:      kind,
		Division1: append(span(LevelDivision1, spec.div1Stay), span(LevelDivision2, spec.div2Up)...),
		Division2: slices.Concat(span(LevelDivision1, spec.div1Down), span(LevelDivision2, spec.div2Stay), span(LevelQualifier, spec.qualifierUp)),
		Out:       span(LevelDivision2, spec.div2Out),
		Ties: []RelegationTie{
			{ID: TieDivision1Division2, Upper: place(LevelDivision1, spec.div1Tie), Lower: place(LevelDivision2, spec.div2TieUp)},
			{ID: TieDivision2Qualifier, Upper: place(LevelDivision2, spec.div2Tie), Lower: place(LevelQualifier, spec.qualifierTie)},
		},
	}, nil
}

// checkCuts refuses a shared rank between position p and p+1 for each cut p.
func checkCuts(level Level, rows []StandingRow, cuts ...int) error {
	for _, p := range cuts {
		if p >= 1 && p < len(rows) && rows[p-1].Rank == rows[p].Rank {
			return fmt.Errorf("%w: %s #%d and #%d share rank %d", ErrAmbiguousPosition, level, p, p+1, rows[p].Rank)
		}
	}
	return nil
}

// TransitionResult is next season's divisions and the league teams leaving it. A
// qualifier team that loses its tie simply does not enter.
type TransitionResult struct {
	Division1 []string `json:"division1"`
	Division2 []string `json:"division2"`
	Out       []string `json:"out"`
}

// Resolve places the ties' winners, given as tie ID → winning team slug. Every tie
// needs a winner from its own pair.
func (p TransitionPreview) Resolve(winners map[string]string) (TransitionResult, error) {
	slugs := func(ps []Placement) []string {
		out := make([]string, 0, len(ps))
		for _, pl := range ps {
			out = append(out, pl.Team)
		}
		return out
	}
	res := TransitionResult{Division1: slugs(p.Division1), Division2: slugs(p.Division2), Out: slugs(p.Out)}
	known := map[string]bool{}
	for _, tie := range p.Ties {
		known[tie.ID] = true
		w, ok := winners[tie.ID]
		if !ok {
			return TransitionResult{}, fmt.Errorf("%w: tie %s has no result", ErrInvalidTransition, tie.ID)
		}
		var loser string
		switch w {
		case tie.Upper.Team:
			loser = tie.Lower.Team
		case tie.Lower.Team:
			loser = tie.Upper.Team
		default:
			return TransitionResult{}, fmt.Errorf("%w: %s did not play tie %s", ErrInvalidTransition, w, tie.ID)
		}
		switch tie.Upper.Level {
		case LevelDivision1:
			res.Division1 = append(res.Division1, w)
			res.Division2 = append(res.Division2, loser)
		case LevelDivision2:
			res.Division2 = append(res.Division2, w)
			if loser == tie.Upper.Team {
				res.Out = append(res.Out, loser)
			}
		}
	}
	for id := range winners {
		if !known[id] {
			return TransitionResult{}, fmt.Errorf("%w: unknown tie %s", ErrInvalidTransition, id)
		}
	}
	return res, nil
}
