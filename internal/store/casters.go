package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"inkwell/internal/auth"
)

// Caster links (/caster#token, Phase 5): a read-only briefing for one match,
// made by its streamer or an admin.

var (
	ErrNoCasterLink = errors.New("no such caster link")
	ErrMatchOver    = errors.New("a link for this match would already have expired")
)

const (
	casterAfterMatch = 2 * 24 * time.Hour
	casterUndated    = 30 * 24 * time.Hour
)

// casterExpiry is when a link ends, from the match's date as it is now, so
// a postponed match keeps its links; caster_links.expires_at only records
// what it was when the link was made.
var casterExpiry = `CASE WHEN m.scheduled_at IS NOT NULL
	THEN strftime('%Y-%m-%dT%H:%M:%SZ', m.scheduled_at, '+` + strconv.Itoa(int(casterAfterMatch.Hours()/24)) + ` days')
	ELSE strftime('%Y-%m-%dT%H:%M:%SZ', l.created_at, '+` + strconv.Itoa(int(casterUndated.Hours()/24)) + ` days') END`

type CasterLink struct {
	ID        int64
	MatchID   int64
	Label     *string
	CreatedAt string
	ExpiresAt string
}

// CasterLinks are a match's links that still work, newest first.
func (s *Store) CasterLinks(ctx context.Context, matchID int64, now time.Time) ([]CasterLink, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT * FROM (SELECT l.id, l.match_id, l.label, l.created_at, `+casterExpiry+` AS expires
		FROM caster_links l JOIN matches m ON m.id = l.match_id WHERE l.match_id = ?)
		WHERE expires > ? ORDER BY created_at DESC, id DESC`, matchID, stamp(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CasterLink{}
	for rows.Next() {
		var l CasterLink
		if err := rows.Scan(&l.ID, &l.MatchID, &l.Label, &l.CreatedAt, &l.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateCasterLink returns the link with its token, which only the caller
// ever sees. It works until two days after the match (undated: 30 days).
func (s *Store) CreateCasterLink(ctx context.Context, matchID int64, label *string, by *int64, now time.Time) (CasterLink, string, error) {
	token, hash := auth.NewToken()
	l := CasterLink{MatchID: matchID, Label: label, CreatedAt: stamp(now)}
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := matchTarget(ctx, tx, matchID)
		if err != nil {
			return err
		}
		var scheduledAt *string
		if err := tx.QueryRowContext(ctx, "SELECT scheduled_at FROM matches WHERE id = ?", matchID).Scan(&scheduledAt); err != nil {
			return err
		}
		expires := now.Add(casterUndated)
		if scheduledAt != nil {
			at, err := time.Parse(time.RFC3339, *scheduledAt)
			if err != nil {
				return err
			}
			expires = at.Add(casterAfterMatch)
		}
		if !expires.After(now) {
			return ErrMatchOver
		}
		l.ExpiresAt = stamp(expires)
		if err := tx.QueryRowContext(ctx, `INSERT INTO caster_links (match_id, token_hash, label, created_at, created_by, expires_at)
			VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, matchID, hash, label, l.CreatedAt, by, l.ExpiresAt).Scan(&l.ID); err != nil {
			return err
		}
		detail := map[string]any{"link": l.ID}
		if label != nil {
			detail["label"] = *label
		}
		return audit(ctx, tx, by, "caster_link.create", target, detail)
	})
	if err != nil {
		return CasterLink{}, "", err
	}
	return l, token, nil
}

func (s *Store) DeleteCasterLink(ctx context.Context, matchID, linkID int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM caster_links WHERE id = ? AND match_id = ?", linkID, matchID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoCasterLink
			}
			return err
		}
		target, err := matchTarget(ctx, tx, matchID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "caster_link.delete", target, map[string]any{"link": linkID})
	})
}

func (s *Store) CasterMatch(ctx context.Context, token string, now time.Time) (int64, error) {
	var matchID int64
	err := s.db.QueryRowContext(ctx, `SELECT l.match_id FROM caster_links l JOIN matches m ON m.id = l.match_id
		WHERE l.token_hash = ? AND `+casterExpiry+` > ?`, auth.HashToken(token), stamp(now)).Scan(&matchID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoCasterLink
	}
	return matchID, err
}

// BriefingTeam is one side of a match as the briefing introduces it, with
// the season's roster (captains first).
type BriefingTeam struct {
	ID         int64
	Slug, Name string
	LogoPath   *string
	Division   *int
	Roster     []BriefingPlayer
}

type BriefingPlayer struct {
	Slug, Name string
	// "captain", "player" or "sub".
	Role string
}

func (s *Store) BriefingTeams(ctx context.Context, matchID int64) (a, b BriefingTeam, err error) {
	var seasonID int64
	if err := s.db.QueryRowContext(ctx, "SELECT season_id, team_a, team_b FROM matches WHERE id = ?", matchID).
		Scan(&seasonID, &a.ID, &b.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNoMatch
		}
		return a, b, err
	}
	for _, t := range []*BriefingTeam{&a, &b} {
		err := s.db.QueryRowContext(ctx, `SELECT t.slug, t.name, t.logo_path, st.division FROM teams t
			LEFT JOIN season_teams st ON st.team_id = t.id AND st.season_id = ? WHERE t.id = ?`, seasonID, t.ID).
			Scan(&t.Slug, &t.Name, &t.LogoPath, &t.Division)
		if err != nil {
			return a, b, err
		}
		if t.Roster, err = s.briefingRoster(ctx, seasonID, t.ID); err != nil {
			return a, b, err
		}
	}
	return a, b, nil
}

func (s *Store) briefingRoster(ctx context.Context, seasonID, teamID int64) ([]BriefingPlayer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pl.slug, pl.name, r.role FROM `+seasonRosters+` r JOIN players pl ON pl.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ? ORDER BY r.role <> 'captain', r.role = 'sub', pl.name`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BriefingPlayer{}
	for rows.Next() {
		var p BriefingPlayer
		if err := rows.Scan(&p.Slug, &p.Name, &p.Role); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
