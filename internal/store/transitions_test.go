package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"inkwell/internal/league"
)

// transitionFixture is a complete legacy Saison 3 of two 10-team divisions,
// team aN ranked N in Division 1 and bN in Division 2, an empty DACH 2027
// Saison 4, and qualifier teams q1–q7 that play neither.
func transitionFixture(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on) VALUES (3, 'Saison 3', '2026-02-01')")
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 'dach2027')")
	mustExec(t, s, "INSERT INTO matchdays (id, season_id, no) VALUES (1, 3, 1)")
	id := 0
	for _, prefix := range []string{"a", "b", "q"} {
		n := 10
		if prefix == "q" {
			n = 7
		}
		for i := 1; i <= n; i++ {
			id++
			mustExec(t, s, "INSERT INTO teams (id, slug, name) VALUES (?, ?, ?)", id, fmt.Sprintf("%s%d", prefix, i), fmt.Sprintf("Team %s%d", prefix, i))
			if prefix != "q" {
				division := 1
				if prefix == "b" {
					division = 2
				}
				mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (3, ?, ?)", id, division)
			}
		}
	}
	for base := 0; base <= 10; base += 10 {
		for i := 1; i <= 10; i++ {
			for j := i + 1; j <= 10; j++ {
				mustExec(t, s, `INSERT INTO matches (season_id, matchday_id, team_a, team_b, published, has_result, score_a, score_b)
					VALUES (3, 1, ?, ?, 1, 1, 4, 2)`, base+i, base+j)
			}
		}
	}
	return s
}

func teamID(t *testing.T, s *Store, slug string) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow("SELECT id FROM teams WHERE slug = ?", slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func qualifierSlugs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("q%d", i+1)
	}
	return out
}

func readyTransition(t *testing.T, s *Store) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := s.CreateTransition(ctx, 3, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionQualifier(ctx, id, qualifierSlugs(5), true, nil); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTransitionFreezesOnlyACompleteSource(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	mustExec(t, s, "UPDATE matches SET published = 0 WHERE id = 1")
	if _, err := s.CreateTransition(ctx, 3, 4, nil); !errors.Is(err, ErrSourceIncomplete) {
		t.Fatalf("open match: %v", err)
	}
	mustExec(t, s, "UPDATE matches SET published = 1 WHERE id = 1")
	if _, err := s.CreateTransition(ctx, 4, 3, nil); !errors.Is(err, league.ErrNoTransition) {
		t.Errorf("backwards: %v", err)
	}
	if _, err := s.CreateTransition(ctx, 3, 3, nil); !errors.Is(err, ErrTransitionSeasons) {
		t.Errorf("into itself: %v", err)
	}
	id, err := s.CreateTransition(ctx, 3, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTransition(ctx, 3, 4, nil); !errors.Is(err, ErrTransitionExists) {
		t.Errorf("twice: %v", err)
	}

	// A result corrected after freezing changes nothing in the frozen tables.
	mustExec(t, s, "UPDATE matches SET score_a = 0, score_b = 6 WHERE season_id = 3")
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != league.TransitionExpansion2027 || tr.Division1[0].Team.Slug != "a1" || tr.Division2[9].Team.Slug != "b10" {
		t.Errorf("frozen = %s %v / %v", tr.Kind, tr.Division1[0], tr.Division2[9])
	}
	if strings.Join(tr.Blockers, ",") != BlockQualifier+","+BlockStale || tr.Preview != nil {
		t.Errorf("blockers = %v", tr.Blockers)
	}
	if tr.Stale == nil || tr.Stale.Reason != StaleChanged || len(tr.Stale.Teams) != 20 {
		t.Errorf("stale = %+v", tr.Stale)
	}

	// Discarding frees the source for a fresh freeze, now of the corrected table.
	if err := s.DiscardTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	id, err = s.CreateTransition(ctx, 3, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tr, _ := s.Transition(ctx, id); tr.Division1[0].Team.Slug != "a10" {
		t.Errorf("refrozen leader = %s", tr.Division1[0].Team.Slug)
	}
}

func TestTransitionRefusesAnAmbiguousCut(t *testing.T) {
	s := transitionFixture(t)
	// A b3–b4 draw leaves both level on points, games and head to head.
	mustExec(t, s, `UPDATE matches SET score_a = 3, score_b = 3 WHERE team_a = ? AND team_b = ?`, teamID(t, s, "b3"), teamID(t, s, "b4"))
	tables, err := s.Standings(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if r := tables[1].Rows; r[2].Rank != r[3].Rank {
		t.Fatalf("fixture doesn't tie b3 and b4: %+v %+v", r[2], r[3])
	}
	if _, err := s.CreateTransition(context.Background(), 3, 4, nil); !errors.Is(err, league.ErrAmbiguousPosition) {
		t.Errorf("tie at #3/#4: %v", err)
	}
}

func TestTransitionQualifierRanking(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id, err := s.CreateTransition(ctx, 3, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		slugs    []string
		finalize bool
		err      error
	}{
		"league team":   {[]string{"q1", "b2", "q3", "q4", "q5"}, true, ErrQualifierTeamTwice},
		"twice":         {[]string{"q1", "q1", "q3", "q4", "q5"}, true, ErrQualifierTeamTwice},
		"unknown":       {[]string{"q1", "nobody", "q3", "q4", "q5"}, true, ErrUnknownTeam},
		"no fifth":      {qualifierSlugs(4), true, ErrQualifierShort},
		"draft of four": {qualifierSlugs(4), false, nil},
	} {
		if err := s.SetTransitionQualifier(ctx, id, tc.slugs, tc.finalize, nil); !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%s: %v, want %v", name, err, tc.err)
		}
	}
	if err := s.SetTransitionQualifier(ctx, id, []string{"q2", "q1", "q3", "q4", "q6", "q5"}, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionQualifier(ctx, id, qualifierSlugs(5), true, nil); !errors.Is(err, ErrQualifierFinalized) {
		t.Errorf("after finalizing: %v", err)
	}
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Preview == nil || tr.Ties[1].Lower.Team != "q6" || placements(tr.Preview.Division2) != "b4 b5 b6 b7 b8 b9 q2 q1 q3 q4" {
		t.Fatalf("preview = %+v", tr.Preview)
	}
	if strings.Join(tr.Blockers, ",") != BlockTies {
		t.Errorf("blockers = %v", tr.Blockers)
	}

	if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 3}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ReopenTransitionQualifier(ctx, id, nil); !errors.Is(err, ErrTieRecorded) {
		t.Errorf("reopen with the tie played: %v", err)
	}
	if err := s.ClearTransitionTie(ctx, id, league.TieDivision2Qualifier, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ReopenTransitionQualifier(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionQualifier(ctx, id, qualifierSlugs(5), true, nil); err != nil {
		t.Errorf("after reopening: %v", err)
	}
	if got := rows(t, s, "SELECT action FROM audit_log WHERE action LIKE 'transition.%' ORDER BY id"); got !=
		"transition.freeze\ntransition.qualifier\ntransition.qualifier\ntransition.tie\ntransition.tie.clear\ntransition.qualifier.reopen\ntransition.qualifier" {
		t.Errorf("audit:\n%s", got)
	}
}

func placements(ps []league.Placement) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Team)
	}
	return strings.Join(out, " ")
}

func TestTransitionLevelTieNeedsARuling(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	level := league.TieScore{TablesUpper: 2, TablesLower: 2, GamesUpper: 5, GamesLower: 5}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, level, nil, nil); !errors.Is(err, league.ErrTieLevel) {
		t.Fatalf("level without ruling: %v", err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTiesOpen) {
		t.Errorf("publish with the level tie undecided: %v", err)
	}
	ruling := &league.TieRuling{Winner: "b3", Reason: "  Ratsbeschluss 7.2.: Entscheidungsspiel b3  "}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, level, ruling, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTransitionTie(ctx, id, "captain_bo1", level, ruling, nil); !errors.Is(err, ErrUnknownTie) {
		t.Errorf("unknown tie: %v", err)
	}
	tr, _ := s.Transition(ctx, id)
	if tie := tr.Ties[0]; !tie.Recorded || tie.Winner != "b3" || tie.Ruling != "Ratsbeschluss 7.2.: Entscheidungsspiel b3" {
		t.Errorf("tie = %+v", tie)
	}
	if got := rows(t, s, "SELECT detail ->> 'ruling' FROM audit_log WHERE action = 'transition.tie'"); got != "Ratsbeschluss 7.2.: Entscheidungsspiel b3" {
		t.Errorf("audited ruling = %q", got)
	}

	if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, league.TieScore{NoShow: "q5"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	tr, _ = s.Transition(ctx, id)
	if tie := tr.Ties[1]; tie.Score.NoShow != "q5" || tie.Winner != "b10" || tie.Ruling != "" {
		t.Errorf("no-show tie = %+v", tie)
	}
	if err := s.ClearTransitionTie(ctx, id, "captain_bo1", nil); !errors.Is(err, ErrUnknownTie) {
		t.Errorf("clear unknown tie: %v", err)
	}
}

func TestTransitionPublishesAllWinnerCombinationsOnce(t *testing.T) {
	win := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
	lose := league.TieScore{TablesUpper: 1, TablesLower: 3, GamesUpper: 2, GamesLower: 6}
	for _, tc := range []struct {
		tie1, tie2 league.TieScore
		in1, last2 string
		out        string
	}{
		{win, win, "a10", "b3 b10", ""},
		{win, lose, "a10", "b3 q5", "b10"},
		{lose, win, "b3", "a10 b10", ""},
		{lose, lose, "b3", "a10 q5", "b10"},
	} {
		t.Run(tc.in1+"/"+tc.last2, func(t *testing.T) {
			s := transitionFixture(t)
			ctx := context.Background()
			mustExec(t, s, "UPDATE teams SET active = 0 WHERE slug = 'q5'")
			id := readyTransition(t, s)
			for tie, score := range map[string]league.TieScore{league.TieDivision1Division2: tc.tie1, league.TieDivision2Qualifier: tc.tie2} {
				if err := s.RecordTransitionTie(ctx, id, tie, score, nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			pub, err := s.PublishTransition(ctx, id, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := rows(t, s, "SELECT detail ->> 'reactivated' FROM audit_log WHERE action = 'transition.publish'"); (got == `["q5"]`) != strings.HasSuffix(tc.last2, "q5") {
				t.Errorf("reactivated = %s", got)
			}
			if pub.Entered != 24 || pub.Kept != 0 {
				t.Errorf("published = %+v", pub)
			}
			d1, d2 := entrySlugs(t, s, 4, 1, ""), entrySlugs(t, s, 4, 2, "")
			if len(strings.Fields(d1)) != 12 || len(strings.Fields(d2)) != 12 || !strings.Contains(d1, tc.in1) {
				t.Errorf("Saison 4: %s / %s", d1, d2)
			}
			for _, slug := range strings.Fields(tc.last2) {
				if !strings.Contains(" "+d2+" ", " "+slug+" ") {
					t.Errorf("%s missing from Division 2: %s", slug, d2)
				}
			}
			tr, _ := s.Transition(ctx, id)
			if tr.Published == nil || strings.Join(tr.Result.Out, " ") != tc.out {
				t.Errorf("result = %+v", tr.Result)
			}
			if q5 := rows(t, s, "SELECT active FROM teams WHERE slug = 'q5'"); (tc.last2 == "b3 q5" || tc.last2 == "a10 q5") != (q5 == "1") {
				t.Errorf("q5 active = %s", q5)
			}

			if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTransitionPublished) {
				t.Errorf("again: %v", err)
			}
			if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, tc.tie1, nil, nil); !errors.Is(err, ErrTransitionPublished) {
				t.Errorf("tie after publishing: %v", err)
			}
			if err := s.DiscardTransition(ctx, id, nil); !errors.Is(err, ErrTransitionPublished) {
				t.Errorf("discard after publishing: %v", err)
			}
			if _, err := s.db.Exec("DELETE FROM transition_ties WHERE transition_id = ?", id); err == nil {
				t.Error("a published tie result can be deleted in SQL")
			}
			if _, err := s.db.Exec("UPDATE league_transitions SET result = '{}' WHERE id = ?", id); err == nil {
				t.Error("a published transition can be changed in SQL")
			}
			if got := rows(t, s, "SELECT count(*) FROM audit_log WHERE action = 'transition.publish'"); got != "1" {
				t.Errorf("%s publish audits", got)
			}

			// The published transition into Saison 4 doesn't block the regular one out of
			// it, which waits for Saison 4's duels.
			mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (5, 'Saison 5', '2028-02-15', 'dach2027')")
			if _, err := s.CreateTransition(ctx, 4, 5, nil); !errors.Is(err, ErrSourceIncomplete) {
				t.Errorf("Saison 4 → 5: %v", err)
			}
			if _, err := s.CreateTransition(ctx, 3, 5, nil); !errors.Is(err, ErrTransitionExists) {
				t.Errorf("Saison 3 again: %v", err)
			}
		})
	}
}

func TestTransitionPublishKeepsMatchingEntriesAndRefusesConflicts(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	win := league.TieScore{TablesUpper: 4, TablesLower: 0, GamesUpper: 8, GamesLower: 0}
	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.RecordTransitionTie(ctx, id, tie, win, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (4, ?, 1)", teamID(t, s, "a1"))
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (4, ?, 1)", teamID(t, s, "b4"))
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (4, ?, 2)", teamID(t, s, "q6"))
	tr, _ := s.Transition(ctx, id)
	if strings.Join(tr.Conflicts, ",") != "Team b4,Team q6" || strings.Join(tr.Blockers, ",") != BlockConflicts {
		t.Errorf("conflicts = %v, blockers %v", tr.Conflicts, tr.Blockers)
	}
	if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTransitionConflicts) {
		t.Fatalf("with conflicts: %v", err)
	}
	if got := rows(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4"); got != "3" {
		t.Errorf("a refused publication entered teams: %s entries", got)
	}
	mustExec(t, s, "DELETE FROM season_teams WHERE season_id = 4 AND team_id IN (?, ?)", teamID(t, s, "b4"), teamID(t, s, "q6"))
	pub, err := s.PublishTransition(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Entered != 23 || pub.Kept != 1 {
		t.Errorf("published = %+v", pub)
	}
}

func TestTransitionConcurrentPublishEntersOnce(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	win := league.TieScore{TablesUpper: 4, TablesLower: 0, GamesUpper: 8, GamesLower: 0}
	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.RecordTransitionTie(ctx, id, tie, win, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.PublishTransition(ctx, id, nil)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrTransitionPublished):
			t.Errorf("concurrent publish: %v", err)
		}
	}
	if ok != 1 || rows(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4") != "24" {
		t.Errorf("%d publications succeeded", ok)
	}
}
