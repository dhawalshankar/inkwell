package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"inkwell/internal/decks"
	"inkwell/internal/draft"
	"inkwell/internal/league"
)

// Deck submissions in the manager area (Phase 3, Regelwerk §2.3, §3.2) and the
// season's deck format they are checked against.

var (
	ErrNoDeck                = errors.New("no deck in this slot")
	ErrDeckLocked            = errors.New("match has a result or is live")
	ErrDeckSlotTaken         = errors.New("slot has a deck")
	ErrDeckPlayerTaken       = errors.New("player has a deck in another slot")
	ErrDeckPlayerNotRostered = errors.New("player isn't on the team's roster")
	ErrDeckInUse             = errors.New("deck is paired at a table")
	ErrDeckSeeded            = errors.New("the draft room's seeding has begun")
)

type UnknownSetError struct{ Code string }

func (e *UnknownSetError) Error() string { return "unknown set " + e.Code }

type UnknownCardError struct{ Name string }

func (e *UnknownCardError) Error() string { return "unknown card " + e.Name }

type DeckPlayer struct {
	ID   int64
	Slug string
	Name string
}

type TeamDeck struct {
	ID          int64
	Slot        int
	Player      DeckPlayer
	Name        *string
	Inks        string
	List        string
	SubmittedAt *string
	// The judge's check in the draft room; Reason comes with a rejection.
	Approved, Rejected bool
	Reason             *string
}

func (s *Store) TeamDecks(ctx context.Context, matchID, teamID int64) ([]TeamDeck, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.slot, p.id, p.slug, p.name, d.name, d.inks, d.list, d.submitted_at,
		       d.approved_at IS NOT NULL, d.rejected_at IS NOT NULL, d.rejected_reason
		FROM deck_submissions d JOIN players p ON p.id = d.player_id
		WHERE d.match_id = ? AND d.team_id = ? ORDER BY d.slot, d.id`, matchID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamDeck{}
	for rows.Next() {
		var d TeamDeck
		if err := rows.Scan(&d.ID, &d.Slot, &d.Player.ID, &d.Player.Slug, &d.Player.Name, &d.Name, &d.Inks, &d.List,
			&d.SubmittedAt, &d.Approved, &d.Rejected, &d.Reason); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeckPlayers is who may play for a team in a season: its roster, without
// erased players, by name.
func (s *Store) DeckPlayers(ctx context.Context, seasonID, teamID int64) ([]DeckPlayer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.slug, p.name FROM rosters r JOIN players p ON p.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ? AND p.erased_at IS NULL
		ORDER BY p.name COLLATE NOCASE, p.id`, seasonID, teamID)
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
		out = append(out, p)
	}
	return out, rows.Err()
}

type DeckWrite struct {
	MatchID, TeamID int64
	Slot            int
	PlayerID        int64
	Name            *string
	// The sorted combo id decks.Validate computed.
	Inks string
	List string
	At   time.Time
	// Saved although decks.Validate found problems (admins only).
	Forced bool
	// The manager rules apply (DeckEditable at At); admins skip them.
	Open bool
}

// Regelwerk §3.2 (1)-(2): decks are due 60 minutes before the start, and the
// opponent sees their inks from 30 minutes before.
const (
	DeckDeadline  = 60 * time.Minute
	DeckInkReveal = 30 * time.Minute
)

const (
	DecksOpen      = "full"
	DecksEmptyOnly = "empty_only"
	DecksLocked    = "none"
)

// DeckEditable is what a manager may do with a match's decks at now: change
// anything until the inks are revealed, then only fill empty slots until the
// start, and nothing once the match is live or has a result. An undated
// match stays open.
func DeckEditable(scheduledAt *string, hasResult, isLive bool, now time.Time) string {
	if hasResult || isLive {
		return DecksLocked
	}
	if scheduledAt == nil {
		return DecksOpen
	}
	start, err := time.Parse(time.RFC3339, *scheduledAt)
	switch {
	case err != nil:
		return DecksOpen
	case !now.Before(start):
		return DecksLocked
	case !now.Before(start.Add(-DeckInkReveal)):
		return DecksEmptyOnly
	}
	return DecksOpen
}

// deckEditable reads the match inside the write, so a date or result set
// since the caller looked can't be bypassed. A draft room the judge opened
// early counts as past the ink reveal.
func deckEditable(ctx context.Context, tx *sql.Tx, matchID int64, now time.Time) (string, error) {
	var scheduledAt *string
	var hasResult, isLive bool
	err := tx.QueryRowContext(ctx, "SELECT scheduled_at, has_result, is_live FROM matches WHERE id = ?", matchID).
		Scan(&scheduledAt, &hasResult, &isLive)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoMatch
	}
	if err != nil {
		return "", err
	}
	mode := DeckEditable(scheduledAt, hasResult, isLive, now)
	if mode == DecksOpen {
		open, err := roomOpened(ctx, tx, matchID)
		if err != nil {
			return "", err
		}
		if open {
			mode = DecksEmptyOnly
		}
	}
	return mode, nil
}

func deckAudit(ctx context.Context, tx *sql.Tx, by *int64, action string, matchID, teamID, playerID int64, slot int,
	inks string, forced bool) error {
	label, err := matchLabel(ctx, tx, matchID)
	if err != nil {
		return err
	}
	var team, player string
	err = tx.QueryRowContext(ctx, "SELECT t.name, p.name FROM teams t, players p WHERE t.id = ? AND p.id = ?",
		teamID, playerID).Scan(&team, &player)
	if err != nil {
		return err
	}
	return auditPlayerEntry(ctx, tx, by, &playerID, action, label, map[string]any{
		"team": team, "slot": slot, "player": player, "ink": inks, "forced": forced,
	})
}

const markMatchEdited = "UPDATE matches SET edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?"

// SaveDeck puts a deck into a slot, replacing the one there (which keeps its
// id, so pairings still name it). created tells whether the slot was empty.
// The match counts as edited, so an import run keeps its decks. After the
// ink reveal a manager may still replace a deck the judge rejected; a
// replaced deck loses the judge's check (a deck_resubmit room event).
func (s *Store) SaveDeck(ctx context.Context, w DeckWrite, by *int64) (created bool, err error) {
	err = s.Write(ctx, func(tx *sql.Tx) error {
		mode := DecksOpen
		if w.Open {
			var err error
			if mode, err = deckEditable(ctx, tx, w.MatchID, w.At); err != nil {
				return err
			}
			if mode == DecksLocked {
				return ErrDeckLocked
			}
		}
		f, err := matchCompetitionFormat(ctx, tx, w.MatchID)
		if errors.Is(err, ErrUnknownMatch) {
			return ErrNoMatch
		}
		if err != nil {
			return err
		}
		dach := f == league.FormatDACH2027
		if err := authorizeDeckWrite(ctx, tx, by, w.MatchID, w.TeamID, dach, w.At); err != nil {
			return err
		}
		if dach && (w.Slot < 1 || w.Slot > draft.DuelLineupSize) {
			return ErrDeckSlot
		}
		if err := checkDeckPlayer(ctx, tx, w.MatchID, w.TeamID, w.PlayerID, dach, w.At); err != nil {
			return err
		}
		var taken bool
		err = tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM deck_submissions WHERE match_id = ? AND team_id = ? AND player_id = ? AND slot <> ?)`,
			w.MatchID, w.TeamID, w.PlayerID, w.Slot).Scan(&taken)
		if err != nil {
			return err
		}
		if taken {
			return ErrDeckPlayerTaken
		}
		var id int64
		var approved, rejected bool
		err = tx.QueryRowContext(ctx, `SELECT id, approved_at IS NOT NULL, rejected_at IS NOT NULL FROM deck_submissions
			WHERE match_id = ? AND team_id = ? AND slot = ?`, w.MatchID, w.TeamID, w.Slot).Scan(&id, &approved, &rejected)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			created = true
			_, err = tx.ExecContext(ctx, `
				INSERT INTO deck_submissions (match_id, team_id, slot, player_id, name, inks, list, submitted_at, submitted_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				w.MatchID, w.TeamID, w.Slot, w.PlayerID, w.Name, w.Inks, w.List, stamp(w.At), by)
		case err != nil:
			return err
		case mode == DecksEmptyOnly && !rejected:
			return ErrDeckSlotTaken
		case mode == DecksEmptyOnly && w.Open:
			if seeded, err := roomSeeded(ctx, tx, w.MatchID); err != nil {
				return err
			} else if seeded {
				return ErrDeckSeeded
			}
			fallthrough
		default:
			created = false
			_, err = tx.ExecContext(ctx, `
				UPDATE deck_submissions SET player_id = ?, name = ?, inks = ?, list = ?, submitted_at = ?, submitted_by = ?, `+clearReview+`
				WHERE id = ?`, w.PlayerID, w.Name, w.Inks, w.List, stamp(w.At), by, id)
			if err == nil && (approved || rejected) {
				err = deckResubmitted(ctx, tx, w, id, by)
			}
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, markMatchEdited, w.MatchID); err != nil {
			return err
		}
		action := "deck.update"
		if created {
			action = "deck.submit"
		}
		return deckAudit(ctx, tx, by, action, w.MatchID, w.TeamID, w.PlayerID, w.Slot, w.Inks, w.Forced)
	})
	return created, err
}

func deckResubmitted(ctx context.Context, tx *sql.Tx, w DeckWrite, id int64, by *int64) error {
	var side string
	var scheduledAt *string
	if err := tx.QueryRowContext(ctx, "SELECT CASE WHEN team_a = ? THEN 'a' ELSE 'b' END, scheduled_at FROM matches WHERE id = ?",
		w.TeamID, w.MatchID).Scan(&side, &scheduledAt); err != nil {
		return err
	}
	start := parseStamp(scheduledAt)
	late := start != nil && w.At.After(start.Add(-DeckDeadline))
	payload, err := json.Marshal(struct {
		Deck int64  `json:"deck"`
		Team string `json:"team"`
		Slot int    `json:"slot"`
		Inks string `json:"inks"`
		Late bool   `json:"late"`
	}{id, side, w.Slot, w.Inks, late})
	if err != nil {
		return err
	}
	return appendRoomEvents(ctx, tx, w.MatchID, draft.Event{Type: draft.EvDeckResubmit, Team: &w.TeamID, Account: by,
		Payload: payload, At: w.At})
}

// CorrectDeck replaces the list of a deck the judge is checking: a typo or a
// wrong count the team confirmed, fixed without sending the deck back. Who
// plays it and when it was handed in stay, so a correction never makes a
// deck late; the deck's check starts over, for the judge to approve what it
// is now. Until the seeding begins, like a team's own resubmission.
func (s *Store) CorrectDeck(ctx context.Context, matchID, deckID int64, inks, list string, forced bool, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var w DeckWrite
		var approved, rejected, hasResult bool
		err := tx.QueryRowContext(ctx, `SELECT d.team_id, d.slot, d.player_id, d.approved_at IS NOT NULL, d.rejected_at IS NOT NULL, m.has_result
			FROM deck_submissions d JOIN matches m ON m.id = d.match_id WHERE d.id = ? AND d.match_id = ?`, deckID, matchID).
			Scan(&w.TeamID, &w.Slot, &w.PlayerID, &approved, &rejected, &hasResult)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoDeck
		}
		if err != nil {
			return err
		}
		if hasResult {
			return ErrDeckLocked
		}
		if seeded, err := roomSeeded(ctx, tx, matchID); err != nil {
			return err
		} else if seeded {
			return ErrDeckSeeded
		}
		w.MatchID, w.Inks, w.At = matchID, inks, now
		if _, err := tx.ExecContext(ctx, "UPDATE deck_submissions SET inks = ?, list = ?, "+clearReview+" WHERE id = ?", inks, list, deckID); err != nil {
			return err
		}
		if approved || rejected {
			if err := deckResubmitted(ctx, tx, w, deckID, by); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, markMatchEdited, matchID); err != nil {
			return err
		}
		return deckAudit(ctx, tx, by, "deck.correct", matchID, w.TeamID, w.PlayerID, w.Slot, inks, forced)
	})
}

// DeleteDeck empties a slot; open applies the manager rules at now. A deck a
// table names stays, also one of a superseded dach2027 result.
func (s *Store) DeleteDeck(ctx context.Context, matchID, teamID int64, slot int, open bool, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		f, err := matchCompetitionFormat(ctx, tx, matchID)
		if errors.Is(err, ErrUnknownMatch) {
			return ErrNoMatch
		}
		if err != nil {
			return err
		}
		if err := authorizeDeckWrite(ctx, tx, by, matchID, teamID, f == league.FormatDACH2027, now); err != nil {
			return err
		}
		if open {
			switch mode, err := deckEditable(ctx, tx, matchID, now); {
			case err != nil:
				return err
			case mode == DecksLocked:
				return ErrDeckLocked
			case mode == DecksEmptyOnly:
				return ErrDeckSlotTaken
			}
		}
		var id, player int64
		var inks string
		err = tx.QueryRowContext(ctx, "SELECT id, player_id, inks FROM deck_submissions WHERE match_id = ? AND team_id = ? AND slot = ?",
			matchID, teamID, slot).Scan(&id, &player, &inks)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoDeck
		}
		if err != nil {
			return err
		}
		var paired bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pairings WHERE ?1 IN (deck_a, deck_b))
			OR EXISTS (SELECT 1 FROM dach_result_tables WHERE ?1 IN (deck_a, deck_b))`, id).Scan(&paired); err != nil {
			return err
		}
		if paired {
			return ErrDeckInUse
		}
		if err := deckAudit(ctx, tx, by, "deck.delete", matchID, teamID, player, slot, inks, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM deck_submissions WHERE id = ?", id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, markMatchEdited, matchID)
		return err
	})
}

// Printings are every printing of the cards with these keys (decks.Key), the
// oldest first, for decks.Validate.
func (s *Store) Printings(ctx context.Context, keys []string) (map[string][]decks.Printing, error) {
	out := map[string][]decks.Printing{}
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.match_key, c.set_code, coalesce(c.core_legality, '') FROM cards c LEFT JOIN sets s ON s.code = c.set_code
		WHERE c.match_key IN (`+strings.Repeat("?,", len(keys)-1)+`?)
		ORDER BY c.match_key, s.released_at IS NULL, s.released_at, c.set_code, c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var p decks.Printing
		if err := rows.Scan(&key, &p.Set, &p.Core); err != nil {
			return nil, err
		}
		out[key] = append(out[key], p)
	}
	return out, rows.Err()
}

// Sets are the synced card sets, newest first.
func (s *Store) Sets(ctx context.Context) ([]Set, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT code, lorcast_id, name, released_at FROM sets ORDER BY released_at IS NULL, released_at DESC, code DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Set{}
	for rows.Next() {
		var st Set
		if err := rows.Scan(&st.Code, &st.LorcastID, &st.Name, &st.ReleasedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func seasonFormat(ctx context.Context, q querier, seasonID int64) (decks.Format, error) {
	var sets, banned sql.NullString
	err := q.QueryRowContext(ctx, "SELECT legal_sets, banned_cards FROM seasons WHERE id = ?", seasonID).Scan(&sets, &banned)
	if errors.Is(err, sql.ErrNoRows) {
		return decks.Format{}, ErrNoSeason
	}
	if err != nil {
		return decks.Format{}, err
	}
	return parseFormat(seasonID, sets, banned)
}

func parseFormat(seasonID int64, sets, banned sql.NullString) (decks.Format, error) {
	f := decks.Format{BannedCards: []string{}}
	if sets.Valid {
		if err := json.Unmarshal([]byte(sets.String), &f.LegalSets); err != nil {
			return f, fmt.Errorf("seasons.legal_sets of season %d: %w", seasonID, err)
		}
		if f.LegalSets == nil {
			f.LegalSets = []string{}
		}
	}
	if banned.Valid {
		if err := json.Unmarshal([]byte(banned.String), &f.BannedCards); err != nil {
			return f, fmt.Errorf("seasons.banned_cards of season %d: %w", seasonID, err)
		}
	}
	return f, nil
}

// SeasonFormat is a season's deck format. BannedCards is never nil.
func (s *Store) SeasonFormat(ctx context.Context, seasonID int64) (decks.Format, error) {
	return seasonFormat(ctx, s.db, seasonID)
}

func auditFormat(f decks.Format) map[string]any {
	sets, banned := "Kernformat", "–"
	if f.LegalSets != nil {
		sets = strings.Join(f.LegalSets, ", ")
	}
	if len(f.BannedCards) > 0 {
		banned = strings.Join(f.BannedCards, "; ")
	}
	return map[string]any{"legalSets": sets, "bannedCards": banned}
}

// SetSeasonFormat sets a season's deck format. Set codes must be synced sets
// and are kept in release order; banned cards must name a synced card and are
// kept by its full name.
func (s *Store) SetSeasonFormat(ctx context.Context, seasonID int64, f decks.Format, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		name, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		old, err := seasonFormat(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		next := decks.Format{BannedCards: []string{}}
		var setsValue, bannedValue any
		if f.LegalSets != nil {
			next.LegalSets = []string{}
			known := map[string]bool{}
			rows, err := tx.QueryContext(ctx, "SELECT code FROM sets ORDER BY released_at IS NULL, released_at, code")
			if err != nil {
				return err
			}
			var order []string
			for rows.Next() {
				var code string
				if err := rows.Scan(&code); err != nil {
					rows.Close()
					return err
				}
				known[code] = true
				order = append(order, code)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, code := range f.LegalSets {
				if !known[code] {
					return &UnknownSetError{code}
				}
			}
			for _, code := range order {
				if slices.Contains(f.LegalSets, code) {
					next.LegalSets = append(next.LegalSets, code)
				}
			}
			b, _ := json.Marshal(next.LegalSets)
			setsValue = string(b)
		}
		for _, card := range f.BannedCards {
			var full string
			err := tx.QueryRowContext(ctx, `
				SELECT name || coalesce(' - ' || version, '') FROM cards WHERE match_key = ? ORDER BY `+printingOrder+` LIMIT 1`,
				decks.Key(card)).Scan(&full)
			if errors.Is(err, sql.ErrNoRows) {
				return &UnknownCardError{card}
			}
			if err != nil {
				return err
			}
			if !slices.Contains(next.BannedCards, full) {
				next.BannedCards = append(next.BannedCards, full)
			}
		}
		if len(next.BannedCards) > 0 {
			b, _ := json.Marshal(next.BannedCards)
			bannedValue = string(b)
		}
		diff := changed(auditFormat(old), auditFormat(next))
		if len(diff["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE seasons SET legal_sets = ?, banned_cards = ? WHERE id = ?",
			setsValue, bannedValue, seasonID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "season.format", name, diff)
	})
}

type DeckMatchStatus struct {
	MatchRef
	Own, Opponent int
}

// TeamDeckMatches are a team's matches in a season, in date order (undated last).
func (s *Store) TeamDeckMatches(ctx context.Context, teamID, seasonID int64) ([]DeckMatchStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.season_id, m.stage, md.no, md.date_from, md.date_to,
		       ta.id, ta.slug, ta.name, tb.id, tb.slug, tb.name,
		       m.scheduled_at, m.published, m.has_result, m.is_live, `+matchFormatColumns+`,
		       (SELECT count(*) FROM deck_submissions d WHERE d.match_id = m.id AND d.team_id = ?1),
		       (SELECT count(*) FROM deck_submissions d WHERE d.match_id = m.id AND d.team_id <> ?1)
		FROM matches m
		LEFT JOIN matchdays md ON md.id = m.matchday_id
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		WHERE m.season_id = ?2 AND ?1 IN (m.team_a, m.team_b)
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at, md.no, m.id`, teamID, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeckMatchStatus{}
	for rows.Next() {
		var d DeckMatchStatus
		m := &d.MatchRef
		err := rows.Scan(&m.ID, &m.SeasonID, &m.Stage, &m.MatchdayNo, &m.MatchdayFrom, &m.MatchdayTo,
			&m.TeamA.ID, &m.TeamA.Slug, &m.TeamA.Name, &m.TeamB.ID, &m.TeamB.Slug, &m.TeamB.Name,
			&m.ScheduledAt, &m.Published, &m.HasResult, &m.IsLive, &m.Format, &m.MatchdayReportBy, &d.Own, &d.Opponent)
		if err != nil {
			return nil, err
		}
		m.IsA = m.TeamA.ID == teamID
		out = append(out, d)
	}
	return out, rows.Err()
}
