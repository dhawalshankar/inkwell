package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"inkwell/internal/roster"
)

// Corrections of an addition or transfer that was entered wrongly (§9). The
// stint stays on record, and so do decks, lineups and results that name it.

var (
	ErrInitialMembership = errors.New("membership is part of the initial roster")
	ErrMembershipVoided  = errors.New("membership was voided")
	ErrLaterTransfer     = errors.New("a later transfer started from this membership")
	ErrSlotUnchanged     = errors.New("membership starts at that slot already")
)

// SlotTooEarlyError is a start before the first slot the registration day allows.
type SlotTooEarlyError struct{ Earliest, LastMatchday int }

func (e *SlotTooEarlyError) Error() string {
	return fmt.Sprintf("registered too late for a start before slot %d", e.Earliest)
}

// StintInUseError names a duel that relies on the stint.
type StintInUseError struct {
	MatchID            int64
	Slot, LastMatchday int
	// The official result names the player; otherwise only a lineup does.
	Played bool
}

func (e *StintInUseError) Error() string {
	return fmt.Sprintf("match %d in slot %d names the player (played: %v)", e.MatchID, e.Slot, e.Played)
}

type dachStint struct {
	id, seasonID, teamID, playerID int64
	kind                           roster.Kind
	joinedAt                       string
	leftAt                         *string
	effective                      *int
	transferFrom, createdBy        *int64
}

func correctableStint(ctx context.Context, q querier, id int64) (dachStint, error) {
	st := dachStint{id: id}
	var voided bool
	err := q.QueryRowContext(ctx, `SELECT season_id, team_id, player_id, kind, joined_at, left_at, effective_matchday, transfer_from, created_by,
			voided_at IS NOT NULL FROM roster_memberships WHERE id = ?`, id).
		Scan(&st.seasonID, &st.teamID, &st.playerID, &st.kind, &st.joinedAt, &st.leftAt, &st.effective, &st.transferFrom, &st.createdBy, &voided)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return st, ErrNoMembership
	case err != nil:
		return st, err
	case st.kind == roster.KindInitial:
		return st, ErrInitialMembership
	case voided:
		return st, ErrMembershipVoided
	}
	return st, nil
}

func lastMatchday(windows []roster.Window) int {
	if len(windows) == 0 {
		return 0
	}
	return windows[len(windows)-1].No
}

// earliestSlot is the first fixture slot a stint registered at joinedAt may
// start with: the one §9 gives it, or where that is open, the first one whose
// window hadn't ended on that day. Duels of earlier matchdays stay closed to
// it even when they are postponed.
func earliestSlot(windows []roster.Window, joinedAt string) (int, error) {
	at, err := time.Parse(time.RFC3339, joinedAt)
	if err != nil {
		return 0, err
	}
	day := at.In(scheduleZone).Format(time.DateOnly)
	if t := roster.TimingOn(windows, day); t.Effective != nil {
		return *t.Effective, nil
	}
	return nextSlot(windows, day), nil
}

// stintUses are the duels that name the player for the team during the
// stint: in the current result, or without one in the lineup that counts.
func stintUses(ctx context.Context, q querier, st dachStint) ([]StintInUseError, error) {
	windows, err := seasonWindows(ctx, q, st.seasonID)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `
		WITH duels AS (
			SELECT m.id, m.scheduled_at, m.team_a = ?2 AS is_a,
			       (SELECT r.id FROM dach_results r WHERE r.match_id = m.id AND r.superseded_at IS NULL) AS result,
			       (SELECT max(e.seq) FROM room_events e WHERE e.match_id = m.id AND e.type = 'lineup' AND e.team_id = ?2
			          AND e.seq > coalesce((SELECT max(x.seq) FROM room_events x WHERE x.match_id = m.id AND x.type = 'reset'), 0)) AS lineup
			FROM matches m WHERE m.season_id = ?1 AND ?2 IN (m.team_a, m.team_b)),
		named AS (
			SELECT d.id, 1 AS played,
			       coalesce((SELECT e.created_at FROM room_events e WHERE e.match_id = d.id AND e.seq = d.lineup), d.scheduled_at, r.published_at) AS at
			FROM duels d JOIN dach_results r ON r.id = d.result
			WHERE EXISTS (SELECT 1 FROM dach_result_tables t WHERE t.result_id = r.id AND ?3 = CASE WHEN d.is_a THEN t.player_a ELSE t.player_b END)
			UNION ALL
			SELECT d.id, 0, e.created_at
			FROM duels d JOIN room_events e ON e.match_id = d.id AND e.seq = d.lineup
			WHERE d.result IS NULL AND EXISTS (SELECT 1 FROM json_each(e.payload, '$.entries') l WHERE l.value ->> 'player' = ?3))
		SELECT id, played FROM named WHERE at >= ?4 AND (?5 IS NULL OR at < ?5) ORDER BY at, id`,
		st.seasonID, st.teamID, st.playerID, st.joinedAt, st.leftAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StintInUseError
	for rows.Next() {
		u := StintInUseError{LastMatchday: lastMatchday(windows)}
		if err := rows.Scan(&u.MatchID, &u.Played); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if _, out[i].Slot, err = fixtureSlot(ctx, q, out[i].MatchID, st.teamID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func onlyAdmin(a roster.Actor) bool { return a.Admin }

// CorrectDACHStart changes the first fixture slot of an addition or transfer.
func (s *Store) CorrectDACHStart(ctx context.Context, membershipID int64, slot int, reason string, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := correctableStint(ctx, tx, membershipID)
		if err != nil {
			return err
		}
		if err := authorizeDACH(ctx, tx, by, st.seasonID, st.teamID, now, onlyAdmin); err != nil {
			return err
		}
		windows, err := seasonWindows(ctx, tx, st.seasonID)
		if err != nil {
			return err
		}
		last := lastMatchday(windows)
		if slot < roster.Preseason || slot > roster.AfterRegular(last) {
			return ErrBadSlot
		}
		earliest, err := earliestSlot(windows, st.joinedAt)
		if err != nil {
			return err
		}
		if slot < earliest {
			return &SlotTooEarlyError{earliest, last}
		}
		if st.effective != nil && *st.effective == slot {
			return ErrSlotUnchanged
		}
		uses, err := stintUses(ctx, tx, st)
		if err != nil {
			return err
		}
		for _, u := range uses {
			if u.Slot < slot {
				return &u
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE roster_memberships SET effective_matchday = ?, ruling = ?, ruled_by = ? WHERE id = ?",
			slot, reason, by, st.id); err != nil {
			return err
		}
		name, err := stintPlayer(ctx, tx, st)
		if err != nil {
			return err
		}
		return auditPlayerEntry(ctx, tx, by, &st.playerID, "roster.correct", name, map[string]any{"membership": st.id, "from": st.effective, "to": slot, "reason": reason})
	})
}

// VoidDACHAddition undoes an addition or transfer that was a mistake: the
// team gets the addition back, and whoever left in the same step returns, if
// their roster has room and they are on no other by now.
func (s *Store) VoidDACHAddition(ctx context.Context, membershipID int64, reason string, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := correctableStint(ctx, tx, membershipID)
		if err != nil {
			return err
		}
		if err := authorizeDACH(ctx, tx, by, st.seasonID, st.teamID, now, onlyAdmin); err != nil {
			return err
		}
		var later bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM roster_memberships WHERE transfer_from = ? AND voided_at IS NULL)", st.id).Scan(&later); err != nil {
			return err
		}
		if later {
			return ErrLaterTransfer
		}
		uses, err := stintUses(ctx, tx, st)
		if err != nil {
			return err
		}
		for _, u := range uses {
			if u.Played {
				return &u
			}
		}
		if len(uses) > 0 {
			return &uses[0]
		}
		if st.leftAt == nil {
			if err := endMembership(ctx, tx, st.id, by, now); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE roster_memberships SET voided_at = ?, voided_by = ?, void_reason = ? WHERE id = ?",
			stamp(now), by, reason, st.id); err != nil {
			return err
		}
		restored, err := restoreDeparted(ctx, tx, st, now)
		if err != nil {
			return err
		}
		name, err := stintPlayer(ctx, tx, st)
		if err != nil {
			return err
		}
		return auditPlayerEntry(ctx, tx, by, &st.playerID, "roster.void", name, map[string]any{"membership": st.id, "kind": st.kind, "reason": reason, "restored": restored})
	})
}

// restoreDeparted reopens the stints that ended in the step that created st:
// the player's own on the team they came from, and the one of the player who
// made room for them. A step stamps all its rows alike.
func restoreDeparted(ctx context.Context, tx *sql.Tx, st dachStint, now time.Time) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.team_id, m.player_id FROM roster_memberships m JOIN players p ON p.id = m.player_id
		WHERE m.season_id = ?1 AND m.left_at = ?2 AND m.left_by IS ?3 AND m.id <> ?4 AND m.voided_at IS NULL AND p.erased_at IS NULL
		  AND (m.id = ?5 OR m.team_id = ?6 AND m.player_id <> ?7)
		  AND NOT EXISTS (SELECT 1 FROM roster_memberships o WHERE o.season_id = m.season_id AND o.player_id = m.player_id AND o.left_at IS NULL)
		  AND (SELECT count(*) FROM roster_memberships o WHERE o.season_id = m.season_id AND o.team_id = m.team_id AND o.left_at IS NULL) < ?8
		ORDER BY m.id`, st.seasonID, st.joinedAt, st.createdBy, st.id, st.transferFrom, st.teamID, st.playerID, roster.DACH2027.MaxPlayers)
	if err != nil {
		return nil, err
	}
	var found []dachStint
	for rows.Next() {
		var d dachStint
		if err := rows.Scan(&d.id, &d.teamID, &d.playerID); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []int64{}
	for _, d := range found {
		err := checkJoinAuthority(ctx, tx, st.seasonID, d.teamID, d.playerID, now)
		if errors.Is(err, ErrStakeholderConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE roster_memberships SET left_at = NULL, left_by = NULL WHERE id = ?", d.id); err != nil {
			return nil, err
		}
		out = append(out, d.playerID)
	}
	return out, nil
}

func stintPlayer(ctx context.Context, q querier, st dachStint) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, "SELECT name FROM players WHERE id = ?", st.playerID).Scan(&name)
	return name, err
}
