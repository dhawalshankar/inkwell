package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"inkwell/internal/draft"
)

// Judges (/judge, Phase 5): when they can judge, the matches they claim, the
// warnings they issued, and where their judge kit goes.

var (
	ErrMatchTaken     = errors.New("match already has a judge")
	ErrMatchClosed    = errors.New("match is past, finished or not in the current season")
	ErrNotJudgeOf     = errors.New("caller isn't the match's judge")
	ErrReleaseTooLate = errors.New("the deck check has started")
	ErrNoKit          = errors.New("judge has no shipping address")
)

const (
	MaxJudgeSlots      = 100
	MaxJudgeSlotLength = 24 * time.Hour
	// A claimed match stays on the judge's list this long after it was played.
	judgeHistory = 7 * 24 * time.Hour
)

type JudgeMatch struct {
	ID           int64
	Stage        string
	MatchdayNo   *int
	Division     *int
	ScheduledAt  *string
	TeamA, TeamB MatchTeam
	HasResult    bool
	Fits         bool
}

// CanRelease is whether the judge may still hand the match back: until the
// deck check starts (S−60), or any time before it has a date.
func (m JudgeMatch) CanRelease(now time.Time) bool {
	if m.HasResult {
		return false
	}
	if m.ScheduledAt == nil {
		return true
	}
	at, err := time.Parse(time.RFC3339, *m.ScheduledAt)
	return err == nil && now.Before(at.Add(-draft.ListsBefore))
}

const judgeMatchQuery = `
	SELECT m.id, m.stage, md.no, (SELECT division FROM season_teams WHERE season_id = m.season_id AND team_id = m.team_a),
	       m.scheduled_at, ta.id, ta.slug, ta.name, tb.id, tb.slug, tb.name, m.has_result,
	       EXISTS (SELECT 1 FROM judge_slots s WHERE s.account_id = ?1 AND s.starts_at <= m.scheduled_at AND s.ends_at > m.scheduled_at)
	FROM matches m
	LEFT JOIN matchdays md ON md.id = m.matchday_id
	JOIN teams ta ON ta.id = m.team_a
	JOIN teams tb ON tb.id = m.team_b`

// JudgeMatches are the judge's own matches (from a week ago on, or without a
// result yet; undated last) and the open ones they could claim, each by date.
func (s *Store) JudgeMatches(ctx context.Context, judgeID int64, now time.Time) (mine, open []JudgeMatch, err error) {
	if mine, err = judgeMatches(ctx, s.db, judgeMatchQuery+`
		WHERE m.judge_id = ?1 AND (m.scheduled_at >= ?2 OR NOT m.has_result)
		ORDER BY m.scheduled_at NULLS LAST, m.id`, judgeID, stamp(now.Add(-judgeHistory))); err != nil {
		return nil, nil, err
	}
	open, err = judgeMatches(ctx, s.db, judgeMatchQuery+`
		JOIN seasons se ON se.id = m.season_id AND se.is_current
		WHERE m.judge_id IS NULL AND m.scheduled_at > ?2 AND NOT m.has_result
		ORDER BY m.scheduled_at, m.id`, judgeID, stamp(now))
	return mine, open, err
}

func judgeMatches(ctx context.Context, q querier, query string, args ...any) ([]JudgeMatch, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JudgeMatch{}
	for rows.Next() {
		var m JudgeMatch
		if err := rows.Scan(&m.ID, &m.Stage, &m.MatchdayNo, &m.Division, &m.ScheduledAt, &m.TeamA.ID, &m.TeamA.Slug, &m.TeamA.Name,
			&m.TeamB.ID, &m.TeamB.Slug, &m.TeamB.Name, &m.HasResult, &m.Fits); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ClaimMatch(ctx context.Context, judgeID, matchID int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var judge *int64
		var scheduledAt *string
		var hasResult, current bool
		err := tx.QueryRowContext(ctx, `SELECT m.judge_id, m.scheduled_at, m.has_result OR m.is_live, se.is_current
			FROM matches m JOIN seasons se ON se.id = m.season_id WHERE m.id = ?`, matchID).Scan(&judge, &scheduledAt, &hasResult, &current)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoMatch
		}
		if err != nil {
			return err
		}
		switch {
		case judge != nil:
			return ErrMatchTaken
		case hasResult || !current || scheduledAt == nil || *scheduledAt <= stamp(now):
			return ErrMatchClosed
		}
		if _, err := tx.ExecContext(ctx, "UPDATE matches SET judge_id = ? WHERE id = ? AND judge_id IS NULL", judgeID, matchID); err != nil {
			return err
		}
		target, err := matchTarget(ctx, tx, matchID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, &judgeID, "judge.claim", target, nil)
	})
}

// ReleaseMatch hands the judge's match back, until the deck check starts.
func (s *Store) ReleaseMatch(ctx context.Context, judgeID, matchID int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		ms, err := judgeMatches(ctx, tx, judgeMatchQuery+" WHERE m.id = ?2 AND m.judge_id = ?1", judgeID, matchID)
		if err != nil {
			return err
		}
		if len(ms) == 0 {
			return ErrNotJudgeOf
		}
		if !ms[0].CanRelease(now) {
			return ErrReleaseTooLate
		}
		if _, err := tx.ExecContext(ctx, "UPDATE matches SET judge_id = NULL WHERE id = ?", matchID); err != nil {
			return err
		}
		target, err := matchTarget(ctx, tx, matchID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, &judgeID, "judge.release", target, nil)
	})
}

// JudgeSlots are the judge's windows that haven't ended, by start.
func (s *Store) JudgeSlots(ctx context.Context, judgeID int64, now time.Time) ([]ScheduleSlot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, starts_at, ends_at, note FROM judge_slots
		WHERE account_id = ? AND ends_at > ? ORDER BY starts_at, id`, judgeID, stamp(now))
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

func (s *Store) CreateJudgeSlot(ctx context.Context, judgeID int64, start, end time.Time, note *string, now time.Time) error {
	switch {
	case !start.After(now):
		return ErrSlotPast
	case end.Sub(start) > MaxJudgeSlotLength:
		return ErrSlotTooLong
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM judge_slots WHERE account_id = ? AND ends_at > ?", judgeID, stamp(now)).Scan(&n); err != nil {
			return err
		}
		if n >= MaxJudgeSlots {
			return ErrTooManySlots
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO judge_slots (account_id, starts_at, ends_at, note, created_at) VALUES (?, ?, ?, ?, ?)",
			judgeID, stamp(start), stamp(end), note, stamp(now))
		return err
	})
}

func (s *Store) DeleteJudgeSlot(ctx context.Context, judgeID, id int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM judge_slots WHERE id = ? AND account_id = ?", id, judgeID)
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

type JudgeWarning struct {
	ID           int64
	IssuedAt     string
	MatchID      *int64
	Team         MatchTeam
	PlayerSlug   *string
	PlayerName   *string
	CategoryID   int64
	CategoryName string
	Penalty      string
	Note         string
	RevokedAt    *string
}

// JudgeWarnings are the warnings the account issued, newest first.
func (s *Store) JudgeWarnings(ctx context.Context, judgeID int64) ([]JudgeWarning, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT w.id, w.issued_at, w.match_id, t.id, t.slug, t.name, p.slug, p.name,
		c.id, c.name, c.penalty, w.note, w.revoked_at
		FROM warnings w JOIN teams t ON t.id = w.team_id JOIN warning_categories c ON c.id = w.category_id
		LEFT JOIN players p ON p.id = w.player_id
		WHERE w.issued_by = ? ORDER BY w.issued_at DESC, w.id DESC`, judgeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JudgeWarning{}
	for rows.Next() {
		var w JudgeWarning
		if err := rows.Scan(&w.ID, &w.IssuedAt, &w.MatchID, &w.Team.ID, &w.Team.Slug, &w.Team.Name, &w.PlayerSlug, &w.PlayerName,
			&w.CategoryID, &w.CategoryName, &w.Penalty, &w.Note, &w.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// JudgeKit is what is stored of a judge's shipping address; Address is sealed
// (secretbox) and nil once shipped or deleted.
type JudgeKit struct {
	Address   []byte
	UpdatedAt *string
	ShippedAt *string
}

func (s *Store) JudgeKit(ctx context.Context, judgeID int64) (JudgeKit, error) {
	var k JudgeKit
	err := s.db.QueryRowContext(ctx, "SELECT address, updated_at, shipped_at FROM kit_addresses WHERE account_id = ?", judgeID).
		Scan(&k.Address, &k.UpdatedAt, &k.ShippedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return k, nil
	}
	return k, err
}

// SaveJudgeKit stores a sealed address; saving one after shipping starts over.
func (s *Store) SaveJudgeKit(ctx context.Context, judgeID int64, sealed []byte, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO kit_addresses (account_id, address, updated_at, shipped_at) VALUES (?, ?, ?, NULL)
			ON CONFLICT (account_id) DO UPDATE SET address = excluded.address, updated_at = excluded.updated_at, shipped_at = NULL`,
			judgeID, sealed, stamp(now))
		return err
	})
}

func (s *Store) DeleteJudgeKit(ctx context.Context, judgeID int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE kit_addresses SET address = NULL, updated_at = NULL WHERE account_id = ?", judgeID)
		return err
	})
}

func judgeTarget(ctx context.Context, q querier, judgeID int64) (string, error) {
	var email string
	err := q.QueryRowContext(ctx, `SELECT a.email FROM accounts a JOIN account_roles r ON r.account_id = a.id AND r.role = 'judge'
		WHERE a.id = ?`, judgeID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoAccount
	}
	return email, err
}

// RevealJudgeKit gives an admin the sealed address and records that they looked.
func (s *Store) RevealJudgeKit(ctx context.Context, judgeID int64, by *int64) ([]byte, error) {
	var sealed []byte
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := judgeTarget(ctx, tx, judgeID)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, "SELECT address FROM kit_addresses WHERE account_id = ? AND address IS NOT NULL", judgeID).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoKit
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "judge.kit_viewed", target, nil)
	})
	return sealed, err
}

// ShipJudgeKit marks the kit as sent and deletes the address with it.
func (s *Store) ShipJudgeKit(ctx context.Context, judgeID int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := judgeTarget(ctx, tx, judgeID)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "UPDATE kit_addresses SET address = NULL, shipped_at = ? WHERE account_id = ? AND address IS NOT NULL",
			stamp(now), judgeID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoKit
			}
			return err
		}
		return audit(ctx, tx, by, "judge.kit_shipped", target, nil)
	})
}

type JudgeSummary struct {
	ID          int64
	Name, Email string
	// active, pending (invite not used yet) or disabled.
	Status      string
	Upcoming    int
	LastMatchAt *string
	Slots       int
	HasAddress  bool
	UpdatedAt   *string
	ShippedAt   *string
}

func (s *Store) Judges(ctx context.Context, now time.Time) ([]JudgeSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.name, a.email,
		       CASE WHEN a.disabled_at IS NOT NULL THEN 'disabled' WHEN a.password_hash IS NULL THEN 'pending' ELSE 'active' END,
		       (SELECT count(*) FROM matches m WHERE m.judge_id = a.id AND m.scheduled_at > ?1 AND NOT m.has_result),
		       (SELECT max(m.scheduled_at) FROM matches m WHERE m.judge_id = a.id AND m.scheduled_at <= ?1),
		       (SELECT count(*) FROM judge_slots s WHERE s.account_id = a.id AND s.ends_at > ?1),
		       k.address IS NOT NULL, k.updated_at, k.shipped_at
		FROM accounts a JOIN account_roles r ON r.account_id = a.id AND r.role = 'judge'
		LEFT JOIN kit_addresses k ON k.account_id = a.id
		ORDER BY a.name COLLATE NOCASE, a.email`, stamp(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JudgeSummary{}
	for rows.Next() {
		var j JudgeSummary
		if err := rows.Scan(&j.ID, &j.Name, &j.Email, &j.Status, &j.Upcoming, &j.LastMatchAt, &j.Slots,
			&j.HasAddress, &j.UpdatedAt, &j.ShippedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
