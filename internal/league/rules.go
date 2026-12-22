package league

// Rules are a season's postseason settings (Regelwerk §2.2, §2.4).
type Rules struct {
	// The top PlayoffDivisions divisions play playoffs among their top PlayoffTeams.
	PlayoffDivisions int
	// DirectMoves teams per division boundary go up or down directly; the next one
	// plays relegation.
	DirectMoves int
	// Expansion marks a season before the league grows: teams move up directly, but
	// nobody down or out, so the last ones play relegation (TransitionExpansion2027).
	Expansion bool
}

func (r Rules) directDown() int {
	if r.Expansion {
		return 0
	}
	return r.DirectMoves
}

const PlayoffTeams = 4

type Move string

const (
	MoveNone Move = ""
	MoveUp   Move = "up"
	MoveDown Move = "down"
	// Leaves the league from the lowest division.
	MoveOut Move = "out"
	// Plays the relegation match between two divisions.
	MoveRelegation Move = "relegation"
	// Plays the lowest division's relegation match against a qualifier team.
	MoveQualifierRelegation Move = "qualifier_relegation"
)

type Zone struct {
	Playoffs bool
	Move     Move
}

// Zone is where position (1-based, by table order rather than shared rank) of teams
// puts a team of division when lowest is the league's lowest division.
func (r Rules) Zone(division, lowest, position, teams int) Zone {
	z := Zone{Playoffs: division <= r.PlayoffDivisions && position <= PlayoffTeams}
	up, down := r.DirectMoves, r.directDown()
	switch {
	case division == lowest && position > teams-down:
		z.Move = MoveOut
	case division == lowest && position == teams-down:
		z.Move = MoveQualifierRelegation
	case division < lowest && position > teams-down:
		z.Move = MoveDown
	case division < lowest && position == teams-down:
		z.Move = MoveRelegation
	case division > 1 && position <= up:
		z.Move = MoveUp
	case division > 1 && position == up+1:
		z.Move = MoveRelegation
	}
	return z
}

// RelegationPlan is who moves between Division 1 and 2 and out of the league if the
// season ended with these tables. Positions missing from a short table stay nil.
type RelegationPlan struct {
	DirectMoves int
	Down        []StandingRow
	Up          []StandingRow
	// Division 2's bottom teams, leaving the league.
	Out []StandingRow
	// Division 1's and Division 2's relegation spots, playing each other.
	RelegationUpper *StandingRow
	RelegationLower *StandingRow
	// Division 2's spot that plays a qualifier team.
	QualifierRelegation *StandingRow
}

func (r Rules) PlanRelegation(div1, div2 []StandingRow) RelegationPlan {
	up, down := r.DirectMoves, r.directDown()
	at := func(rows []StandingRow, position int) *StandingRow {
		if position < 1 || position > len(rows) {
			return nil
		}
		row := rows[position-1]
		return &row
	}
	tail := func(rows []StandingRow) []StandingRow {
		return copyRows(rows[max(0, len(rows)-down):])
	}
	return RelegationPlan{
		DirectMoves:         up,
		Down:                tail(div1),
		Up:                  copyRows(div2[:min(up, len(div2))]),
		Out:                 tail(div2),
		RelegationUpper:     at(div1, len(div1)-down),
		RelegationLower:     at(div2, up+1),
		QualifierRelegation: at(div2, len(div2)-down),
	}
}

func copyRows(rows []StandingRow) []StandingRow {
	return append([]StandingRow{}, rows...)
}

// KnockoutWinner is "a" or "b" by games won over all tables, deciders included, or ""
// while the match is level (§3.2 (12): deciders repeat until one is won).
func KnockoutWinner(gamesA, gamesB int) string {
	switch {
	case gamesA > gamesB:
		return "a"
	case gamesB > gamesA:
		return "b"
	}
	return ""
}
