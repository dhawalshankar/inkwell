package jobs

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"
)

func TestScheduleJobBindsDueProposals(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	start := now.Add(72 * time.Hour).Format(time.RFC3339)
	due := now.Add(-time.Minute).Format(time.RFC3339)
	err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 2', 1);
			INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers');
			INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
			INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (1, 1, 'final', 1, 2);
			INSERT INTO schedule_proposals (match_id, team_id, starts_at, respond_by, created_at) VALUES (1, 1, ?, ?, ?)`, start, due, due)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var bound []int64
	detail, err := ScheduleJob(s, func(ids []int64) { bound = ids }).Run(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	var at *string
	if err := s.Write(ctx, func(tx *sql.Tx) error { return tx.QueryRow("SELECT scheduled_at FROM matches WHERE id = 1").Scan(&at) }); err != nil {
		t.Fatal(err)
	}
	if at == nil || *at != start || !slices.Equal(bound, []int64{1}) || detail != "Termine verbindlich geworden: 1" {
		t.Fatalf("scheduled_at %v, bound %v, detail %q", at, bound, detail)
	}
}
