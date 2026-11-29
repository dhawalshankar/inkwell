package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The match timer (match_timers): the judge starts, pauses and resets it in
// the draft room; the room and the OBS timer overlay show it.

// MatchTimerLength is a round's time; once it is up, the timer runs on as
// overtime.
const MatchTimerLength = 40 * time.Minute

var ErrTimerState = errors.New("timer can't do that in its state")

type MatchTimer struct {
	// Which table it counts for; nil for the whole match.
	Table    *int
	Duration time.Duration
	// Set while it runs.
	StartedAt *time.Time
	// What ran before StartedAt.
	Elapsed time.Duration
}

// ElapsedAt is how long the timer has run at now.
func (t MatchTimer) ElapsedAt(now time.Time) time.Duration {
	if t.StartedAt == nil || now.Before(*t.StartedAt) {
		return t.Elapsed
	}
	return t.Elapsed + now.Sub(*t.StartedAt)
}

func matchTimer(ctx context.Context, q querier, matchID int64) (MatchTimer, error) {
	t := MatchTimer{Duration: MatchTimerLength}
	var seconds, elapsed int64
	var started *string
	err := q.QueryRowContext(ctx, "SELECT table_no, duration_s, started_at, elapsed_ms FROM match_timers WHERE match_id = ?", matchID).
		Scan(&t.Table, &seconds, &started, &elapsed)
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM matches WHERE id = ?)", matchID).Scan(&exists); err != nil {
			return t, err
		}
		if !exists {
			return t, ErrNoMatch
		}
		return t, nil
	}
	if err != nil {
		return t, err
	}
	t.Duration, t.Elapsed, t.StartedAt = time.Duration(seconds)*time.Second, time.Duration(elapsed)*time.Millisecond, parseStamp(started)
	return t, nil
}

// MatchTimer is the match's timer; one never started is stopped at zero.
func (s *Store) MatchTimer(ctx context.Context, matchID int64) (MatchTimer, error) {
	return matchTimer(ctx, s.db, matchID)
}

// StopTimer pauses the match's timer if it runs: for a finished match, whose
// overlay would otherwise count overtime for ever.
func (s *Store) StopTimer(ctx context.Context, matchID int64, by *int64, now time.Time) error {
	_, err := s.TimerCommand(ctx, matchID, "pause", nil, by, now)
	if errors.Is(err, ErrTimerState) {
		return nil
	}
	return err
}

// ClearTimer puts a timer that was used back to zero, with the room's reset.
func (s *Store) ClearTimer(ctx context.Context, matchID int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM match_timers WHERE match_id = ?", matchID)
		return err
	})
}

// TimerCommand runs start (from zero, for table; a running one starts over),
// pause, resume or reset on the match's timer. The timer is never part of a
// cached response, so it doesn't bump the data version.
func (s *Store) TimerCommand(ctx context.Context, matchID int64, action string, table *int, by *int64, now time.Time) (MatchTimer, error) {
	var t MatchTimer
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var err error
		if t, err = matchTimer(ctx, tx, matchID); err != nil {
			return err
		}
		switch action {
		case "start":
			t.Table, t.Elapsed, t.StartedAt = table, 0, &now
		case "pause":
			if t.StartedAt == nil {
				return ErrTimerState
			}
			// The table stays, so the answer still says what it ran for.
			t.Elapsed, t.StartedAt = t.ElapsedAt(now), nil
		case "resume":
			if t.StartedAt != nil || t.Elapsed == 0 {
				return ErrTimerState
			}
			t.StartedAt = &now
		case "reset":
			t.Table, t.Elapsed, t.StartedAt = nil, 0, nil
		default:
			return ErrTimerState
		}
		var started *string
		if t.StartedAt != nil {
			// Milliseconds, unlike stamp: a pause must not lose up to a second.
			at := t.StartedAt.UTC().Truncate(time.Millisecond)
			v := at.Format("2006-01-02T15:04:05.000Z")
			started, t.StartedAt = &v, &at
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO match_timers (match_id, table_no, duration_s, started_at, elapsed_ms, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (match_id) DO UPDATE SET table_no = excluded.table_no, started_at = excluded.started_at,
				elapsed_ms = excluded.elapsed_ms, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			matchID, t.Table, int64(t.Duration/time.Second), started, t.Elapsed.Milliseconds(), stamp(now), by)
		return err
	})
	return t, err
}
