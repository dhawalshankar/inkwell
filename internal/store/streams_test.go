package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"inkwell/internal/league"
)

func TestLocalStreamEditsLeaveTheImport(t *testing.T) {
	ctx := context.Background()
	s := seeded(t)
	if _, err := s.db.Exec("UPDATE streams SET source_id = 'stream:' || match_id"); err != nil {
		t.Fatal(err)
	}
	sourceOf := func(match int64) string {
		var src *string
		if err := s.db.QueryRow("SELECT source_id FROM streams WHERE match_id = ?", match).Scan(&src); err != nil {
			t.Fatal(err)
		}
		if src == nil {
			return "-"
		}
		return *src
	}
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	co := "Neu"
	if err := s.UpdateStream(ctx, 1, 127, "ltd1", &co, false, nil, now); err != nil {
		t.Fatal(err)
	}
	ltd2 := "ltd2"
	if err := s.AssignStream(ctx, 123, ptr(int64(2)), &ltd2, &co, nil, now); err != nil {
		t.Fatal(err)
	}
	stats := StreamStats{StartedAt: "2026-11-03T18:15:00Z", EndedAt: "2026-11-03T21:00:00Z", PeakViewers: 1}
	if err := s.ReportStreamStats(ctx, 1, 122, stats, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := sourceOf(127) + " " + sourceOf(123) + " " + sourceOf(122); got != "- - stream:122" {
		t.Fatalf("source ids = %s", got)
	}
}

func TestDACHSeasonStreamsOnlyOnTheOwnChannel(t *testing.T) {
	ctx := context.Background()
	s := formatStore(t, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (4, 'Saison 4', '2027-02-15', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1);
		INSERT INTO matchdays (id, season_id, no) VALUES (41, 4, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 4, 41, 1, 2), (2, 4, 41, 2, 1);
		INSERT INTO streamers (id, slug, name, created_at) VALUES (1, 'sam', 'Sam', '2026-12-01T00:00:00Z');
		INSERT INTO streams (match_id, streamer_id, channel, claimed_at) VALUES (1, 1, 'ltd1', '2026-12-01T00:00:00Z')`)
	channelOf := func(match int64) any {
		t.Helper()
		var c *string
		if err := s.db.QueryRow("SELECT channel FROM streams WHERE match_id = ?", match).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return orDash(c)
	}
	if err := s.SetCompetitionFormat(ctx, 4, league.FormatDACH2027, nil); err != nil {
		t.Fatal(err)
	}
	if got := channelOf(1); got != "own" {
		t.Errorf("a stream claimed before the format changed is on %v", got)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error { return scheduleStream(ctx, tx, 2, ptr(int64(1)), nil) }); err != nil {
		t.Fatal(err)
	}
	if got := channelOf(2); got != "own" {
		t.Errorf("a stream set in the schedule is on %v", got)
	}
	if err := s.UpdateStream(ctx, 1, 1, "ltd1", nil, true, nil, time.Now()); !errors.Is(err, ErrOwnChannelOnly) {
		t.Errorf("admin moving it to a league channel: %v", err)
	}
}
