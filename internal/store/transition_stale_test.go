package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"inkwell/internal/league"
)

func recordWinningTies(t *testing.T, s *Store, id int64) {
	t.Helper()
	win := league.TieScore{TablesUpper: 3, TablesLower: 1, GamesUpper: 6, GamesLower: 2}
	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.RecordTransitionTie(context.Background(), id, tie, win, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTransitionStaleAfterADeduction(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	recordWinningTies(t, s, id)
	if tr, err := s.Transition(ctx, id); err != nil || tr.Stale != nil || slices.Contains(tr.Blockers, BlockStale) {
		t.Fatalf("fresh transition: stale %+v, blockers %v, %v", tr.Stale, tr.Blockers, err)
	}

	mustExec(t, s, "INSERT INTO point_deductions (season_id, team_id, points, reason) VALUES (3, ?, 1, 'late')", teamID(t, s, "a5"))
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Stale == nil || tr.Stale.Reason != StaleChanged || !slices.Equal(tr.Stale.Teams, []string{"Team a5"}) {
		t.Fatalf("stale = %+v", tr.Stale)
	}
	if !slices.Contains(tr.Blockers, BlockStale) {
		t.Errorf("blockers = %v", tr.Blockers)
	}
	if from, err := s.TransitionFrom(ctx, 3); err != nil || from.Stale == nil {
		t.Errorf("TransitionFrom: stale %+v, %v", from.Stale, err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTransitionStale) {
		t.Fatalf("publish stale = %v", err)
	}
	if got := rows(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4"); got != "0" {
		t.Errorf("refused publication entered %s teams", got)
	}

	if err := s.DiscardTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	id = readyTransition(t, s)
	recordWinningTies(t, s, id)
	if tr, err := s.Transition(ctx, id); err != nil || tr.Stale != nil {
		t.Fatalf("refrozen: stale %+v, %v", tr.Stale, err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}

	mustExec(t, s, "INSERT INTO point_deductions (season_id, team_id, points, reason) VALUES (3, ?, 1, 'later')", teamID(t, s, "a6"))
	if tr, err := s.Transition(ctx, id); err != nil || tr.Stale != nil || slices.Contains(tr.Blockers, BlockStale) {
		t.Errorf("published transition: stale %+v, blockers %v, %v", tr.Stale, tr.Blockers, err)
	}
}

func TestTransitionStaleAfterAReopenedResult(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	mustExec(t, s, "UPDATE matches SET published = 0 WHERE id = (SELECT min(id) FROM matches WHERE season_id = 3)")
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Stale == nil || tr.Stale.Reason != StaleIncomplete || len(tr.Stale.Teams) != 0 {
		t.Errorf("stale = %+v", tr.Stale)
	}
}

func TestPublishedTransitionRowsCannotBeReparentedInto(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	recordWinningTies(t, s, id)
	if _, err := s.PublishTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (5, 'Saison 5', '2028-02-15', 'dach2027')")
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (6, 'Saison 6', '2029-02-15', 'dach2027')")
	mustExec(t, s, `INSERT INTO league_transitions (id, from_season_id, to_season_id, kind, standings)
		VALUES (99, 5, 6, 'regular', '{"division1": [], "division2": []}')`)
	mustExec(t, s, "INSERT INTO transition_qualifier_places (transition_id, position, team_id) VALUES (99, 6, ?)", teamID(t, s, "q6"))
	mustExec(t, s, `INSERT INTO transition_ties (transition_id, tie, tables_upper, tables_lower, games_upper, games_lower, winner_team_id)
		VALUES (99, 'division1_division2', 3, 1, 6, 2, ?)`, teamID(t, s, "a1"))

	for _, stmt := range []string{
		"UPDATE transition_qualifier_places SET transition_id = ? WHERE transition_id = 99",
		"UPDATE transition_ties SET transition_id = ? WHERE transition_id = 99",
	} {
		_, err := s.db.ExecContext(ctx, stmt, id)
		if err == nil || !strings.Contains(err.Error(), "league transition already published") {
			t.Errorf("%s: %v", stmt, err)
		}
	}
	if got := rows(t, s, "SELECT count(*) FROM transition_qualifier_places WHERE transition_id = 99"); got != "1" {
		t.Errorf("qualifier places left in 99: %s", got)
	}
	mustExec(t, s, "UPDATE transition_qualifier_places SET position = 7 WHERE transition_id = 99")
}
