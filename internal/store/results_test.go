package store

import (
	"context"
	"errors"
	"testing"
)

func TestNormalInk(t *testing.T) {
	for in, want := range map[string]string{"steel_amber": "amber_steel", "ruby": "ruby", "amethyst_ruby": "amethyst_ruby"} {
		if got, ok := NormalInk(in); !ok || got != want {
			t.Errorf("NormalInk(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "gold", "ruby_ruby", "amber_ruby_steel", "Amber", "amber_"} {
		if got, ok := NormalInk(in); ok {
			t.Errorf("NormalInk(%q) = %q, want refused", in, got)
		}
	}
}

func resultStore(t *testing.T) (*Store, int64) {
	t.Helper()
	s := openTest(t)
	acc, _ := signUp(t, s, "admin@example.org", "admin")
	if _, err := s.db.Exec(`
		INSERT INTO seasons (id, name) VALUES (1, 'Saison 3');
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'p1', 'P1'), (2, 'p2', 'P2'), (3, 'p3', 'P3');
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (1, 1, 1), (1, 2, 2);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 1, 1, 1, 2);
		-- Imported: player 3 sat for A without being on A's roster.
		INSERT INTO pairings (match_id, table_no, player_a, player_b) VALUES (1, 1, 3, 2);
		INSERT INTO games (match_id, table_no, game_no, winner, recorded_at) VALUES (1, 1, 1, 'a', '2026-09-10T18:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	return s, acc.ID
}

func resultID(n int64) *int64 { return &n }

func TestSaveResultKeepsUnchangedGamesAndReplacesTheRest(t *testing.T) {
	s, by := resultStore(t)
	ctx := context.Background()
	m, err := s.ResultMatch(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.A.Players) != 2 || m.A.Players[0].ID != 1 || m.A.Players[1].ID != 3 || m.A.Players[1].Role != "" {
		t.Fatalf("players of A = %+v", m.A.Players)
	}
	// Player 3 can stay at the table they played.
	r := Result{Tables: []ResultTable{
		{No: 1, PlayerA: resultID(3), PlayerB: resultID(2), Games: []ResultGame{{No: 1, Winner: "a"}, {No: 2, Winner: "b"}}},
		{No: 2, PlayerA: resultID(1), Games: []ResultGame{}},
	}}
	if err := s.SaveResult(ctx, 1, r, &by); err != nil {
		t.Fatal(err)
	}
	var kept, fresh string
	if err := s.db.QueryRow(`SELECT (SELECT recorded_at FROM games WHERE game_no = 1), (SELECT recorded_by FROM games WHERE game_no = 2)`).Scan(&kept, &fresh); err != nil {
		t.Fatal(err)
	}
	if kept != "2026-09-10T18:00:00Z" || fresh == "" {
		t.Fatalf("recorded = %q, %q", kept, fresh)
	}
	r.Tables = r.Tables[1:]
	if err := s.SaveResult(ctx, 1, r, &by); err != nil {
		t.Fatal(err)
	}
	m, _ = s.ResultMatch(ctx, 1)
	if len(m.Tables) != 1 || m.Tables[0].No != 2 || len(m.A.Players) != 1 {
		t.Fatalf("after replace = %+v, players %+v", m.Tables, m.A.Players)
	}
	// Now that player 3 is gone from the match, they can't come back.
	r.Tables[0].PlayerA = resultID(3)
	var re *ResultError
	if err := s.SaveResult(ctx, 1, r, &by); !errors.As(err, &re) || re.Rule != RulePlayerRoster || re.Field != "tables.0.playerA" {
		t.Fatalf("err = %v", err)
	}
}

func TestResultStateChanges(t *testing.T) {
	s, by := resultStore(t)
	ctx := context.Background()
	if err := s.SetResultPublished(ctx, 1, true, &by); !errors.Is(err, ErrPublishWithoutResult) {
		t.Fatalf("publish without result = %v", err)
	}
	if err := s.SetResultLive(ctx, 1, true, &by); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResultPublished(ctx, 1, true, &by); err != nil {
		t.Fatal(err)
	}
	// Stopping live without a result would leave a published incomplete result.
	if err := s.SetResultLive(ctx, 1, false, &by); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.ResultMatch(ctx, 1); m.IsLive || m.Published {
		t.Fatalf("after ending live without result = %+v", m)
	}
	var detail string
	if err := s.db.QueryRow("SELECT detail FROM audit_log WHERE action = 'match.live' ORDER BY id DESC LIMIT 1").Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if detail != `{"live":false,"unpublished":true}` {
		t.Fatalf("audit = %s", detail)
	}
	if err := s.SaveResult(ctx, 1, Result{Complete: true}, &by); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResultLive(ctx, 1, true, &by); !errors.Is(err, ErrLiveWithResult) {
		t.Fatalf("live with result = %v", err)
	}
	if err := s.SetResultPublished(ctx, 1, true, &by); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveResult(ctx, 1, Result{}, &by); !errors.Is(err, ErrPublishedIncomplete) {
		t.Fatalf("incomplete published = %v", err)
	}
	if err := s.ResetResult(ctx, 1, &by); err != nil {
		t.Fatal(err)
	}
	m, _ := s.ResultMatch(ctx, 1)
	if m.Published || m.HasResult || m.IsLive || len(m.Tables) != 0 {
		t.Fatalf("after reset = %+v", m)
	}
	if err := s.ResetResult(ctx, 9, &by); !errors.Is(err, ErrNoResultMatch) {
		t.Fatalf("reset of no match = %v", err)
	}
}
