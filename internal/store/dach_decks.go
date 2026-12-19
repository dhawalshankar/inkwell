package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/calendar"
	"inkwell/internal/decks"
	"inkwell/internal/draft"
	"inkwell/internal/league"
	"inkwell/internal/roster"
)

// Decks of a dach2027 duel: four, one per player (Ligakonzept §4), played by
// players eligible for the match's fixture slot, and legal with the main sets
// out at the match's cutoff (season-4.md, provisional): a regular duel's
// original matchday, also when postponed, and a relegation or championship
// duel's event opening day, never its kickoff.

var (
	// ErrDeckPlayerIneligible wraps the roster rule that refused the player.
	ErrDeckPlayerIneligible = errors.New("player may not play this match")
	ErrDeckSlot             = errors.New("no such deck slot in this match")
)

const legacyDeckSlots = 3

// Where a dach2027 match's set cutoff comes from.
const (
	CutoffMatchday   = "matchday"
	CutoffRelegation = "relegation"
	CutoffFinals     = "finals"
)

// MatchDecks is how a match's decks are checked.
type MatchDecks struct {
	Format decks.Format
	// The set a dach2027 match plays with; nil for a legacy match and when
	// the cutoff isn't known (Format.NoCutoff).
	SetNo *int
	// Where the set comes from (Cutoff…), "" for a legacy match or a stage
	// without a cutoff rule. CutoffDay is the event's opening day it is
	// taken on, "" for a matchday or a missing event.
	Cutoff    string
	CutoffDay string
	Slots     int
	DACH      bool
}

func matchDecks(ctx context.Context, q querier, matchID int64) (MatchDecks, error) {
	var seasonID int64
	var format, stage string
	var setNo sql.NullInt64
	var mdFrom sql.NullString
	err := q.QueryRowContext(ctx, `SELECT m.season_id, m.competition_format, m.stage, md.set_no, md.date_from
		FROM matches m LEFT JOIN matchdays md ON md.id = m.matchday_id WHERE m.id = ?`, matchID).Scan(&seasonID, &format, &stage, &setNo, &mdFrom)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchDecks{}, ErrNoMatch
	}
	if err != nil {
		return MatchDecks{}, err
	}
	out := MatchDecks{Slots: legacyDeckSlots, DACH: format == string(league.FormatDACH2027)}
	if out.Format, err = seasonFormat(ctx, q, seasonID); err != nil {
		return out, err
	}
	if !out.DACH {
		return out, nil
	}
	out.Slots = draft.DuelLineupSize
	var event calendar.Kind
	switch stage {
	case "regular":
		out.Cutoff = CutoffMatchday
		switch {
		case setNo.Valid:
			n := int(setNo.Int64)
			out.SetNo = &n
		case mdFrom.Valid:
			// A window without a pinned set plays with the one out when it
			// opened, as the calendar would pin it.
			if out.SetNo, err = setAt(ctx, q, mdFrom.String); err != nil {
				return out, err
			}
		}
	case "div1_relegation", "qualifier_relegation":
		out.Cutoff, event = CutoffRelegation, calendar.KindRelegation
	case "semi1", "semi2", "final":
		out.Cutoff, event = CutoffFinals, calendar.KindFinals
	}
	if event != "" {
		var day sql.NullString
		err := q.QueryRowContext(ctx, "SELECT min(date_from) FROM season_events WHERE season_id = ? AND kind = ?", seasonID, event).Scan(&day)
		if err != nil {
			return out, err
		}
		if day.Valid {
			out.CutoffDay = day.String
			if out.SetNo, err = setAt(ctx, q, day.String); err != nil {
				return out, err
			}
		}
	}
	if out.SetNo == nil {
		out.Format.NoCutoff = true
		return out, nil
	}
	if out.Format.ReleasedSets, err = setsThrough(ctx, q, *out.SetNo); err != nil {
		return out, err
	}
	return out, nil
}

// MatchDecks is how the match's decks are checked: the season's format, for
// a dach2027 match narrowed to the main sets out at its cutoff.
func (s *Store) MatchDecks(ctx context.Context, matchID int64) (MatchDecks, error) {
	return matchDecks(ctx, s.db, matchID)
}

// setsThrough are the synced main sets up to n. Promo sets never count by
// themselves: a promo is legal through its card's main printings.
func setsThrough(ctx context.Context, q querier, n int) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT code FROM sets")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		if no, _ := strconv.Atoi(code); decks.MainSet(code) && no <= n {
			out = append(out, code)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b string) int {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x - y
	})
	return out, nil
}

// dachDeckEligible is the players who may play a deck for the team in the
// dach2027 match at at: on the roster then, eligible for the match's
// fixture slot (its original matchday when postponed) and attested 13+.
func dachDeckEligible(ctx context.Context, q querier, matchID, teamID int64, at time.Time) (map[int64]error, error) {
	seasonID, slot, err := fixtureSlot(ctx, q, matchID, teamID)
	if err != nil {
		return nil, err
	}
	stints, err := stintsAt(ctx, q, seasonID, teamID, at)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.erased_at IS NOT NULL,
		       EXISTS (SELECT 1 FROM player_attestations a WHERE a.player_id = p.id AND a.kind = 'min_age_13')
		FROM roster_memberships m JOIN players p ON p.id = m.player_id
		WHERE m.season_id = ? AND m.team_id = ?`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]error{}
	for rows.Next() {
		var player int64
		var erased, attested bool
		if err := rows.Scan(&player, &erased, &attested); err != nil {
			return nil, err
		}
		st, ok := stints[player]
		switch {
		case erased || !ok:
			out[player] = roster.ErrNotMember
		case !attested:
			out[player] = roster.ErrNotAttested
		default:
			out[player] = st.Eligible(teamID, slot, at)
		}
	}
	return out, rows.Err()
}

// checkDeckPlayer refuses a player who may not play a deck for the team in
// the match at at: off the season's roster for a legacy match, and for a
// dach2027 match anyone dachDeckEligible leaves out.
func checkDeckPlayer(ctx context.Context, q querier, matchID, teamID, playerID int64, dach bool, at time.Time) error {
	if !dach {
		var rostered bool
		err := q.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM rosters r JOIN matches m ON m.season_id = r.season_id
			               JOIN players p ON p.id = r.player_id
			               WHERE m.id = ? AND r.team_id = ? AND r.player_id = ? AND p.erased_at IS NULL)`,
			matchID, teamID, playerID).Scan(&rostered)
		if err != nil {
			return err
		}
		if !rostered {
			return ErrDeckPlayerNotRostered
		}
		return nil
	}
	eligible, err := dachDeckEligible(ctx, q, matchID, teamID, at)
	if err != nil {
		return err
	}
	reason, ok := eligible[playerID]
	switch {
	case !ok || errors.Is(reason, roster.ErrNotMember):
		return ErrDeckPlayerNotRostered
	case reason != nil:
		return &IneligibleError{playerID, errors.Join(ErrDeckPlayerIneligible, reason)}
	}
	return nil
}

// CheckDeckPlayer says whether the player may play a deck for the team in
// the match at at, as SaveDeck will check again inside its write.
func (s *Store) CheckDeckPlayer(ctx context.Context, matchID, teamID, playerID int64, at time.Time) error {
	f, err := matchCompetitionFormat(ctx, s.db, matchID)
	if errors.Is(err, ErrUnknownMatch) {
		return ErrNoMatch
	}
	if err != nil {
		return err
	}
	return checkDeckPlayer(ctx, s.db, matchID, teamID, playerID, f == league.FormatDACH2027, at)
}

// authorizeDeckWrite lets by change the team's decks of a dach2027 match
// only with the lineup right; a legacy match leaves that to the caller.
func authorizeDeckWrite(ctx context.Context, q querier, by *int64, matchID, teamID int64, dach bool, now time.Time) error {
	if !dach {
		return nil
	}
	var seasonID int64
	if err := q.QueryRowContext(ctx, "SELECT season_id FROM matches WHERE id = ?", matchID).Scan(&seasonID); err != nil {
		return err
	}
	return authorizeDACH(ctx, q, by, seasonID, teamID, now, can(roster.PermLineup))
}

// MatchDeckPlayers are who may play a deck for the team in the match at at,
// by name: the season's roster for a legacy match, the players eligible for
// its fixture slot for a dach2027 one.
func (s *Store) MatchDeckPlayers(ctx context.Context, matchID, teamID int64, at time.Time) ([]DeckPlayer, error) {
	var seasonID int64
	var format string
	err := s.db.QueryRowContext(ctx, "SELECT season_id, competition_format FROM matches WHERE id = ?", matchID).Scan(&seasonID, &format)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoMatch
	}
	if err != nil {
		return nil, err
	}
	if format != string(league.FormatDACH2027) {
		return s.DeckPlayers(ctx, seasonID, teamID)
	}
	eligible, err := dachDeckEligible(ctx, s.db, matchID, teamID, at)
	if errors.Is(err, roster.ErrPolicyUndefined) {
		return []DeckPlayer{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT p.id, p.slug, p.name FROM roster_memberships m JOIN players p ON p.id = m.player_id
		WHERE m.season_id = ? AND m.team_id = ? ORDER BY p.name COLLATE NOCASE, p.id`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeckPlayer{}
	for rows.Next() {
		var p DeckPlayer
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name); err != nil {
			return nil, err
		}
		if reason, ok := eligible[p.ID]; ok && reason == nil {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}
