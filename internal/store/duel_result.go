package store

import (
	"fmt"

	"inkwell/internal/league"
)

// DuelResult is a dach2027 match's current result where legacy matches only
// compare games won: a duel level on tables can still have a winner. The zero
// value stands for a legacy match.
type DuelResult struct {
	IsDuel bool
	// "" without a current result.
	DecidedBy DachDecision
	// "a", "b", or "" for a draw and while a ruling is pending.
	DuelWinner string
	// The side that didn't show up.
	NoShow string
	// All games won, the tie-break after the tables.
	DuelGamesA, DuelGamesB int

	tablesA, tablesB int
}

const duelColumns = `m.competition_format IS 'dach2027', coalesce(r.decided_by, ''), coalesce(r.winner, ''),
	coalesce(r.no_show, ''), coalesce(r.games_a, 0), coalesce(r.games_b, 0), coalesce(r.tables_a, 0), coalesce(r.tables_b, 0)`

const duelJoin = `
	LEFT JOIN dach_results r ON r.match_id = m.id AND r.superseded_at IS NULL AND m.competition_format = 'dach2027'`

func (d *DuelResult) scanInto() []any {
	return []any{&d.IsDuel, &d.DecidedBy, &d.DuelWinner, &d.NoShow, &d.DuelGamesA, &d.DuelGamesB, &d.tablesA, &d.tablesB}
}

// score is the score a match counts with, given what its own row says: tables
// won for a duel, with the league's margin for a no-show. A duel without a
// current result has none, whatever the row says.
func (d *DuelResult) score(hasResult bool, a, b int) (bool, int, int) {
	if !d.IsDuel {
		return hasResult, a, b
	}
	a, b = d.tablesA, d.tablesB
	if n := league.DefaultDACH2027Policy().NoShow; n != nil && d.NoShow != "" {
		if d.NoShow == "b" {
			a, d.DuelGamesA = n.Tables, n.Games
		} else {
			b, d.DuelGamesB = n.Tables, n.Games
		}
	}
	return d.DecidedBy != "", a, b
}

func (d DuelResult) captainDeciders() int {
	if d.DecidedBy == DachByCaptain {
		return 1
	}
	return 0
}

func (d DuelResult) winner(a, b int) string {
	if d.IsDuel {
		return d.DuelWinner
	}
	return league.KnockoutWinner(a, b)
}

// Winner is "a", "b" or "" while the result isn't final, for a draw and while
// a ruling is pending.
func (m MatchSummary) Winner() string {
	if !m.Final() {
		return ""
	}
	return m.winner(m.GamesA, m.GamesB)
}

func (m MatchSummary) Drawn() bool {
	return m.Final() && m.Winner() == "" && m.DecidedBy != DachPendingRuling
}

// DecisionNote says in German what the score alone doesn't: how a duel level
// on tables was decided, or that a team didn't show up. "" otherwise.
func (m MatchSummary) DecisionNote() string {
	if !m.Final() {
		return ""
	}
	winner := m.TeamA.Name
	if m.Winner() == "b" {
		winner = m.TeamB.Name
	}
	switch m.DecidedBy {
	case DachByGames:
		return fmt.Sprintf("%d:%d nach Spielen", m.DuelGamesA, m.DuelGamesB)
	case DachByCaptain:
		return "Kapitäns-Bo1 an " + winner
	case DachByRuling:
		return "Ligaleitung entscheidet für " + winner
	case DachPendingRuling:
		return "Entscheidung der Ligaleitung steht aus"
	case DachByNoShow:
		if m.NoShow == "a" {
			return m.TeamA.Name + " nicht angetreten"
		}
		return m.TeamB.Name + " nicht angetreten"
	}
	return ""
}
