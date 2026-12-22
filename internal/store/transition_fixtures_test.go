package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"inkwell/internal/league"
)

func fixtureOf(t *testing.T, s *Store, id int64, tieID string) int64 {
	t.Helper()
	m, err := s.CreateTransitionFixture(context.Background(), id, tieID, ptr[int64](1))
	if err != nil {
		t.Fatalf("fixture %s: %v", tieID, err)
	}
	return m
}

func TestTransitionFixturesPlayInTheTargetSeason(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)

	m1 := fixtureOf(t, s, id, league.TieDivision1Division2)
	if got := rows(t, s, "SELECT season_id || ' ' || stage || ' ' || team_a || ' ' || team_b || ' ' || competition_format FROM matches WHERE id = "+strconv.FormatInt(m1, 10)); got != "4 div1_relegation 10 13 dach2027" {
		t.Errorf("tie 1 fixture = %s", got)
	}
	if got := rows(t, s, "SELECT group_concat(team_id || ':' || is_qualifier, ' ') FROM (SELECT * FROM season_teams WHERE season_id = 4 ORDER BY team_id)"); got != "10:1 13:1" {
		t.Errorf("target entries = %s", got)
	}
	if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTieFixtureExists) {
		t.Fatalf("second fixture: %v", err)
	}
	if _, err := s.CreateTransitionFixture(ctx, id, "nope", admin); !errors.Is(err, ErrUnknownTie) {
		t.Fatalf("unknown tie: %v", err)
	}

	// Reopening the ranking is fine while only tie 1 has its duel.
	if err := s.ReopenTransitionQualifier(ctx, id, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); !errors.Is(err, ErrQualifierNotFinal) {
		t.Fatalf("fixture before the ranking is final: %v", err)
	}
	if err := s.SetTransitionQualifier(ctx, id, qualifierSlugs(5), true, admin); err != nil {
		t.Fatal(err)
	}
	m2 := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	if err := s.ReopenTransitionQualifier(ctx, id, admin); !errors.Is(err, ErrQualifierFixture) {
		t.Fatalf("reopen with the qualifier duel created: %v", err)
	}

	links, err := s.TransitionTieMatches(ctx, id)
	if err != nil || len(links) != 2 || links[0].MatchID != m1 || links[1].MatchID != m2 ||
		!errors.Is(links[0].Waiting, ErrTieMatchOpen) || links[0].Format != league.FormatDACH2027 {
		t.Fatalf("tie matches = %+v, %v", links, err)
	}

	// The relegation-only entries stay out of next season's tables and
	// contradict nothing before the ties are decided.
	if n := count(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4 AND NOT is_qualifier"); n != 0 {
		t.Errorf("division entries before publication: %d", n)
	}

	// The roster of the target season plays the duel.
	q5 := teamID(t, s, "q5")
	preseason := time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: q5, PlayerID: 116, AttestMinAge: true}, admin, preseason); err != nil {
		t.Fatalf("roster for the relegation-only team: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, m2, q5, []int64{116}, preseason.Add(time.Hour)); err != nil {
		t.Fatalf("lineup from the target season's roster: %v", err)
	}
	r, err := s.DACHRoster(ctx, 4, q5)
	if err != nil || r.Division != 0 {
		t.Fatalf("roster of the relegation-only team: division %d, %v", r.Division, err)
	}

	mustPublish(t, s, roomPub(t, s, m1, 1, dachSeats(101, 105, "bb", "bb", "bb", "aa")))
	mustPublish(t, s, roomPub(t, s, m2, 1, dachSeats(109, 113, "aa", "aa", "aa", "bb")))
	tables, err := s.DachEloTables(ctx, 4, DachSeason4EloStages)
	if err != nil || len(tables) != 8 {
		t.Fatalf("Saison 4 rates %d relegation tables, %v", len(tables), err)
	}
	if legacy, err := s.DachEloTables(ctx, 3, DachSeason4EloStages); err != nil || len(legacy) != 0 {
		t.Fatalf("Saison 3 rates %d tables, %v", len(legacy), err)
	}

	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.SyncTransitionTie(ctx, id, tie, admin); err != nil {
			t.Fatalf("sync %s: %v", tie, err)
		}
	}
	tr, err := s.Transition(ctx, id)
	if err != nil || len(tr.Blockers) != 0 || len(tr.Conflicts) != 0 {
		t.Fatalf("before publication: blockers %v, conflicts %v, %v", tr.Blockers, tr.Conflicts, err)
	}
	if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTieFixtureRecorded) {
		t.Fatalf("fixture for a recorded tie: %v", err)
	}
	pub, err := s.PublishTransition(ctx, id, admin)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Entered != 24 || pub.Kept != 0 {
		t.Errorf("published %+v", pub)
	}
	entry := func(slug string) string {
		return rows(t, s, "SELECT division || ':' || is_qualifier FROM season_teams WHERE season_id = 4 AND team_id = "+strconv.FormatInt(teamID(t, s, slug), 10))
	}
	// b3 beat a10; b10 beat q5, who keeps the entry its duel was played under.
	if entry("b3") != "1:0" || entry("a10") != "2:0" || entry("b10") != "2:0" || entry("q5") != "2:1" {
		t.Errorf("entries: b3 %s, a10 %s, b10 %s, q5 %s", entry("b3"), entry("a10"), entry("b10"), entry("q5"))
	}
	if n := count(t, s, "SELECT count(*) FROM roster_memberships WHERE season_id = 4 AND team_id = ?", q5); n != 1 {
		t.Errorf("q5's roster after leaving the league: %d", n)
	}
	if got := rows(t, s, "SELECT group_concat(detail ->> 'tie', ' ') FROM audit_log WHERE action = 'transition.fixture'"); got != "division1_division2 division2_qualifier" {
		t.Errorf("fixture audit = %s", got)
	}
}

func TestTransitionFixtureGuards(t *testing.T) {
	ctx := context.Background()
	admin := ptr[int64](1)

	t.Run("stale", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		mustExec(t, s, "UPDATE matches SET score_a = 2, score_b = 4 WHERE season_id = 3 AND team_a = 1 AND team_b = 2")
		if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTransitionStale) {
			t.Fatalf("stale snapshot: %v", err)
		}
		if n := count(t, s, "SELECT count(*) FROM matches WHERE season_id = 4"); n != 0 {
			t.Errorf("%d fixtures", n)
		}
	})

	t.Run("recorded by hand", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		win := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, win, nil, admin); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTieFixtureRecorded) {
			t.Fatalf("recorded tie: %v", err)
		}
	})

	t.Run("source season duel", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (900, 3, 'div1_relegation', 13, 10, 'dach2027')")
		if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTieFixtureExists) {
			t.Fatalf("duel in the source season: %v", err)
		}
	})

	t.Run("published", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		for _, tie := range []struct {
			id    string
			score league.TieScore
		}{
			{league.TieDivision1Division2, league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}},
			{league.TieDivision2Qualifier, league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}},
		} {
			if err := s.RecordTransitionTie(ctx, id, tie.id, tie.score, nil, admin); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.PublishTransition(ctx, id, admin); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTransitionPublished) {
			t.Fatalf("published: %v", err)
		}
	})

	t.Run("legacy relegation plan refused", func(t *testing.T) {
		s, _ := tieMatchFixture(t)
		for _, season := range []int64{3, 4} {
			se := Season{ID: season, Name: "Saison"}
			if err := s.CreateRelegation(ctx, se, RelegationDiv1, admin); !errors.Is(err, ErrRelegationByTransition) {
				t.Errorf("CreateRelegation in season %d: %v", season, err)
			}
		}
	})
}

// A source season's relegation duels created for the transition into it are
// never read as the ties of the transition out of it.
func TestSourceIgnoresItsOwnEntryDuels(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	m1 := fixtureOf(t, s, id, league.TieDivision1Division2)
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	out := tr
	out.From, out.To = tr.To, Season{ID: 99}
	m, err := findTieMatch(ctx, s.db, out, tr.Ties[0])
	if err != nil || m != nil {
		t.Fatalf("duel %d of the source season found as %+v, %v", m1, m, err)
	}
}

// Deleting a duel nobody played frees its tie for a new one and removes the
// relegation entries it made.
func TestDeletedFixtureCanBeCreatedAgain(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	m2 := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	if err := s.DeleteKnockout(ctx, m2, ptr[int64](1)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4"); n != 0 {
		t.Errorf("%d target entries after deleting the duel", n)
	}
	if got := rows(t, s, "SELECT detail ->> 'released' FROM audit_log WHERE action = 'playoffs.delete'"); got != `["b10","q5"]` {
		t.Errorf("released = %s", got)
	}
	if err := s.ReopenTransitionQualifier(ctx, id, ptr[int64](1)); err != nil {
		t.Fatalf("reopen after deleting the duel: %v", err)
	}
	if err := s.SetTransitionQualifier(ctx, id, qualifierSlugs(5), true, ptr[int64](1)); err != nil {
		t.Fatal(err)
	}
	fixtureOf(t, s, id, league.TieDivision2Qualifier)
	if n := count(t, s, "SELECT count(*) FROM transition_fixtures WHERE season_id = 4"); n != 1 {
		t.Errorf("%d fixture links", n)
	}
}

func targetEntries(t *testing.T, s *Store) string {
	t.Helper()
	return rows(t, s, "SELECT coalesce(group_concat(team_id || ':' || division || ':' || is_qualifier, ' '), '') FROM (SELECT * FROM season_teams WHERE season_id = 4 ORDER BY team_id)")
}

// Only the entries a fixture made go with it, and only while nothing else of
// the season uses them: an entry that existed before, or one a roster now
// uses, stays.
func TestDeletingAFixtureKeepsEntriesItDidNotMakeOrThatAreUsed(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	q5 := teamID(t, s, "q5")
	b10 := teamID(t, s, "b10")
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES (4, ?, 2, 1)", b10)

	fixtureOf(t, s, id, league.TieDivision2Qualifier)
	if got := rows(t, s, "SELECT group_concat(team_id, ' ') FROM transition_fixture_entries"); got != strconv.FormatInt(q5, 10) {
		t.Fatalf("tracked entries = %s", got)
	}
	preseason := time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: q5, PlayerID: 116, AttestMinAge: true}, admin, preseason); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%d:2:1 %d:2:1", b10, q5)
	if got := targetEntries(t, s); got != want {
		t.Errorf("entries = %s, want %s", got, want)
	}
	if n := count(t, s, "SELECT count(*) FROM roster_memberships WHERE season_id = 4 AND team_id = ?", q5); n != 1 {
		t.Errorf("roster after deleting the duel: %d", n)
	}
	if got := rows(t, s, "SELECT detail ->> 'released' FROM audit_log WHERE action = 'transition.fixture.delete'"); got != "[]" {
		t.Errorf("released = %s", got)
	}
	if err := s.DeleteTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); !errors.Is(err, ErrNoTransitionFixture) {
		t.Fatalf("second delete: %v", err)
	}
	if err := s.DeleteTransitionFixture(ctx, id, "nope", admin); !errors.Is(err, ErrUnknownTie) {
		t.Fatalf("unknown tie: %v", err)
	}
}

// refreeze discards the transition and freezes it anew with q6 in q5's place
// in the qualifier ranking, so the qualifier relegation pairs b10 with q6.
func refreeze(t *testing.T, s *Store, id int64) int64 {
	t.Helper()
	ctx := context.Background()
	if err := s.DiscardTransition(ctx, id, ptr[int64](1)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES (3, ?, 2, 1)", teamID(t, s, "q6"))
	id, err := s.CreateTransition(ctx, 3, 4, ptr[int64](1))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionQualifier(ctx, id, []string{"q1", "q2", "q3", "q4", "q6"}, true, ptr[int64](1)); err != nil {
		t.Fatal(err)
	}
	return id
}

// A transition discarded and frozen anew with another qualifier team finds
// the old, unplayed duel wrongly paired; deleting it from the transition
// removes q5's relegation entry, so nothing contradicts the new ties and the
// new duel can be created.
func TestRefreezeWithOtherTeamsRecoversFromAnUnplayedDuel(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	old := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	id = refreeze(t, s, id)

	if _, err := s.CreateTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); !errors.Is(err, ErrTieFixtureStray) {
		t.Fatalf("fixture beside the stray duel: %v", err)
	}
	links, err := s.TransitionTieMatches(ctx, id)
	if err != nil || len(links) != 1 || !errors.Is(links[0].Waiting, ErrTieFixtureStray) {
		t.Fatalf("tie matches = %+v, %v", links, err)
	}
	fs, err := s.TransitionFixtures(ctx, id)
	if err != nil || len(fs) != 1 || fs[0].MatchID != old || fs[0].PairsTie || fs[0].Started || fs[0].TeamB.Slug != "q5" {
		t.Fatalf("fixtures = %+v, %v", fs, err)
	}

	if err := s.DeleteTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	if got := targetEntries(t, s); got != "" {
		t.Errorf("entries left = %s", got)
	}
	mustExec(t, s, `INSERT INTO accounts (id, email, name, password_hash) VALUES (6, 'c5@example.org', 'C5', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (6, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (26, 6, '2026-01-01T00:00:00Z')`)
	m := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	fs, err = s.TransitionFixtures(ctx, id)
	if err != nil || len(fs) != 1 || fs[0].MatchID != m || !fs[0].PairsTie {
		t.Fatalf("fixtures after recreating = %+v, %v", fs, err)
	}
	win := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, win, nil, admin); err != nil {
		t.Fatal(err)
	}
	mustPublish(t, s, roomPub(t, s, m, 1, dachSeats(109, 113, "aa", "aa", "aa", "bb")))
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	tr, err := s.Transition(ctx, id)
	if err != nil || len(tr.Conflicts) != 0 || len(tr.Blockers) != 0 {
		t.Fatalf("conflicts %v, blockers %v, %v", tr.Conflicts, tr.Blockers, err)
	}
	if _, err := s.PublishTransition(ctx, id, admin); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4 AND team_id = ?", teamID(t, s, "q5")); n != 0 {
		t.Errorf("q5 entered in Saison 4: %d", n)
	}
}

// A played duel is never deleted or re-paired: a new freeze with other teams
// is blocked at the tie and at publication.
func TestRefreezeWithOtherTeamsBlocksOnAPlayedDuel(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	m := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	mustPublish(t, s, roomPub(t, s, m, 1, dachSeats(109, 113, "aa", "aa", "aa", "bb")))
	id = refreeze(t, s, id)

	if err := s.DeleteTransitionFixture(ctx, id, league.TieDivision2Qualifier, admin); !errors.Is(err, ErrTieFixtureStarted) {
		t.Fatalf("delete a played duel: %v", err)
	}
	if err := s.DeleteKnockout(ctx, m, admin); err == nil {
		t.Fatal("DeleteKnockout deleted a played duel")
	}
	win := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, win, nil, admin); !errors.Is(err, ErrTieFixturePlayedTeams) {
		t.Fatalf("record beside a played duel: %v", err)
	}
	fs, err := s.TransitionFixtures(ctx, id)
	if err != nil || len(fs) != 1 || !fs[0].Started || fs[0].PairsTie {
		t.Fatalf("fixtures = %+v, %v", fs, err)
	}
	if got := rows(t, s, "SELECT count(*) || ' ' || team_a || ' ' || team_b FROM matches WHERE id = "+strconv.FormatInt(m, 10)); got != fmt.Sprintf("1 %d %d", teamID(t, s, "b10"), teamID(t, s, "q5")) {
		t.Errorf("played duel = %s", got)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = ?", m); n != 1 {
		t.Errorf("results of the played duel: %d", n)
	}
}

// Publication turns the relegation entries into history: none is tracked for
// removal any more.
func TestPublicationDropsTrackedEntries(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	m1 := fixtureOf(t, s, id, league.TieDivision1Division2)
	m2 := fixtureOf(t, s, id, league.TieDivision2Qualifier)
	if n := count(t, s, "SELECT count(*) FROM transition_fixture_entries"); n != 4 {
		t.Fatalf("%d tracked entries", n)
	}
	mustPublish(t, s, roomPub(t, s, m1, 1, dachSeats(101, 105, "bb", "bb", "bb", "aa")))
	mustPublish(t, s, roomPub(t, s, m2, 1, dachSeats(109, 113, "aa", "aa", "aa", "bb")))
	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.SyncTransitionTie(ctx, id, tie, admin); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PublishTransition(ctx, id, admin); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM transition_fixture_entries"); n != 0 {
		t.Errorf("%d tracked entries after publication", n)
	}
}

// The database keeps a fixture in its season, at its tie's stage.
func TestFixtureLinkMatchesItsMatch(t *testing.T) {
	s, id := tieMatchFixture(t)
	m1 := fixtureOf(t, s, id, league.TieDivision1Division2)
	for _, q := range []string{
		"UPDATE matches SET season_id = 3 WHERE id = ?",
		"UPDATE matches SET stage = 'qualifier_relegation' WHERE id = ?",
		"UPDATE matches SET competition_format = 'legacy' WHERE id = ?",
		"UPDATE transition_fixtures SET season_id = 3 WHERE match_id = ?",
		"UPDATE transition_fixtures SET tie = 'division2_qualifier' WHERE match_id = ?",
	} {
		if _, err := s.db.Exec(q, m1); err == nil {
			t.Errorf("%s: allowed", q)
		}
	}
	mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (900, 3, 'qualifier_relegation', 13, 10, 'dach2027')")
	if _, err := s.db.Exec("INSERT INTO transition_fixtures (season_id, tie, match_id) VALUES (4, 'division2_qualifier', 900)"); err == nil {
		t.Error("fixture linked to a match of another season")
	}
	if _, err := s.db.Exec("UPDATE matches SET scheduled_at = '2027-03-01T18:00:00Z' WHERE id = ?", m1); err != nil {
		t.Errorf("scheduling the duel: %v", err)
	}
}

func TestPreparedFixtureSurvivesPlayoffAndScheduleDeletion(t *testing.T) {
	for _, tc := range []struct{ name, prepare string }{
		{"live", "UPDATE matches SET is_live=1 WHERE id=?"},
		{"room", "INSERT INTO room_events (match_id,seq,type,created_at) VALUES (?,1,'open','2027-02-07T10:00:00Z')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, id := tieMatchFixture(t)
			ctx := context.Background()
			match := fixtureOf(t, s, id, league.TieDivision2Qualifier)
			mustExec(t, s, tc.prepare, match)
			wantProblem(t, s.DeleteScheduledMatch(ctx, match, nil), ProblemKnockout, "")
			if err := s.DeleteKnockout(ctx, match, ptr[int64](1)); !errors.Is(err, ErrKnockoutPlayed) {
				t.Fatalf("playoff deletion: %v", err)
			}
			if count(t, s, "SELECT count(*) FROM transition_fixtures WHERE season_id=4") != 1 || count(t, s, "SELECT count(*) FROM transition_fixture_entries WHERE season_id=4") != 2 {
				t.Fatal("fixture or tracked entries lost")
			}
			if started, err := fixtureStarted(ctx, s.db, match); err != nil || !started {
				t.Fatalf("fixture state lost: %v", err)
			}
		})
	}
}

func TestRelegationDuelsBelongToTheSeasonBefore(t *testing.T) {
	ctx := context.Background()
	s, id := tieMatchFixture(t)
	duel := fixtureOf(t, s, id, league.TieDivision1Division2)
	mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (900, 3, 'qualifier_relegation', 20, 25)")

	ids := func(season int64) []int64 {
		t.Helper()
		list, err := s.Relegations(ctx, season)
		if err != nil {
			t.Fatal(err)
		}
		out := []int64{}
		for _, k := range list {
			out = append(out, k.ID)
		}
		slices.Sort(out)
		return out
	}
	if got := ids(3); !slices.Equal(got, []int64{duel, 900}) {
		t.Errorf("after season 3: %v, want the duel %d and the match 900", got, duel)
	}
	if got := ids(4); len(got) != 0 {
		t.Errorf("after season 4: %v", got)
	}
}

func TestTeamProfileKeepsTheSeasonItPlayed(t *testing.T) {
	ctx := context.Background()
	s, id := tieMatchFixture(t)
	fixtureOf(t, s, id, league.TieDivision1Division2)
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 10, PlayerID: 101, AttestMinAge: true}, ptr[int64](1),
		time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) SELECT 4, id, 1 FROM teams WHERE slug = 'a2'")

	for _, tc := range []struct {
		name                  string
		current, main, roster int64
		slug                  string
		division              int // 0 for none in the current season
	}{
		{"before the next season", 3, 3, 3, "a10", 1},
		{"once the next season is current", 4, 3, 4, "a10", 1},
		{"in a division of both seasons", 3, 3, 3, "a2", 1},
		{"a team without a duel", 4, 3, 3, "a1", 0},
	} {
		mustExec(t, s, "UPDATE seasons SET is_current = 0")
		mustExec(t, s, "UPDATE seasons SET is_current = 1 WHERE id = ?", tc.current)
		p, err := s.TeamProfile(ctx, tc.slug)
		if err != nil {
			t.Fatal(err)
		}
		division := 0
		if p.Division != nil {
			division = *p.Division
		}
		if p.Main.Season.ID != tc.main || p.Main.IsQualifier || p.RosterSeason.Season.ID != tc.roster || division != tc.division {
			t.Errorf("%s: rank of season %d, roster of %d, division %d", tc.name, p.Main.Season.ID, p.RosterSeason.Season.ID, division)
		}
		if tc.roster == 4 && len(p.Roster) != 1 {
			t.Errorf("%s: %d players", tc.name, len(p.Roster))
		}
	}

	// Only ever entered for a relegation.
	p, err := s.TeamProfile(ctx, "q5")
	if err != nil || p.Main == nil || !p.Main.IsQualifier {
		t.Errorf("qualifier team: %+v, %v", p.Main, err)
	}
}
