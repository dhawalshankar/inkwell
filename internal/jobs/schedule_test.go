package jobs

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestRunScheduleBindsDueProposals(t *testing.T) {
	s := newStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339)
	due := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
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
	done := make(chan struct{})
	go func() {
		RunSchedule(ctx, s)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var at *string
		err := s.Write(ctx, func(tx *sql.Tx) error { return tx.QueryRow("SELECT scheduled_at FROM matches WHERE id = 1").Scan(&at) })
		if err != nil {
			t.Fatal(err)
		}
		if at != nil && *at == start {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the due proposal wasn't bound")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunSchedule didn't stop")
	}
}
