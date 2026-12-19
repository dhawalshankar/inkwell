// Package roster holds the Ligakonzept 2027 squad rules (§§2, 9): who may
// join a team's roster during a season, from which matchday they may play,
// and who may act for the team. It is pure; internal/store applies it.
package roster

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"inkwell/internal/league"
)

var (
	ErrNotAttested           = errors.New("player's minimum age is not attested")
	ErrRosterFull            = errors.New("roster is full: a player must leave in the same change")
	ErrAdditionsExhausted    = errors.New("team has used its additions for the season")
	ErrSameDivision          = errors.New("transfers only go to a team of the other division")
	ErrAlreadyOnTeam         = errors.New("player is already on this team's roster")
	ErrOnOtherRoster         = errors.New("player is on another team's roster: remove them there first")
	ErrNotMember             = errors.New("player is not on the team's roster at that time")
	ErrNotYetEligible        = errors.New("player may play only from a later matchday")
	ErrDuplicatePlayer       = errors.New("player named twice")
	ErrForbidden             = errors.New("account may not do this for the team")
	ErrTransferNeedsOfficial = fmt.Errorf("%w: only league officials handle transfers", ErrForbidden)
	ErrUnknownPermission     = errors.New("unknown permission")
	ErrUnknownCountry        = errors.New("country is not DE, AT or CH")
	// ErrPolicyUndefined is league.ErrPolicyUndefined: the concept leaves the
	// case open, so an admin decides it.
	ErrPolicyUndefined = league.ErrPolicyUndefined
)

type Rules struct {
	MinPlayers, MaxPlayers int
	// In-season additions per team, transfers in included.
	MaxAdditions int
}

var DACH2027 = Rules{MinPlayers: 6, MaxPlayers: 12, MaxAdditions: 2}

// Country is where a team comes from (§2); all three count the same.
type Country string

const (
	Germany     Country = "DE"
	Austria     Country = "AT"
	Switzerland Country = "CH"
)

func ParseCountry(s string) (Country, error) {
	switch c := Country(s); c {
	case Germany, Austria, Switzerland:
		return c, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownCountry, s)
}

// Window is a matchday's window, dates as YYYY-MM-DD in Europe/Berlin.
type Window struct {
	No       int
	From, To string
}

// Preseason is the slot of fixtures before the first matchday, and of the
// eligibility of a roster registered before the season.
const Preseason = 0

// Timing is when a roster change made on a day takes effect.
type Timing struct {
	// The first matchday window has begun: joins are additions or transfers.
	InSeason bool
	// The first fixture slot the player may play; nil while it needs an
	// admin ruling (no window opens after the change, or the calendar around
	// it is undated).
	Effective *int
}

// TimingOn places a change made on day against the season's windows: before
// the first, the player plays from the start; inside window N, from N+1
// ("ab dem nächsten Spieltag nach der Meldung", §9); between two windows,
// from the one that opens next. The windows a change misses stay missed,
// postponed fixtures of them included.
func TimingOn(windows []Window, day string) Timing {
	ws := slices.Clone(windows)
	slices.SortFunc(ws, func(a, b Window) int { return a.No - b.No })
	if len(ws) == 0 || ws[0].From == "" || day < ws[0].From {
		p := Preseason
		return Timing{Effective: &p}
	}
	for i, w := range ws {
		if w.From == "" || w.To == "" || day < w.From {
			break
		}
		if i+1 == len(ws) {
			break
		}
		next := ws[i+1]
		if day <= w.To || (next.From != "" && day < next.From) {
			n := next.No
			return Timing{InSeason: true, Effective: &n}
		}
	}
	return Timing{InSeason: true}
}

// AfterRegular is the slot of fixtures after the last regular matchday
// (the finals).
func AfterRegular(lastMatchday int) int { return lastMatchday + 1 }

type Kind string

const (
	KindInitial  Kind = "initial"
	KindAddition Kind = "addition"
	KindTransfer Kind = "transfer"
)

// Origin is the team a player was on this season: their current one, or the
// last one they left after the season began.
type Origin struct {
	TeamID   int64
	Division int
	Active   bool
}

type Join struct {
	TeamID   int64
	Division int // 0: the team plays in no division (a qualifier entry)
	Timing   Timing
	Attested bool
	// The team's active players now, and its in-season additions so far.
	Size, AdditionsUsed int
	// One of the team's players leaves in the same change.
	WithDeparture bool
	From          *Origin
	// An authenticated league official makes the change. Only an official
	// completes a transfer, and may move a player still active on another
	// team; §9 doesn't let a team take a player another team still lists.
	Official bool
}

// Check decides what kind of join j is, or why it is refused.
func (r Rules) Check(j Join) (Kind, error) {
	if !j.Attested {
		return "", ErrNotAttested
	}
	if j.From != nil && j.From.Active && j.From.TeamID == j.TeamID {
		return "", ErrAlreadyOnTeam
	}
	size := j.Size
	if j.WithDeparture {
		size--
	}
	if size >= r.MaxPlayers {
		return "", ErrRosterFull
	}
	if !j.Timing.InSeason {
		if j.From != nil && j.From.Active {
			return "", ErrOnOtherRoster
		}
		return KindInitial, nil
	}
	kind := KindAddition
	if j.From != nil && j.From.TeamID != j.TeamID {
		kind = KindTransfer
		if j.Division == 0 || j.From.Division == 0 {
			return "", fmt.Errorf("%w: transfer involving a team outside both divisions", ErrPolicyUndefined)
		}
		if j.Division == j.From.Division {
			return "", ErrSameDivision
		}
		if !j.Official {
			return "", ErrTransferNeedsOfficial
		}
	}
	if j.AdditionsUsed >= r.MaxAdditions {
		return "", ErrAdditionsExhausted
	}
	return kind, nil
}

type Stint struct {
	TeamID    int64
	JoinedAt  time.Time
	LeftAt    *time.Time
	Effective *int
}

func (s Stint) ActiveAt(at time.Time) bool {
	return !at.Before(s.JoinedAt) && (s.LeftAt == nil || at.Before(*s.LeftAt))
}

// Eligible says whether the stint lets its player be named, at time at, for
// the team's fixture in slot. A postponed fixture keeps its matchday's slot.
func (s Stint) Eligible(teamID int64, slot int, at time.Time) error {
	switch {
	case s.TeamID != teamID || !s.ActiveAt(at):
		return ErrNotMember
	case s.Effective == nil:
		return fmt.Errorf("%w: eligibility awaits an admin ruling", ErrPolicyUndefined)
	case *s.Effective > slot:
		return ErrNotYetEligible
	}
	return nil
}

type Issue string

const (
	IssueBelowMinimum Issue = "below_minimum"
	// The team met the minimum when the season began and has since dropped
	// below it: the league reviews it, but it blocks no lineup (season-4
	// decisions). Four eligible players per duel are still needed.
	IssueBelowMinimumReview Issue = "below_minimum_review"
	IssueAboveMaximum       Issue = "above_maximum"
	IssueNoManager          Issue = "no_manager"
	IssueSeveralManagers    Issue = "several_managers"
	IssueNoCountry          Issue = "no_country"
)

// Readiness lists what keeps a team from meeting §§2, 9. registered is the
// team's size when the first matchday window opened, nil without a dated one.
func (r Rules) Readiness(size int, registered *int, managers int, country Country) []Issue {
	out := []Issue{}
	switch {
	case size < r.MinPlayers && registered != nil && *registered >= r.MinPlayers:
		out = append(out, IssueBelowMinimumReview)
	case size < r.MinPlayers:
		out = append(out, IssueBelowMinimum)
	case size > r.MaxPlayers:
		out = append(out, IssueAboveMaximum)
	}
	switch {
	case managers == 0:
		out = append(out, IssueNoManager)
	case managers > 1:
		out = append(out, IssueSeveralManagers)
	}
	if _, err := ParseCountry(string(country)); err != nil {
		out = append(out, IssueNoCountry)
	}
	return out
}
