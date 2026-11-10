package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func season(t *testing.T, s *Store, id int64) Season {
	t.Helper()
	all, err := s.Seasons(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, se := range all {
		if se.ID == id {
			return se
		}
	}
	t.Fatalf("no season %d", id)
	return Season{}
}

func pairings(t *testing.T, s *Store, seasonID int64, where string) map[string]string {
	t.Helper()
	rows, err := s.db.Query(`
		SELECT m.stage, sa.division, ta.slug, tb.slug
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN teams ta ON ta.id = m.team_a JOIN teams tb ON tb.id = m.team_b
		WHERE m.season_id = ? AND m.stage <> 'regular' AND `+where, seasonID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var stage, a, b string
		var div int
		if err := rows.Scan(&stage, &div, &a, &b); err != nil {
			t.Fatal(err)
		}
		out[fmt.Sprintf("%d %s", div, stage)] = a + "-" + b
	}
	return out
}

func mustExec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestSeedPlayoffsFromTheTable(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	se := season(t, s, 1)
	before := pairings(t, s, 1, "m.stage IN ('semi1', 'semi2', 'final', 'third')")
	if err := s.SeedPlayoffs(ctx, se, 1, nil); !errors.Is(err, ErrStagesTaken) {
		t.Fatalf("seeding over existing semis = %v, want ErrStagesTaken", err)
	}
	if err := s.SeedPlayoffs(ctx, se, 3, nil); !errors.Is(err, ErrNoPlayoffs) {
		t.Fatalf("seeding division 3 = %v, want ErrNoPlayoffs", err)
	}

	mustExec(t, s, "DELETE FROM matches WHERE season_id = 1 AND stage IN ('semi1', 'semi2', 'final', 'third')")
	for _, div := range []int{1, 2} {
		if err := s.SeedPlayoffs(ctx, se, div, nil); err != nil {
			t.Fatal(err)
		}
	}
	tables, err := s.Standings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := pairings(t, s, 1, "m.stage IN ('semi1', 'semi2')")
	for _, d := range tables {
		r := d.Rows
		want := map[string]string{"semi1": r[0].Team.Slug + "-" + r[3].Team.Slug, "semi2": r[1].Team.Slug + "-" + r[2].Team.Slug}
		for stage, w := range want {
			key := fmt.Sprintf("%d %s", d.Division, stage)
			if got[key] != w || before[key] != w {
				t.Errorf("%s = %s, want %s (the demo seed has %s)", key, got[key], w, before[key])
			}
		}
	}

	// No results yet: no final.
	if err := s.AdvancePlayoffs(ctx, se, 1, nil); !errors.Is(err, ErrSemisOpen) {
		t.Fatalf("advance without results = %v, want ErrSemisOpen", err)
	}
	var entry string
	if err := s.db.QueryRow("SELECT target || ' ' || detail FROM audit_log WHERE action = 'playoffs.seed' ORDER BY id LIMIT 1").Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if want := `Saison 1, Division 1 {"semi1":"Nachtfalter – Die Wandelnden Laternen","semi2":"Funkenflug Hamburg – Mondlicht Mainz"}`; entry != want {
		t.Fatalf("audit = %s, want %s", entry, want)
	}
}

func TestAdvancePlayoffsFromTheSemis(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	se := season(t, s, 1)
	want := pairings(t, s, 1, "m.stage IN ('final', 'third')")
	if err := s.AdvancePlayoffs(ctx, se, 1, nil); !errors.Is(err, ErrStagesTaken) {
		t.Fatalf("advance over existing final = %v, want ErrStagesTaken", err)
	}
	mustExec(t, s, "DELETE FROM matches WHERE season_id = 1 AND stage IN ('final', 'third')")
	// Division 2's semi 1 (95) is decided in its second decider table.
	for _, div := range []int{1, 2} {
		if err := s.AdvancePlayoffs(ctx, se, div, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := pairings(t, s, 1, "m.stage IN ('final', 'third')"); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("final and third = %v, want the demo's %v", got, want)
	}

	// An official score decides over the games, and a level semi decides nothing.
	mustExec(t, s, "DELETE FROM matches WHERE season_id = 1 AND stage IN ('final', 'third')")
	mustExec(t, s, "UPDATE matches SET score_a = 0, score_b = 6 WHERE id = 91")
	mustExec(t, s, "UPDATE matches SET score_a = 3, score_b = 3 WHERE id = 92")
	if err := s.AdvancePlayoffs(ctx, se, 1, nil); !errors.Is(err, ErrSemiLevel) {
		t.Fatalf("advance with a level semi = %v, want ErrSemiLevel", err)
	}
	mustExec(t, s, "UPDATE matches SET score_a = NULL, score_b = NULL, published = 0 WHERE id = 92")
	if err := s.AdvancePlayoffs(ctx, se, 1, nil); !errors.Is(err, ErrSemisOpen) {
		t.Fatalf("advance with an unpublished semi = %v, want ErrSemisOpen", err)
	}
	mustExec(t, s, "UPDATE matches SET published = 1 WHERE id = 92")
	if err := s.AdvancePlayoffs(ctx, se, 1, nil); err != nil {
		t.Fatal(err)
	}
	var unedited int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM matches WHERE season_id = 1 AND stage IN ('final', 'third') AND edited_at IS NULL").Scan(&unedited); err != nil {
		t.Fatal(err)
	}
	if unedited != 0 {
		t.Fatalf("%d new knockouts without edited_at", unedited)
	}
	got := pairings(t, s, 1, "m.stage IN ('final', 'third') AND sa.division = 1")
	if got["1 final"] != "die-wandelnden-laternen-mondlicht-mainz" || got["1 third"] != "nachtfalter-funkenflug-hamburg" {
		t.Fatalf("after the awarded semi: %v", got)
	}
}

func TestCreateRelegationOldModel(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	se := season(t, s, 1)
	want := pairings(t, s, 1, "m.stage IN ('div1_relegation', 'qualifier_relegation')")
	if err := s.CreateRelegation(ctx, se, RelegationDiv1, nil); !errors.Is(err, ErrStagesTaken) {
		t.Fatalf("relegation over an existing one = %v, want ErrStagesTaken", err)
	}
	mustExec(t, s, "DELETE FROM matches WHERE season_id = 1 AND stage IN ('div1_relegation', 'qualifier_relegation')")
	for _, kind := range []string{RelegationDiv1, RelegationQualifier} {
		if err := s.CreateRelegation(ctx, se, kind, nil); err != nil {
			t.Fatal(kind, err)
		}
	}
	if got := pairings(t, s, 1, "m.stage IN ('div1_relegation', 'qualifier_relegation')"); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("relegation = %v, want the demo's %v", got, want)
	}
}

func TestCreateRelegationNewModel(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	se := season(t, s, 2)
	if err := s.CreateRelegation(ctx, se, RelegationQualifier, nil); !errors.Is(err, ErrNoQualifier) {
		t.Fatalf("without a qualifier team = %v, want ErrNoQualifier", err)
	}
	ps, err := s.PostseasonAdmin(ctx, se)
	if err != nil {
		t.Fatal(err)
	}
	if ps.Relegation.Complete() || len(ps.Relegation.Qualifiers) != 0 {
		t.Fatalf("Saison 2 relegation = %+v, want provisional and no qualifier", ps.Relegation)
	}
	tables, err := s.Standings(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	d1, d2 := tables[0].Rows, tables[1].Rows
	if err := s.CreateRelegation(ctx, se, RelegationDiv1, nil); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES (2, 20, 2, 1)")
	if err := s.CreateRelegation(ctx, se, RelegationQualifier, nil); err != nil {
		t.Fatal(err)
	}
	got := pairings(t, s, 2, "1")
	var qualifier string
	if err := s.db.QueryRow("SELECT slug FROM teams WHERE id = 20").Scan(&qualifier); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"1 div1_relegation":      d1[7].Team.Slug + "-" + d2[2].Team.Slug,
		"2 qualifier_relegation": d2[7].Team.Slug + "-" + qualifier,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Saison 2 relegation = %v, want %v", got, want)
	}
	var detail string
	if err := s.db.QueryRow("SELECT detail FROM audit_log WHERE action = 'playoffs.relegation' ORDER BY id DESC LIMIT 1").Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if want := `"provisional":true`; !strings.Contains(detail, want) {
		t.Fatalf("audit detail = %s, want %s", detail, want)
	}
}

func TestScheduleAndDeleteKnockouts(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	at := "2026-01-19T18:30:00Z"
	if err := s.ScheduleKnockout(ctx, 91, &at, nil); err != nil {
		t.Fatal(err)
	}
	var scheduled, edited *string
	if err := s.db.QueryRow("SELECT scheduled_at, edited_at FROM matches WHERE id = 91").Scan(&scheduled, &edited); err != nil {
		t.Fatal(err)
	}
	if scheduled == nil || *scheduled != at || edited == nil {
		t.Fatalf("after scheduling: scheduled %v, edited %v", scheduled, edited)
	}
	var entry string
	if err := s.db.QueryRow("SELECT target || ' ' || detail FROM audit_log WHERE action = 'playoffs.update'").Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if want := `Saison 1, Division 1, Halbfinale 1: Nachtfalter – Die Wandelnden Laternen {"from":{"scheduledAt":"2026-01-18T18:30:00Z"},"to":{"scheduledAt":"2026-01-19T18:30:00Z"}}`; entry != want {
		t.Fatalf("audit = %s", entry)
	}
	if err := s.ScheduleKnockout(ctx, 1, &at, nil); !errors.Is(err, ErrNoKnockout) {
		t.Fatalf("scheduling a regular match = %v, want ErrNoKnockout", err)
	}

	if err := s.DeleteKnockout(ctx, 93, nil); !errors.Is(err, ErrKnockoutPlayed) {
		t.Fatalf("deleting a played final = %v, want ErrKnockoutPlayed", err)
	}
	mustExec(t, s, "DELETE FROM pairings WHERE match_id IN (91, 93, 94)")
	mustExec(t, s, "DELETE FROM deck_submissions WHERE match_id IN (91, 93, 94)")
	mustExec(t, s, "UPDATE matches SET has_result = 0, published = 0 WHERE id IN (91, 93, 94)")
	if err := s.DeleteKnockout(ctx, 91, nil); !errors.Is(err, ErrKnockoutHasNextOne) {
		t.Fatalf("deleting a semi before its final = %v, want ErrKnockoutHasNextOne", err)
	}
	for _, id := range []int64{93, 94, 91} {
		if err := s.DeleteKnockout(ctx, id, nil); err != nil {
			t.Fatal(id, err)
		}
	}
	if err := s.SeedPlayoffs(ctx, season(t, s, 1), 1, nil); err != nil {
		t.Fatal(err)
	}
	if got := pairings(t, s, 1, "sa.division = 1 AND m.stage = 'semi1'"); got["1 semi1"] != "nachtfalter-die-wandelnden-laternen" {
		t.Fatalf("seeded again: %v", got)
	}
}

func TestSemiKeepsItsWinnerOnceFollowed(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	m, err := s.ResultMatch(ctx, 91)
	if err != nil {
		t.Fatal(err)
	}
	if m.Stage != "semi1" || !m.Followed || !m.HasResult {
		t.Fatalf("demo match 91: %s, followed %v, result %v", m.Stage, m.Followed, m.HasResult)
	}
	same := Result{Tables: m.Tables, ScoreA: m.ScoreA, ScoreB: m.ScoreB, Complete: true}
	if err := s.SaveResult(ctx, 91, same, nil); err != nil {
		t.Errorf("saving the same winner: %v", err)
	}
	a, b := 0, 6
	if m.result().winner() == "b" {
		a, b = 6, 0
	}
	flipped := same
	flipped.ScoreA, flipped.ScoreB = &a, &b
	if err := s.SaveResult(ctx, 91, flipped, nil); !errors.Is(err, ErrSemiFollowed) {
		t.Errorf("flipping the winner: %v, want ErrSemiFollowed", err)
	}
	if err := s.SetResultPublished(ctx, 91, false, nil); err != nil {
		t.Fatal(err)
	}
	incomplete := same
	incomplete.Complete = false
	if err := s.SaveResult(ctx, 91, incomplete, nil); !errors.Is(err, ErrSemiFollowed) {
		t.Errorf("taking the result back: %v, want ErrSemiFollowed", err)
	}
	if err := s.ResetResult(ctx, 91, nil); !errors.Is(err, ErrSemiFollowed) {
		t.Errorf("reset: %v, want ErrSemiFollowed", err)
	}
	mustExec(t, s, `DELETE FROM matches WHERE season_id = 1 AND stage IN ('final', 'third')
		AND team_a IN (SELECT team_id FROM season_teams WHERE season_id = 1 AND division = 1)`)
	if err := s.SaveResult(ctx, 91, flipped, nil); err != nil {
		t.Errorf("flipping once the final is gone: %v", err)
	}
}
