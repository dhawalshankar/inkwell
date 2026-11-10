package store

import (
	"context"
	"database/sql"
	"time"
)

// When a judge or streamer can take a match: windows of at most
// MaxJudgeSlotLength, at most MaxJudgeSlots of them not yet ended.

type slotTable struct{ table, owner string }

var (
	judgeSlots    = slotTable{"judge_slots", "account_id"}
	streamerSlots = slotTable{"streamer_slots", "streamer_id"}
)

func (s *Store) availability(ctx context.Context, t slotTable, owner int64, now time.Time) ([]ScheduleSlot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, starts_at, ends_at, note FROM `+t.table+`
		WHERE `+t.owner+` = ? AND ends_at > ? ORDER BY starts_at, id`, owner, stamp(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleSlot{}
	for rows.Next() {
		var sl ScheduleSlot
		if err := rows.Scan(&sl.ID, &sl.StartsAt, &sl.EndsAt, &sl.Note); err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

func (s *Store) createAvailability(ctx context.Context, t slotTable, owner int64, start, end time.Time, note *string, now time.Time) error {
	switch {
	case !start.After(now):
		return ErrSlotPast
	case end.Sub(start) > MaxJudgeSlotLength:
		return ErrSlotTooLong
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+t.table+" WHERE "+t.owner+" = ? AND ends_at > ?", owner, stamp(now)).Scan(&n); err != nil {
			return err
		}
		if n >= MaxJudgeSlots {
			return ErrTooManySlots
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO "+t.table+" ("+t.owner+", starts_at, ends_at, note, created_at) VALUES (?, ?, ?, ?, ?)",
			owner, stamp(start), stamp(end), note, stamp(now))
		return err
	})
}

func (s *Store) deleteAvailability(ctx context.Context, t slotTable, owner, id int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM "+t.table+" WHERE id = ? AND "+t.owner+" = ?", id, owner)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoSlot
			}
			return err
		}
		return nil
	})
}
