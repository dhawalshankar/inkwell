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
	"unicode"
	"unicode/utf8"

	"inkwell/internal/draft"
)

// A league admin may confirm a duel result for a team only as an exception
// with a reason (season-4.md §3). The room records the confirm event; the
// store adds the exception (duel_admin_confirmations) in the same
// transaction, naming the acting account, team, match, revision and time.

var (
	ErrConfirmReason = errors.New("an admin confirming for a team must give a reason of at most 1000 visible characters")
	ErrNotAdmin      = errors.New("account is not an enabled admin")
	// The exception must describe the confirm event it references: the same
	// acting account, team and revision.
	ErrConfirmEvent = errors.New("admin confirmation does not match its confirm event")
)

const confirmReasonMax = 1000

// blankRunes render as nothing although Unicode doesn't class them as
// spaces or format characters.
var blankRunes = []rune{'\u115f', '\u1160', '\u2800', '\u3164', '\uffa0'}

// confirmReason trims the reason and refuses control and format characters
// (bidi overrides, zero-width marks) and a reason without visible text, so
// the audit trail reads as what was typed.
func confirmReason(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ErrConfirmReason
	}
	reason := strings.TrimSpace(raw)
	visible := false
	for _, r := range reason {
		switch {
		case r == '\n' || r == '\t' || r == ' ':
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Co, unicode.Cs) || r == utf8.RuneError:
			return "", ErrConfirmReason
		case unicode.IsSpace(r) || slices.Contains(blankRunes, r):
		default:
			visible = true
		}
	}
	if !visible || utf8.RuneCountInString(reason) > confirmReasonMax {
		return "", ErrConfirmReason
	}
	return reason, nil
}

type DuelAdminConfirmation struct {
	ID, MatchID, EventSeq, TeamID, Revision int64
	AccountID                               *int64
	Reason, ConfirmedAt                     string
}

// DuelAdminConfirmReason is the reason an admin's confirm command carries
// in its Note, trimmed; "" for any other command or actor. Called before
// draft.ValidateDuel, it refuses an admin confirmation without a reason.
func DuelAdminConfirmReason(actor draft.DuelActor, cmd draft.DuelCommand) (string, error) {
	if actor.Role != draft.RoleAdmin || cmd.Type != draft.ActConfirm {
		return "", nil
	}
	return confirmReason(cmd.Note)
}

// recordDuelAdminConfirmations writes the exception for each confirm event
// in evs that an admin made. Call it in the room's transaction after the
// events are appended: the rows reference them.
func recordDuelAdminConfirmations(ctx context.Context, tx *sql.Tx, r draft.DuelRoom, actor draft.DuelActor, reason string, evs []draft.Event, now time.Time) error {
	if actor.Role != draft.RoleAdmin {
		return nil
	}
	for _, e := range evs {
		if e.Type != draft.EvConfirm {
			continue
		}
		var p struct {
			Team     string `json:"team"`
			Revision int64  `json:"revision"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		var team int64
		switch p.Team {
		case draft.SideA:
			team = r.Match.TeamA
		case draft.SideB:
			team = r.Match.TeamB
		default:
			return fmt.Errorf("confirm event %d: side %q", e.Seq, p.Team)
		}
		if err := recordDuelAdminConfirmation(ctx, tx, DuelAdminConfirmation{
			MatchID: r.Match.ID, EventSeq: e.Seq, TeamID: team, Revision: p.Revision, AccountID: &actor.Account, Reason: reason,
		}, now); err != nil {
			return err
		}
	}
	return nil
}

func recordDuelAdminConfirmation(ctx context.Context, tx *sql.Tx, c DuelAdminConfirmation, now time.Time) error {
	reason, err := confirmReason(c.Reason)
	if err != nil {
		return err
	}
	if c.AccountID == nil {
		return ErrNotAdmin
	}
	var admin bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a JOIN account_roles r ON r.account_id = a.id
		WHERE a.id = ? AND a.disabled_at IS NULL AND r.role = 'admin')`, *c.AccountID).Scan(&admin); err != nil {
		return err
	}
	if !admin {
		return ErrNotAdmin
	}
	var teamA, teamB int64
	err = tx.QueryRowContext(ctx, "SELECT team_a, team_b FROM matches WHERE id = ? AND competition_format = 'dach2027'", c.MatchID).
		Scan(&teamA, &teamB)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotDuel
	}
	if err != nil {
		return err
	}
	if c.TeamID != teamA && c.TeamID != teamB {
		return ErrNotInMatch
	}
	var ev struct {
		typ, payload  string
		team, account sql.NullInt64
	}
	err = tx.QueryRowContext(ctx, "SELECT type, team_id, account_id, payload FROM room_events WHERE match_id = ? AND seq = ?", c.MatchID, c.EventSeq).
		Scan(&ev.typ, &ev.team, &ev.account, &ev.payload)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: duel %d has no event %d", ErrConfirmEvent, c.MatchID, c.EventSeq)
	}
	if err != nil {
		return err
	}
	var p struct {
		Team     string `json:"team"`
		Revision *int64 `json:"revision"`
	}
	if ev.typ != draft.EvConfirm || json.Unmarshal([]byte(ev.payload), &p) != nil || p.Revision == nil {
		return fmt.Errorf("%w: duel %d event %d is no confirm event", ErrConfirmEvent, c.MatchID, c.EventSeq)
	}
	side := map[string]int64{draft.SideA: teamA, draft.SideB: teamB}[p.Team]
	if !ev.account.Valid || ev.account.Int64 != *c.AccountID || !ev.team.Valid || ev.team.Int64 != c.TeamID ||
		side != c.TeamID || *p.Revision != c.Revision {
		return fmt.Errorf("%w: duel %d event %d", ErrConfirmEvent, c.MatchID, c.EventSeq)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO duel_admin_confirmations (match_id, event_seq, team_id, revision, account_id, reason, confirmed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.MatchID, c.EventSeq, c.TeamID, c.Revision, *c.AccountID, reason, stamp(now)); err != nil {
		return err
	}
	target, err := matchTarget(ctx, tx, c.MatchID)
	if err != nil {
		return err
	}
	return audit(ctx, tx, c.AccountID, "duel.admin_confirm", target, map[string]any{
		"match": c.MatchID, "team": c.TeamID, "revision": c.Revision, "seq": c.EventSeq, "reason": reason, "at": stamp(now),
	})
}

// DuelAdminConfirmations lists the match's admin confirmations, oldest
// first. One counts for the current result only while its revision is the
// room's (an edit invalidates every confirmation).
func (s *Store) DuelAdminConfirmations(ctx context.Context, matchID int64) ([]DuelAdminConfirmation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, match_id, event_seq, team_id, revision, account_id, reason, confirmed_at
		FROM duel_admin_confirmations WHERE match_id = ? ORDER BY event_seq`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DuelAdminConfirmation{}
	for rows.Next() {
		var c DuelAdminConfirmation
		if err := rows.Scan(&c.ID, &c.MatchID, &c.EventSeq, &c.TeamID, &c.Revision, &c.AccountID, &c.Reason, &c.ConfirmedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DuelAdminConfirmationRecord is an admin confirmation with what the history
// page shows of its match. Admin is the account's name, "" when it has none:
// the page never falls back to the email.
type DuelAdminConfirmationRecord struct {
	DuelAdminConfirmation
	Stage      string
	MatchdayNo *int
	TeamA      MatchTeam
	TeamB      MatchTeam
	Admin      string
}

// DuelAdminConfirmationHistory lists the season's admin confirmations,
// newest first.
func (s *Store) DuelAdminConfirmationHistory(ctx context.Context, seasonID int64) ([]DuelAdminConfirmationRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.match_id, c.event_seq, c.team_id, c.revision, c.account_id, c.reason, c.confirmed_at,
			m.stage, md.no, ta.id, ta.slug, ta.name, tb.id, tb.slug, tb.name, coalesce(trim(a.name), '')
		FROM duel_admin_confirmations c
		JOIN matches m ON m.id = c.match_id
		LEFT JOIN matchdays md ON md.id = m.matchday_id
		JOIN teams ta ON ta.id = m.team_a JOIN teams tb ON tb.id = m.team_b
		LEFT JOIN accounts a ON a.id = c.account_id
		WHERE m.season_id = ?
		ORDER BY c.confirmed_at DESC, c.id DESC`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DuelAdminConfirmationRecord{}
	for rows.Next() {
		var c DuelAdminConfirmationRecord
		if err := rows.Scan(&c.ID, &c.MatchID, &c.EventSeq, &c.TeamID, &c.Revision, &c.AccountID, &c.Reason, &c.ConfirmedAt,
			&c.Stage, &c.MatchdayNo, &c.TeamA.ID, &c.TeamA.Slug, &c.TeamA.Name, &c.TeamB.ID, &c.TeamB.Slug, &c.TeamB.Name, &c.Admin); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
