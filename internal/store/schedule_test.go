package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestRoundRobinPairsEveryTeamOnceAndBalancesHomeGames(t *testing.T) {
	for n := 2; n <= 12; n++ {
		rounds := roundRobin(n)
		wantRounds := n - 1
		if n%2 == 1 {
			wantRounds = n
		}
		if len(rounds) != wantRounds {
			t.Fatalf("n=%d: %d rounds, want %d", n, len(rounds), wantRounds)
		}
		seen := map[[2]int]bool{}
		home := make([]int, n)
		for r, round := range rounds {
			playing := map[int]bool{}
			for _, p := range round {
				if playing[p[0]] || playing[p[1]] {
					t.Fatalf("n=%d round %d: a team plays twice: %v", n, r, round)
				}
				playing[p[0]], playing[p[1]] = true, true
				key := [2]int{min(p[0], p[1]), max(p[0], p[1])}
				if seen[key] {
					t.Fatalf("n=%d: pairing %v twice", n, key)
				}
				seen[key] = true
				home[p[0]]++
			}
			if want := n / 2; len(round) != want {
				t.Fatalf("n=%d round %d: %d matches, want %d", n, r, len(round), want)
			}
		}
		if len(seen) != n*(n-1)/2 {
			t.Fatalf("n=%d: %d pairings, want %d", n, len(seen), n*(n-1)/2)
		}
		if slices.Max(home)-slices.Min(home) > 1 {
			t.Fatalf("n=%d: home games %v", n, home)
		}
	}
}

// scheduleStore has season 1 with matchdays 1–3 (ids 11–13), Div 1 with
// Alpha, Beta, Gamma and Delta (sort order 1–4, ids 1–4), Div 2 with Eta,
// Epsilon and Zeta (ids 5–7, sorted by name) and the qualifier Quali (8),
// and season 2 with matchday 21.
func scheduleStore(t *testing.T) *Store {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { s.Close() })
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 3', 1), (2, 'Saison 2', 0);
			INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
				(11, 1, 1, '2026-09-07', '2026-09-20'), (12, 1, 2, '2026-09-21', '2026-10-04'), (13, 1, 3, '2026-10-05', '2026-10-18'),
				(21, 2, 1, '2025-09-08', '2025-09-21');
			INSERT INTO teams (id, slug, name, sort_order) VALUES
				(1, 'alpha', 'Alpha', 1), (2, 'beta', 'Beta', 2), (3, 'gamma', 'Gamma', 3), (4, 'delta', 'Delta', 4),
				(5, 'zeta', 'Zeta', 0), (6, 'epsilon', 'Epsilon', 0), (7, 'eta', 'Eta', 0), (8, 'quali', 'Quali', 0), (9, 'out', 'Out', 0);
			INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES
				(1, 1, 1, 0), (1, 2, 1, 0), (1, 3, 1, 0), (1, 4, 1, 0), (1, 5, 2, 0), (1, 6, 2, 0), (1, 7, 2, 0), (1, 8, 2, 1),
				(2, 1, 1, 0), (2, 2, 1, 0)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wantProblem(t *testing.T, err error, problem ScheduleProblem, field string) {
	t.Helper()
	var se *ScheduleError
	if !errors.As(err, &se) || se.Problem != problem || se.Field != field {
		t.Fatalf("err = %v, want %s on %q", err, problem, field)
	}
}

func lastAudit(t *testing.T, s *Store) (action, target, detail string) {
	t.Helper()
	var d sql.NullString
	if err := s.db.QueryRow("SELECT action, target, detail FROM audit_log ORDER BY id DESC LIMIT 1").Scan(&action, &target, &d); err != nil {
		t.Fatal(err)
	}
	return action, target, d.String
}

func TestScheduledMatchRules(t *testing.T) {
	s := scheduleStore(t)
	ctx := context.Background()
	at := func(v string) *string { return &v }
	m := MatchSettings{MatchdayID: 11, TeamA: 1, TeamB: 2, ScheduledAt: at("2026-09-10T17:30:00Z"), BlindMode: true}
	id, err := s.CreateScheduledMatch(ctx, 1, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if action, target, _ := lastAudit(t, s); action != "match.create" || target != "Saison 3, Spieltag 1: Alpha – Beta" {
		t.Fatalf("audit = %s %s", action, target)
	}

	refused := []struct {
		name    string
		season  int64
		m       MatchSettings
		problem ScheduleProblem
		field   string
	}{
		{"the same pairing the other way round", 1, MatchSettings{MatchdayID: 11, TeamA: 2, TeamB: 1}, ProblemPairingTaken, "teamB"},
		{"a team twice on a matchday", 1, MatchSettings{MatchdayID: 11, TeamA: 1, TeamB: 3}, ProblemTeamBusy, "teamA"},
		{"the other team twice on a matchday", 1, MatchSettings{MatchdayID: 11, TeamA: 3, TeamB: 2}, ProblemTeamBusy, "teamB"},
		{"teams from two divisions", 1, MatchSettings{MatchdayID: 12, TeamA: 1, TeamB: 5}, ProblemOtherDivision, "teamB"},
		{"a qualifier team", 1, MatchSettings{MatchdayID: 12, TeamA: 5, TeamB: 8}, ProblemQualifier, "teamB"},
		{"a team not entered", 1, MatchSettings{MatchdayID: 12, TeamA: 9, TeamB: 1}, ProblemNotEntered, "teamA"},
		{"another season's matchday", 1, MatchSettings{MatchdayID: 21, TeamA: 1, TeamB: 2}, ProblemNoMatchday, "matchday"},
		{"a date outside the matchday", 1, MatchSettings{MatchdayID: 12, TeamA: 1, TeamB: 3, ScheduledAt: at("2026-10-04T22:30:00Z")}, ProblemOutsideMatchday, "scheduledAt"},
		{"a judge without the role", 1, MatchSettings{MatchdayID: 12, TeamA: 1, TeamB: 3, JudgeID: new(int64(99))}, ProblemNoJudge, "judge"},
	}
	for _, c := range refused {
		_, err := s.CreateScheduledMatch(ctx, c.season, c.m, nil)
		if err == nil {
			t.Fatalf("accepted %s", c.name)
		}
		wantProblem(t, err, c.problem, c.field)
	}
	// Late on the last day in Berlin is still that day.
	if _, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 12, TeamA: 1, TeamB: 3, ScheduledAt: at("2026-10-04T21:30:00Z")}, nil); err != nil {
		t.Fatal(err)
	}

	// An edit moves the match and audits only what changed.
	m.ScheduledAt, m.Featured = at("2026-09-11T17:30:00Z"), true
	if err := s.UpdateScheduledMatch(ctx, id, m, nil); err != nil {
		t.Fatal(err)
	}
	if action, target, detail := lastAudit(t, s); action != "match.update" || target != "Saison 3, Spieltag 1: Alpha – Beta" ||
		detail != `{"from":{"featured":false,"scheduledAt":"2026-09-10T17:30:00Z"},"to":{"featured":true,"scheduledAt":"2026-09-11T17:30:00Z"}}` {
		t.Fatalf("audit = %s %s %s", action, target, detail)
	}
	var edited sql.NullString
	if err := s.db.QueryRow("SELECT edited_at FROM matches WHERE id = ?", id).Scan(&edited); err != nil || !edited.Valid {
		t.Fatalf("edited_at = %v, %v", edited, err)
	}
	// Saving it unchanged writes nothing.
	if err := s.UpdateScheduledMatch(ctx, id, m, nil); err != nil {
		t.Fatal(err)
	}
	if action, _, _ := lastAudit(t, s); action != "match.update" {
		t.Fatal(action)
	}
	var updates int
	s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action = 'match.update'").Scan(&updates)
	if updates != 1 {
		t.Fatalf("%d update entries, want 1", updates)
	}

	// Once it has games, its teams stay and it can't be deleted.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(fmt.Sprintf(`INSERT INTO pairings (match_id, table_no) VALUES (%d, 1);
			INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES (%d, 1, 1, 1, 'a')`, id, id))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	swapped := m
	swapped.TeamB = 4
	wantProblem(t, s.UpdateScheduledMatch(ctx, id, swapped, nil), ProblemHasGames, "teamA")
	wantProblem(t, s.DeleteScheduledMatch(ctx, id, nil), ProblemHasGames, "")
	moved := m
	moved.MatchdayID = 13
	moved.ScheduledAt = nil
	if err := s.UpdateScheduledMatch(ctx, id, moved, nil); err != nil {
		t.Fatalf("moving a played match: %v", err)
	}

	// A match with a deck submitted can't be deleted either.
	other, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 11, TeamA: 3, TeamB: 4}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(fmt.Sprintf(`INSERT INTO players (id, slug, name) VALUES (1, 'p', 'P');
			INSERT INTO deck_submissions (match_id, team_id, slot, player_id, inks, list) VALUES (%d, 3, 1, 1, 'ruby', 'x')`, other))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantProblem(t, s.DeleteScheduledMatch(ctx, other, nil), ProblemHasDecks, "")

	// A result in any form keeps the teams too: entered, official score or published.
	for _, set := range []string{"has_result = 1", "score_a = 6, score_b = 0", "published = 1"} {
		res, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 12, TeamA: 2, TeamB: 4}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec("UPDATE matches SET "+set+" WHERE id = ?", res); err != nil {
			t.Fatal(err)
		}
		wantProblem(t, s.UpdateScheduledMatch(ctx, res, MatchSettings{MatchdayID: 12, TeamA: 4, TeamB: 2}, nil), ProblemHasResult, "teamA")
		wantProblem(t, s.DeleteScheduledMatch(ctx, res, nil), ProblemHasResult, "")
		if _, err := s.db.Exec("DELETE FROM matches WHERE id = ?", res); err != nil {
			t.Fatal(err)
		}
	}

	empty, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 12, TeamA: 2, TeamB: 4}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteScheduledMatch(ctx, empty, nil); err != nil {
		t.Fatal(err)
	}
	if action, target, _ := lastAudit(t, s); action != "match.delete" || target != "Saison 3, Spieltag 2: Beta – Delta" {
		t.Fatalf("audit = %s %s", action, target)
	}
	wantProblem(t, s.DeleteScheduledMatch(ctx, empty, nil), ProblemNoMatch, "")

	// Knockout matches belong to the playoffs page.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (90, 1, 'final', 1, 2)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantProblem(t, s.UpdateScheduledMatch(ctx, 90, m, nil), ProblemKnockout, "")
	wantProblem(t, s.DeleteScheduledMatch(ctx, 90, nil), ProblemKnockout, "")
}

func pairs(plan SchedulePlan) []string {
	out := []string{}
	for _, m := range plan.Matches {
		out = append(out, fmt.Sprintf("%d:%s-%s", m.MatchdayNo, m.TeamA.Name, m.TeamB.Name))
	}
	return out
}

func TestGenerateScheduleEvenDivision(t *testing.T) {
	s := scheduleStore(t)
	ctx := context.Background()
	dry, err := s.GenerateSchedule(ctx, 1, 1, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "[1:Alpha-Delta 1:Gamma-Beta 2:Gamma-Alpha 2:Beta-Delta 3:Alpha-Beta 3:Delta-Gamma]"
	if got := fmt.Sprint(pairs(dry)); got != want || dry.Skipped != 0 || len(dry.Unplaced) != 0 {
		t.Fatalf("dry run = %s skipped %d unplaced %v", got, dry.Skipped, dry.Unplaced)
	}
	var n int
	s.db.QueryRow("SELECT count(*) FROM matches").Scan(&n)
	if n != 0 {
		t.Fatalf("dry run wrote %d matches", n)
	}

	applied, err := s.GenerateSchedule(ctx, 1, 1, false, nil)
	if err != nil || fmt.Sprint(pairs(applied)) != want {
		t.Fatalf("apply = %v, %v", pairs(applied), err)
	}
	s.db.QueryRow("SELECT count(*) FROM matches WHERE season_id = 1 AND stage = 'regular'").Scan(&n)
	if n != 6 {
		t.Fatalf("%d matches, want 6", n)
	}
	if action, target, detail := lastAudit(t, s); action != "schedule.generate" || target != "Saison 3, Division 1" ||
		detail != `{"created":6,"skipped":0,"unplaced":0}` {
		t.Fatalf("audit = %s %s %s", action, target, detail)
	}

	again, err := s.GenerateSchedule(ctx, 1, 1, false, nil)
	if err != nil || len(again.Matches) != 0 || again.Skipped != 6 || len(again.Unplaced) != 0 {
		t.Fatalf("second run = %+v, %v", again, err)
	}
	var entries int
	s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action = 'schedule.generate'").Scan(&entries)
	if entries != 1 {
		t.Fatalf("%d generate entries, want 1 (the second run created nothing)", entries)
	}
}

func TestGenerateScheduleOddDivisionAndSync(t *testing.T) {
	s := scheduleStore(t)
	ctx := context.Background()
	// Eta – Zeta is already there, on matchday 3.
	if _, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 13, TeamA: 7, TeamB: 5}, nil); err != nil {
		t.Fatal(err)
	}
	plan, err := s.GenerateSchedule(ctx, 1, 2, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Three teams: one sits out each of the three matchdays; the qualifier isn't scheduled.
	if got := fmt.Sprint(pairs(plan)); got != "[1:Eta-Epsilon 2:Epsilon-Zeta]" || plan.Skipped != 1 || len(plan.Unplaced) != 0 {
		t.Fatalf("plan = %s skipped %d unplaced %v", got, plan.Skipped, plan.Unplaced)
	}

	s2 := scheduleStore(t)
	if _, err := s2.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 11, TeamA: 6, TeamB: 5}, nil); err != nil {
		t.Fatal(err)
	}
	plan, err = s2.GenerateSchedule(ctx, 1, 2, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Epsilon – Zeta exists (on matchday 1, not its planned 2); Eta – Epsilon
	// was planned for matchday 1, where Epsilon already plays, so it isn't placed.
	if got := fmt.Sprint(pairs(plan)); got != "[3:Zeta-Eta]" || plan.Skipped != 1 ||
		len(plan.Unplaced) != 1 || plan.Unplaced[0].MatchdayNo != 1 || plan.Unplaced[0].TeamA.Name != "Eta" {
		t.Fatalf("plan = %s skipped %d unplaced %+v", got, plan.Skipped, plan.Unplaced)
	}
}

func TestGenerateScheduleNeedsEnoughMatchdays(t *testing.T) {
	s := scheduleStore(t)
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO teams (id, slug, name) VALUES (10, 'kappa', 'Kappa');
			INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 10, 1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err := s.GenerateSchedule(ctx, 1, 1, true, nil)
	var se *ScheduleError
	if !errors.As(err, &se) || se.Problem != ProblemTooFewMatchdays || se.Need != 5 || se.Have != 3 {
		t.Fatalf("err = %v", err)
	}
	_, err = s.GenerateSchedule(ctx, 1, 3, true, nil)
	wantProblem(t, err, ProblemTooFewTeams, "division")
	_, err = s.GenerateSchedule(ctx, 9, 1, true, nil)
	if !errors.Is(err, ErrNoSeason) {
		t.Fatalf("err = %v", err)
	}
}
