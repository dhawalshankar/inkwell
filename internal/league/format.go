package league

import (
	"errors"
	"fmt"
	"strconv"
)

// CompetitionFormat is the versioned rule set a competition is played under. The
// zero value is the legacy format (Regelwerk S2/S3): ComputeStandings, Rules.Zone
// and Rules.PlanRelegation. DACH2027 is opt-in (Ligakonzept 2027).
type CompetitionFormat string

const (
	FormatLegacy   CompetitionFormat = ""
	FormatDACH2027 CompetitionFormat = "dach2027"
)

var ErrUnknownFormat = errors.New("unknown competition format")

// ParseCompetitionFormat accepts "" and "legacy" for the legacy format.
func ParseCompetitionFormat(s string) (CompetitionFormat, error) {
	switch s {
	case "", "legacy":
		return FormatLegacy, nil
	case string(FormatDACH2027):
		return FormatDACH2027, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownFormat, s)
}

// DACH2027Rules are the 2027 postseason zones of a 12-team table: Liga 1 #1–4 play
// the finals, #10 relegation, #11–12 down; Liga 2 #1–2 up, #3 relegation, #10
// qualifier relegation, #11–12 out (§§6–7). They only label a table: moving teams
// between seasons is PreviewTransition's job.
var DACH2027Rules = Rules{PlayoffDivisions: 1, DirectMoves: 2}

// ErrPolicyUndefined marks a case the league has not decided yet (season-4.md,
// "Decisions for the league"). Callers must route it to admin review.
var ErrPolicyUndefined = errors.New("league policy undefined")

// DivisionName is what a season calls its nth level: the 2027 concept says
// Liga, older seasons say Division.
func DivisionName(n int, dach bool) string {
	if dach {
		return "Liga " + strconv.Itoa(n)
	}
	return "Division " + strconv.Itoa(n)
}
