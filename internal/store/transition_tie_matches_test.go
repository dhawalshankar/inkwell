package store

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"inkwell/internal/league"
)

// tieMatchFixture is transitionFixture with account 1 (admin), the managers 2
// to 5 of teams 10, 13, 20 and 25, players 101–116 and q5 entered into
// Saison 3 for the qualifier relegation, so dach2027 relegation duels of
// Saison 3 can be published.
func tieMatchFixture(t *testing.T) (*Store, int64) {
	t.Helper()
	s := transitionFixture(t)
	mustExec(t, s, `INSERT INTO accounts (id, email, name, password_hash) VALUES
		(1, 'admin@example.org', 'A', 'x'), (2, 'c1@example.org', 'C1', 'x'), (3, 'c2@example.org', 'C2', 'x'),
		(4, 'c3@example.org', 'C3', 'x'), (5, 'c4@example.org', 'C4', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (1, 'admin'), (2, 'manager'), (3, 'manager'), (4, 'manager'), (5, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES
			(10, 2, '2026-01-01T00:00:00Z'), (13, 3, '2026-01-01T00:00:00Z'), (20, 4, '2026-01-01T00:00:00Z'), (25, 5, '2026-01-01T00:00:00Z')`)
	for id := 101; id <= 116; id++ {
		mustExec(t, s, "INSERT INTO players (id, slug, name) VALUES (?, ?, ?)", id, fmt.Sprintf("pl%d", id), fmt.Sprintf("Player %d", id))
	}
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES (3, 25, 2, 1)")
	return s, readyTransition(t, s)
}

func tieOf(t *testing.T, s *Store, id int64, tieID string) TransitionTie {
	t.Helper()
	tr, err := s.Transition(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, tie := range tr.Ties {
		if tie.ID == tieID {
			return tie
		}
	}
	t.Fatalf("no tie %s", tieID)
	return TransitionTie{}
}

func TestTransitionTiesFollowTheirDachDuels(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	// Tie 1 is a10 (upper) against b3, played with b3 as side a; tie 2 is b10
	// against q5.
	mustExec(t, s, `INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES
		(900, 3, 'div1_relegation', 13, 10, 'dach2027'), (901, 3, 'qualifier_relegation', 20, 25, 'dach2027')`)

	b3Wins := league.TieScore{TablesUpper: 1, TablesLower: 3, GamesUpper: 2, GamesLower: 6}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, admin); !errors.Is(err, ErrTieMatchOpen) {
		t.Fatalf("manual result before the duel: %v", err)
	}
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision1Division2, admin); !errors.Is(err, ErrTieMatchOpen) {
		t.Fatalf("sync before the duel: %v", err)
	}

	mustPublish(t, s, roomPub(t, s, 900, 1, dachSeats(101, 105, "aa", "aa", "aa", "bb")))
	a10Wins := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, a10Wins, nil, admin); !errors.Is(err, ErrTieMatchMismatch) {
		t.Fatalf("result contradicting the duel: %v", err)
	}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, admin); err != nil {
		t.Fatal(err)
	}
	if tie := tieOf(t, s, id, league.TieDivision1Division2); tie.Winner != "b3" || tie.Score != b3Wins {
		t.Errorf("tie 1 = %+v", tie)
	}

	mustPublish(t, s, roomPub(t, s, 901, 1, dachSeats(109, 113, "aa", "bb", "draw", "draw")))
	level := league.TieScore{TablesUpper: 1, TablesLower: 1, GamesUpper: 4, GamesLower: 4}
	ownRuling := &league.TieRuling{Winner: "b10", Reason: "Admin meint b10"}
	for _, try := range []func() error{
		func() error {
			return s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, level, ownRuling, admin)
		},
		func() error { return s.SyncTransitionTie(ctx, id, league.TieDivision2Qualifier, admin) },
	} {
		if err := try(); !errors.Is(err, ErrTieMatchRuling) {
			t.Fatalf("tie 2 before the official ruling: %v", err)
		}
	}
	if _, err := s.RecordDachRuling(ctx, 901, 1, DachRuling{Winner: "b", Note: "Ratsbeschluss 7.2.", By: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, level, ownRuling, admin); !errors.Is(err, ErrTieMatchMismatch) {
		t.Fatalf("ruling against the official one: %v", err)
	}
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	if tie := tieOf(t, s, id, league.TieDivision2Qualifier); tie.Winner != "q5" || tie.Ruling != "Ratsbeschluss 7.2." || tie.Score != level {
		t.Errorf("tie 2 = %+v", tie)
	}

	tr, err := s.Transition(ctx, id)
	if err != nil || tr.Result == nil || len(tr.Blockers) != 0 {
		t.Fatalf("preview: %v, blockers %v", err, tr.Blockers)
	}

	// A correction after the preview flips tie 1: publication waits until the
	// tie follows it.
	mustPublish(t, s, adminPub(900, 1, dachSeats(101, 105, "bb", "bb", "bb", "aa"), "Protokollfehler"))
	if _, err := s.PublishTransition(ctx, id, admin); !errors.Is(err, ErrTieMatchStale) {
		t.Fatalf("publish after the correction: %v", err)
	}
	links, err := s.TransitionTieMatches(ctx, id)
	if err != nil || len(links) != 2 || !links[0].Stale || links[0].Revision != 2 || links[1].Stale {
		t.Fatalf("tie matches = %+v, %v", links, err)
	}
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision1Division2, admin); err != nil {
		t.Fatal(err)
	}
	if tie := tieOf(t, s, id, league.TieDivision1Division2); tie.Winner != "a10" || tie.Score != a10Wins {
		t.Errorf("tie 1 after the correction = %+v", tie)
	}

	if err := s.ReopenDachResult(ctx, 900, 2, "Einspruch", admin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishTransition(ctx, id, admin); !errors.Is(err, ErrTieMatchStale) || !errors.Is(err, ErrTieMatchOpen) {
		t.Fatalf("publish with the duel reopened: %v", err)
	}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, a10Wins, nil, admin); !errors.Is(err, ErrTieMatchOpen) {
		t.Fatalf("manual result with the duel reopened: %v", err)
	}
	mustPublish(t, s, adminPub(900, 2, dachSeats(101, 105, "bb", "bb", "bb", "aa"), "Einspruch abgewiesen"))

	if _, err := s.PublishTransition(ctx, id, admin); err != nil {
		t.Fatal(err)
	}
	division := func(slug string) string {
		return rows(t, s, fmt.Sprintf("SELECT division FROM season_teams WHERE season_id = 4 AND team_id = (SELECT id FROM teams WHERE slug = '%s')", slug))
	}
	if division("a10") != "1" || division("b3") != "2" || division("q5") != "2" || division("b10") != "" {
		t.Errorf("divisions: a10 %s, b3 %s, q5 %s, b10 %q", division("a10"), division("b3"), division("q5"), division("b10"))
	}
	if got := rows(t, s, `SELECT group_concat(detail ->> 'tie' || ':' || (detail ->> 'source') || ':' ||
		coalesce(detail ->> 'revision', '-') || ':' || coalesce(detail ->> 'ruling', '-'), ' ')
		FROM (SELECT detail FROM audit_log WHERE action = 'transition.tie' ORDER BY id)`); got !=
		"division1_division2:match:1:- division2_qualifier:match:1:Ratsbeschluss 7.2. division1_division2:match:2:-" {
		t.Errorf("tie audit = %s", got)
	}
}

func TestTransitionTieFromAForfeitedDuel(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (900, 3, 'div1_relegation', 10, 13, 'dach2027')")
	tables := dachSeats(101, 105, "aa", "aa", "aa", "aa")
	tables[3] = DachTable{No: 4, PlayerA: ptr[int64](104), Outcome: "a", Forfeit: "b"}
	mustPublish(t, s, roomPub(t, s, 900, 1, tables))
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision1Division2, nil); err != nil {
		t.Fatal(err)
	}
	o, err := s.DachResultOutcome(ctx, 900)
	if err != nil {
		t.Fatal(err)
	}
	want := league.TieScore{TablesUpper: o.TablesA, TablesLower: o.TablesB, GamesUpper: o.GamesA, GamesLower: o.GamesB}
	if tie := tieOf(t, s, id, league.TieDivision1Division2); tie.Winner != "a10" || tie.Score != want {
		t.Errorf("tie = %+v, want %+v", tie, want)
	}
}

func TestTransitionTieWithoutADachDuel(t *testing.T) {
	ctx := context.Background()
	b3Wins := league.TieScore{TablesUpper: 1, TablesLower: 3, GamesUpper: 2, GamesLower: 6}
	a10Wins := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}

	t.Run("manual", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		if err := s.SyncTransitionTie(ctx, id, league.TieDivision1Division2, nil); !errors.Is(err, ErrNoTieMatch) {
			t.Errorf("sync without a duel: %v", err)
		}
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, s, "SELECT detail ->> 'source' FROM audit_log WHERE action = 'transition.tie'"); got != "manual" {
			t.Errorf("audited source = %q", got)
		}
	})

	t.Run("legacy source match", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (800, 3, 'div1_relegation', 10, 13)")
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, nil); !errors.Is(err, ErrTieMatchOpen) {
			t.Fatalf("unplayed legacy match: %v", err)
		}
		mustExec(t, s, "UPDATE matches SET has_result = 1, published = 1, score_a = 1, score_b = 2 WHERE id = 800")
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, a10Wins, nil, nil); !errors.Is(err, ErrTieMatchMismatch) {
			t.Fatalf("winner against the legacy match: %v", err)
		}
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, a10Wins, nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, s, "SELECT detail ->> 'source' || ':' || (detail ->> 'match') FROM audit_log WHERE action = 'transition.tie' ORDER BY id LIMIT 1"); got != "legacy_match:800" {
			t.Errorf("audited source = %q", got)
		}
		mustExec(t, s, "UPDATE matches SET score_a = 2, score_b = 1 WHERE id = 800")
		if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTieMatchStale) {
			t.Fatalf("publish after the legacy match was corrected: %v", err)
		}
		mustExec(t, s, "UPDATE matches SET score_a = 1, score_b = 2 WHERE id = 800")
		if _, err := s.PublishTransition(ctx, id, nil); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("dach2027 match pairing other teams", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (900, 3, 'div1_relegation', 10, 14, 'dach2027')")
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, nil); !errors.Is(err, ErrTieMatchTeams) {
			t.Errorf("record: %v", err)
		}
	})

	t.Run("two matches", func(t *testing.T) {
		s, id := tieMatchFixture(t)
		mustExec(t, s, `INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES
			(800, 3, 'div1_relegation', 10, 13, 'legacy'), (900, 3, 'div1_relegation', 13, 10, 'dach2027')`)
		if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, b3Wins, nil, nil); !errors.Is(err, ErrTieMatchAmbiguous) {
			t.Errorf("record: %v", err)
		}
	})
}

func TestManualFirstTieDoesNotSkipReopenedSecondTie(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, league.TieScore{TablesUpper: 1, TablesLower: 3, GamesUpper: 2, GamesLower: 6}, nil, admin); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (901, 3, 'qualifier_relegation', 20, 25, 'dach2027')")
	mustPublish(t, s, roomPub(t, s, 901, 1, dachSeats(109, 113, "aa", "aa", "aa", "aa")))
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	if err := s.ReopenDachResult(ctx, 901, 1, "Einspruch", admin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishTransition(ctx, id, admin); !errors.Is(err, ErrTieMatchStale) {
		t.Fatalf("expected stale second tie, got %v", err)
	}
}

func TestRuleTransitionTieAndMixedTies(t *testing.T) {
	s, id := tieMatchFixture(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	mustExec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES (901, 3, 'qualifier_relegation', 20, 25, 'dach2027')")
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}, nil, admin); err != nil {
		t.Fatal(err)
	}
	if err := s.RuleTransitionTie(ctx, id, league.TieDivision1Division2, 1, "a10", "x", 1); !errors.Is(err, ErrNoTieMatch) {
		t.Fatalf("ruling a manual tie: %v", err)
	}
	mustPublish(t, s, roomPub(t, s, 901, 1, dachSeats(109, 113, "aa", "bb", "draw", "draw")))
	links, err := s.TransitionTieMatches(ctx, id)
	if err != nil || len(links) != 1 || links[0].TieID != league.TieDivision2Qualifier || !errors.Is(links[0].Waiting, ErrTieMatchRuling) || links[0].Revision != 1 || !links[0].UpperIsA {
		t.Fatalf("tie matches = %+v, %v", links, err)
	}
	if err := s.RuleTransitionTie(ctx, id, league.TieDivision2Qualifier, 1, "a10", "Ratsbeschluss", 1); !errors.Is(err, ErrInvalidDachResult) {
		t.Fatalf("ruling for a team outside the tie: %v", err)
	}
	if err := s.RuleTransitionTie(ctx, id, league.TieDivision2Qualifier, 2, "q5", "Ratsbeschluss", 1); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("ruling an older revision: %v", err)
	}
	if err := s.RuleTransitionTie(ctx, id, league.TieDivision2Qualifier, 1, "q5", "Ratsbeschluss", 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncTransitionTie(ctx, id, league.TieDivision2Qualifier, admin); err != nil {
		t.Fatal(err)
	}
	if tie := tieOf(t, s, id, league.TieDivision2Qualifier); tie.Winner != "q5" || tie.Ruling != "Ratsbeschluss" {
		t.Fatalf("ruled tie = %+v", tie)
	}

	// A stale snapshot is reported before a stale tie: refreezing drops both.
	if err := s.ReopenDachResult(ctx, 901, 1, "Einspruch", admin); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO point_deductions (season_id, team_id, points, reason) VALUES (3, ?, 1, 'late')", teamID(t, s, "a5"))
	if _, err := s.PublishTransition(ctx, id, admin); !errors.Is(err, ErrTransitionStale) || errors.Is(err, ErrTieMatchStale) {
		t.Fatalf("publish stale with a reopened duel: %v", err)
	}
}

func TestTransitionTieMatchesKeepAnAmbiguousTie(t *testing.T) {
	s, id := tieMatchFixture(t)
	mustExec(t, s, `INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES
		(800, 3, 'div1_relegation', 10, 13, 'legacy'), (900, 3, 'div1_relegation', 13, 10, 'dach2027'),
		(901, 3, 'qualifier_relegation', 20, 19, 'dach2027')`)
	links, err := s.TransitionTieMatches(context.Background(), id)
	if err != nil || len(links) != 2 || !errors.Is(links[0].Waiting, ErrTieMatchAmbiguous) || !errors.Is(links[1].Waiting, ErrTieMatchTeams) || links[0].MatchID != 0 {
		t.Fatalf("tie matches = %+v, %v", links, err)
	}
}

func TestInconsistentTieDoesNotHideOtherMatches(t *testing.T) {
	s, id := tieMatchFixture(t)
	mustExec(t, s, `INSERT INTO matches (id, season_id, stage, team_a, team_b, competition_format) VALUES
 (900,3,'div1_relegation',13,10,'dach2027'),(901,3,'qualifier_relegation',20,25,'dach2027')`)
	mustPublish(t, s, roomPub(t, s, 900, 1, dachSeats(101, 105, "aa", "aa", "aa", "bb")))
	mustExec(t, s, "UPDATE dach_results SET winner='b' WHERE match_id=900")
	links, err := s.TransitionTieMatches(context.Background(), id)
	if err != nil || len(links) != 2 || !errors.Is(links[0].Waiting, ErrTieMatchInvalid) || !errors.Is(links[1].Waiting, ErrTieMatchOpen) {
		t.Fatalf("%+v %v", links, err)
	}
}

func TestTransitionIgnoresPreviousSeasonsRematch(t *testing.T) {
	s := dachTransitionFixture(t)
	ctx := context.Background()
	id, err := s.CreateTransition(ctx, 4, 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionQualifier(ctx, id, []string{"r1", "r2", "r3"}, true, nil); err != nil {
		t.Fatal(err)
	}
	tr, err := s.Transition(ctx, id)
	if err != nil || len(tr.Ties) != 2 {
		t.Fatalf("missing ties: %v", err)
	}
	tie := tr.Ties[0]
	// The same teams played for entry into season 4. Their new tie is for season 5.
	mustExec(t, s, `INSERT INTO matches(id,season_id,stage,team_a,team_b,competition_format) VALUES (902,4,?,?,?,'dach2027')`, tieStages[tie.ID], tr.Team(tie.Upper.Team).ID, tr.Team(tie.Lower.Team).ID)
	links, err := s.TransitionTieMatches(ctx, id)
	if err != nil || len(links) != 0 {
		t.Fatalf("unrelated rematch: %+v %v", links, err)
	}
}
