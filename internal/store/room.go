package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"inkwell/internal/draft"
)

// The live draft room (Phase 4): room_events are the record, and every row a
// room writes elsewhere is materialised from their replay, live or by
// ReconstructDrafts.

var ErrNoRoom = errors.New("no such match")

const clearReview = "approved_by = NULL, approved_at = NULL, rejected_by = NULL, rejected_at = NULL, rejected_reason = NULL"

func (s *Store) Room(ctx context.Context, matchID int64) (draft.Room, error) {
	return room(ctx, s.db, matchID)
}

func parseStamp(v *string) *time.Time {
	if v == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339, *v)
	if err != nil {
		return nil
	}
	return &t
}

func room(ctx context.Context, q querier, id int64) (draft.Room, error) {
	r := draft.Room{Match: draft.Match{ID: id}}
	m := &r.Match
	if err := roomMatch(ctx, q, id, m, &r.TeamA, &r.TeamB); err != nil {
		return r, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT d.id, d.team_id, d.player_id, d.slot, d.inks, p.name, p.slug, d.list, d.submitted_at,
		       d.approved_at IS NOT NULL, d.rejected_at IS NOT NULL, d.rejected_reason
		FROM deck_submissions d JOIN players p ON p.id = d.player_id
		WHERE d.match_id = ? ORDER BY d.team_id, d.slot`, id)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var d draft.Deck
		var submitted *string
		if err := rows.Scan(&d.ID, &d.TeamID, &d.PlayerID, &d.Slot, &d.Inks, &d.Player, &d.PlayerSlug, &d.List, &submitted,
			&d.Approved, &d.Rejected, &d.Reason); err != nil {
			return r, err
		}
		d.SubmittedAt = parseStamp(submitted)
		r.Decks = append(r.Decks, d)
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	rows.Close()
	r.Events, err = roomEvents(ctx, q, id)
	return r, err
}

// roomMatch reads the match a room is for. Format is "" for a legacy match,
// so draft.Replay refuses to replay a duel as a legacy room.
func roomMatch(ctx context.Context, q querier, id int64, m *draft.Match, a, b *draft.Team) error {
	var scheduled *string
	var format string
	err := q.QueryRowContext(ctx, `
		SELECT m.season_id, m.team_a, m.team_b, m.stage, md.no, m.scheduled_at, m.judge_id, m.has_result, m.is_live, m.published,
		       coalesce(m.competition_format, 'legacy'), ta.slug, ta.name, tb.slug, tb.name
		FROM matches m LEFT JOIN matchdays md ON md.id = m.matchday_id
		JOIN teams ta ON ta.id = m.team_a JOIN teams tb ON tb.id = m.team_b
		WHERE m.id = ?`, id).Scan(&m.SeasonID, &m.TeamA, &m.TeamB, &m.Stage, &m.MatchdayNo, &scheduled, &m.JudgeID,
		&m.HasResult, &m.IsLive, &m.Published, &format, &a.Slug, &a.Name, &b.Slug, &b.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoRoom
	}
	if err != nil {
		return err
	}
	m.ID = id
	if format != "legacy" {
		m.Format = format
	}
	m.ScheduledAt = parseStamp(scheduled)
	a.ID, b.ID = m.TeamA, m.TeamB
	return nil
}

func roomEvents(ctx context.Context, q querier, id int64) ([]draft.Event, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT seq, type, team_id, account_id, payload, created_at FROM room_events WHERE match_id = ? ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []draft.Event
	for rows.Next() {
		var e draft.Event
		var payload, at string
		if err := rows.Scan(&e.Seq, &e.Type, &e.Team, &e.Account, &payload, &at); err != nil {
			return nil, err
		}
		e.Payload = json.RawMessage(payload)
		if t := parseStamp(&at); t != nil {
			e.At = *t
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func resetEvent(by *int64, now time.Time) draft.Event {
	return draft.Event{Type: draft.EvReset, Account: by, Payload: json.RawMessage("{}"), At: now}
}

// appendRoomEvents numbers evs after the match's last event; the IMMEDIATE
// transaction keeps two writers from taking the same number.
func appendRoomEvents(ctx context.Context, tx *sql.Tx, matchID int64, evs ...draft.Event) error {
	var next int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(seq), 0) + 1 FROM room_events WHERE match_id = ?", matchID).Scan(&next); err != nil {
		return err
	}
	for i, e := range evs {
		payload := string(e.Payload)
		if payload == "" {
			payload = "{}"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO room_events (match_id, seq, type, team_id, account_id, payload, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, matchID, next+int64(i), e.Type, e.Team, e.Account, payload, stamp(e.At)); err != nil {
			return err
		}
	}
	return nil
}

// RoomOpened says whether the judge opened the room early (since its last reset).
func (s *Store) RoomOpened(ctx context.Context, matchID int64) (bool, error) {
	return roomOpened(ctx, s.db, matchID)
}

func roomOpened(ctx context.Context, q querier, matchID int64) (bool, error) {
	var open bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM room_events WHERE match_id = ?1 AND type = 'open'
		AND seq > coalesce((SELECT max(seq) FROM room_events WHERE match_id = ?1 AND type = 'reset'), 0))`, matchID).Scan(&open)
	return open, err
}

// roomSeeded: a roll has a winner since the last reset, so the picks have
// begun and a deck the judge rejected can't be swapped any more.
func roomSeeded(ctx context.Context, q querier, matchID int64) (bool, error) {
	var seeded bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM room_events WHERE match_id = ?1 AND type = 'roll_result'
		AND json_extract(payload, '$.winner') IS NOT NULL
		AND seq > coalesce((SELECT max(seq) FROM room_events WHERE match_id = ?1 AND type = 'reset'), 0))`, matchID).Scan(&seeded)
	return seeded, err
}

// roomSeatedTables: the room seated the tables since its last reset, so its
// events hold the match's games.
func roomSeatedTables(ctx context.Context, q querier, matchID int64) (bool, error) {
	var seated bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM room_events WHERE match_id = ?1 AND type = 'seated'
		AND seq > coalesce((SELECT max(seq) FROM room_events WHERE match_id = ?1 AND type = 'reset'), 0))`, matchID).Scan(&seated)
	return seated, err
}

var tableEvents = map[string]bool{draft.EvSeated: true, draft.EvGame: true, draft.EvGameVoid: true, draft.EvTableEnd: true,
	draft.EvDeciderSeated: true, draft.EvFinish: true}

// RoomCommand runs cmd by actor in the room at now and writes what follows
// from it in the same transaction; it returns the room after.
func (s *Store) RoomCommand(ctx context.Context, matchID int64, cmd draft.Command, actor draft.Actor, now time.Time) (draft.Room, error) {
	var out draft.Room
	err := s.Write(ctx, func(tx *sql.Tx) error {
		r, err := room(ctx, tx, matchID)
		if err != nil {
			return err
		}
		st, err := draft.Replay(r, now)
		if err != nil {
			return err
		}
		if cmd.Type == draft.ActWarn {
			if err := roomWarning(ctx, tx, r, st, &cmd, actor, now); err != nil {
				return err
			}
		}
		evs, err := draft.Validate(st, cmd, actor, now)
		if err != nil {
			return err
		}
		if err := appendRoomEvents(ctx, tx, matchID, evs...); err != nil {
			return err
		}
		if r, err = room(ctx, tx, matchID); err != nil {
			return err
		}
		next, err := draft.Replay(r, now)
		if err != nil {
			return err
		}
		results, seated := false, false
		for _, e := range evs {
			results = results || tableEvents[e.Type]
			seated = seated || e.Type == draft.EvSeated
		}
		if err := materialize(ctx, tx, r, next, results, seated); err != nil {
			return err
		}
		if cmd.Type != draft.ActWarn {
			if err := auditRoom(ctx, tx, &actor.Account, matchID, evs[0]); err != nil {
				return err
			}
		}
		out, err = room(ctx, tx, matchID)
		return err
	})
	return out, err
}

func roomWarning(ctx context.Context, tx *sql.Tx, r draft.Room, st draft.State, cmd *draft.Command, actor draft.Actor, now time.Time) error {
	if err := st.Allowed(draft.ActWarn, actor.Viewer, now); err != nil {
		return err
	}
	team := r.Match.TeamA
	switch cmd.Team {
	case draft.SideA:
	case draft.SideB:
		team = r.Match.TeamB
	default:
		return draft.ErrTeam
	}
	id, err := createWarning(ctx, tx, r.Match.SeasonID, WarningSettings{TeamID: team, PlayerID: cmd.Player, MatchID: &r.Match.ID,
		CategoryID: cmd.Category, Note: strings.TrimSpace(cmd.Note)}, nil, &actor.Account)
	if err != nil {
		return err
	}
	w, err := warning(ctx, tx, id)
	if err != nil {
		return err
	}
	cmd.Warning, cmd.PlayerName, cmd.CategoryName = id, w.PlayerName, w.CategoryName
	return nil
}

func auditRoom(ctx context.Context, tx *sql.Tx, by *int64, matchID int64, e draft.Event) error {
	target, err := matchTarget(ctx, tx, matchID)
	if err != nil {
		return err
	}
	detail := map[string]any{}
	if err := json.Unmarshal(e.Payload, &detail); err != nil {
		return err
	}
	if e.Type == draft.EvPick {
		delete(detail, "deck")
	}
	return audit(ctx, tx, by, "room."+e.Type, target, detail)
}

// materialize writes what st says into the room's deck reviews and, with
// results, its tables, games and live flag. publish also publishes the
// match: when the room seats it, and when ReconstructDrafts rebuilds it.
// Other reports leave published alone, so an admin who took a live match
// off the public pages keeps it off, and its result waits for publishing.
func materialize(ctx context.Context, tx *sql.Tx, r draft.Room, st draft.State, results, publish bool) error {
	for _, d := range r.Decks {
		rev := st.Review(d.ID)
		var err error
		switch rev.Status {
		case draft.StatusApproved:
			_, err = tx.ExecContext(ctx, `UPDATE deck_submissions SET `+clearReview+`, approved_by = ?, approved_at = ? WHERE id = ?`,
				rev.By, stamp(rev.At), d.ID)
		case draft.StatusRejected:
			_, err = tx.ExecContext(ctx, `UPDATE deck_submissions SET `+clearReview+`, rejected_by = ?, rejected_at = ?, rejected_reason = ? WHERE id = ?`,
				rev.By, stamp(rev.At), rev.Reason, d.ID)
		default:
			_, err = tx.ExecContext(ctx, `UPDATE deck_submissions SET `+clearReview+` WHERE id = ?`, d.ID)
		}
		if err != nil {
			return err
		}
	}
	tables, complete := st.Result()
	if !results || len(tables) == 0 {
		return nil
	}
	m, err := resultMatch(ctx, tx, r.Match.ID)
	if err != nil {
		return err
	}
	res := Result{Complete: complete, Tables: []ResultTable{}}
	for _, t := range tables {
		rt := ResultTable{No: t.No, PlayerA: &t.PlayerA, PlayerB: &t.PlayerB, InkA: &t.InkA, InkB: &t.InkB, DeckA: &t.DeckA, DeckB: &t.DeckB,
			Games: []ResultGame{}}
		for _, g := range t.Games {
			at := stamp(g.At)
			rt.Games = append(rt.Games, ResultGame{No: g.No, Winner: g.Winner, Overtime: g.Overtime, Awarded: g.Awarded, AOnPlay: &g.AOnPlay,
				RecordedBy: g.By, RecordedAt: &at})
		}
		res.Tables = append(res.Tables, rt)
	}
	if err := saveResult(ctx, tx, m, res, nil); err != nil {
		return err
	}
	if !complete {
		if _, err := tx.ExecContext(ctx, "UPDATE matches SET is_live = 1 WHERE id = ?", r.Match.ID); err != nil {
			return err
		}
	}
	if publish {
		_, err = tx.ExecContext(ctx, "UPDATE matches SET published = 1 WHERE id = ?", r.Match.ID)
	}
	return err
}

type ReconstructError struct {
	Match int64
	Err   error
}

// ReconstructErrors are the rooms ReconstructDrafts couldn't rebuild; the
// others are rebuilt anyway.
type ReconstructErrors []ReconstructError

func (e ReconstructErrors) Error() string {
	parts := make([]string, len(e))
	for i, f := range e {
		parts[i] = fmt.Sprintf("match %d: %v", f.Match, f.Err)
	}
	return "reconstruct drafts: " + strings.Join(parts, "; ")
}

// ReconstructDrafts writes again what the room events of one match, or of
// every match with any, say: deck reviews, tables, games, live and
// published. Matches with a result are skipped; their result may have been
// edited since.
func (s *Store) ReconstructDrafts(ctx context.Context, matchID *int64, by *int64) (rebuilt, skipped []int64, err error) {
	rebuilt, skipped = []int64{}, []int64{}
	type candidate struct {
		id        int64
		hasResult bool
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.id, m.has_result FROM matches m
		WHERE ((?1 IS NULL AND m.id IN (SELECT match_id FROM room_events)) OR m.id = ?1)
		  AND m.competition_format IS NOT 'dach2027' ORDER BY m.id`, matchID)
	if err != nil {
		return nil, nil, err
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.hasResult); err != nil {
			rows.Close()
			return nil, nil, err
		}
		list = append(list, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if matchID != nil && len(list) == 0 {
		return nil, nil, ErrNoRoom
	}
	var failed ReconstructErrors
	for _, c := range list {
		if c.hasResult {
			skipped = append(skipped, c.id)
			continue
		}
		err := s.Write(ctx, func(tx *sql.Tx) error {
			r, err := room(ctx, tx, c.id)
			if err != nil {
				return err
			}
			st, err := draft.Replay(r, time.Now())
			if err != nil {
				return err
			}
			if err := materialize(ctx, tx, r, st, true, true); err != nil {
				return err
			}
			target, err := matchTarget(ctx, tx, c.id)
			if err != nil {
				return err
			}
			return audit(ctx, tx, by, "room.reconstruct", target, map[string]any{"events": len(r.Events)})
		})
		if err != nil {
			failed = append(failed, ReconstructError{c.id, err})
			continue
		}
		rebuilt = append(rebuilt, c.id)
	}
	if len(failed) > 0 {
		return rebuilt, skipped, failed
	}
	return rebuilt, skipped, nil
}
