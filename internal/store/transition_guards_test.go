package store

import (
	"context"
	"errors"
	"sync"
	"testing"

	"inkwell/internal/league"
)

func publishedTransition(t *testing.T, s *Store) int64 {
	t.Helper()
	ctx := context.Background()
	id := tiedTransition(t, s)
	if _, err := s.PublishTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	return id
}

func tiedTransition(t *testing.T, s *Store) int64 {
	t.Helper()
	ctx := context.Background()
	id := readyTransition(t, s)
	win := league.TieScore{TablesUpper: 4, TablesLower: 0, GamesUpper: 8, GamesLower: 0}
	for _, tie := range []string{league.TieDivision1Division2, league.TieDivision2Qualifier} {
		if err := s.RecordTransitionTie(ctx, id, tie, win, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestPublishedTransitionLocksTargetEntries(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	publishedTransition(t, s)
	before := rows(t, s, "SELECT group_concat(team_id || ':' || division || ':' || is_qualifier) FROM (SELECT * FROM season_teams WHERE season_id = 4 ORDER BY team_id)")

	season := func(id int64) Season {
		se, err := scanSeason(s.db.QueryRow("SELECT "+seasonColumns+" FROM seasons WHERE id = ?", id))
		if err != nil {
			t.Fatal(err)
		}
		return se
	}
	se3, se4 := season(3), season(4)
	for name, err := range map[string]error{
		"enter":     s.SetTeamEntry(ctx, teamID(t, s, "q6"), 4, TeamEntry{Division: 2}, nil),
		"qualifier": s.SetTeamEntry(ctx, teamID(t, s, "q6"), 4, TeamEntry{Division: 2, IsQualifier: true}, nil),
		"move":      s.SetTeamEntry(ctx, teamID(t, s, "a1"), 4, TeamEntry{Division: 2}, nil),
		"remove":    s.RemoveTeamEntry(ctx, teamID(t, s, "a1"), 4, nil),
		"winner":    s.EnterQualifierWinner(ctx, se4, nil),
		"outcome": func() error {
			_, err := s.ApplyOutcome(ctx, se3, 4, nil)
			return err
		}(),
	} {
		if !errors.Is(err, ErrSeasonTeamsPublished) {
			t.Errorf("%s: %v", name, err)
		}
	}
	after := rows(t, s, "SELECT group_concat(team_id || ':' || division || ':' || is_qualifier) FROM (SELECT * FROM season_teams WHERE season_id = 4 ORDER BY team_id)")
	if after != before {
		t.Errorf("Saison 4 changed:\n%s\n%s", before, after)
	}

	// The source season and seasons outside any transition stay editable.
	if err := s.SetTeamEntry(ctx, teamID(t, s, "q6"), 3, TeamEntry{Division: 2, IsQualifier: true}, nil); err != nil {
		t.Errorf("source season: %v", err)
	}
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on) VALUES (9, 'Saison 9', '2030-02-01')")
	if err := s.SetTeamEntry(ctx, teamID(t, s, "q7"), 9, TeamEntry{Division: 1}, nil); err != nil {
		t.Errorf("legacy season: %v", err)
	}
	if err := s.RemoveTeamEntry(ctx, teamID(t, s, "q7"), 9, nil); err != nil {
		t.Errorf("legacy season: %v", err)
	}
}

func TestUnpublishedTransitionLeavesTargetEditable(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := tiedTransition(t, s)
	if err := s.SetTeamEntry(ctx, teamID(t, s, "q6"), 4, TeamEntry{Division: 2}, nil); err != nil {
		t.Fatal(err)
	}
	tr, _ := s.Transition(ctx, id)
	if len(tr.Conflicts) != 1 || tr.Conflicts[0] != "Team q6" {
		t.Errorf("conflicts = %v", tr.Conflicts)
	}
	if err := s.RemoveTeamEntry(ctx, teamID(t, s, "q6"), 4, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentEntryAndPublishStayConsistent(t *testing.T) {
	for range 5 {
		s := transitionFixture(t)
		ctx := context.Background()
		id := tiedTransition(t, s)
		var wg sync.WaitGroup
		var pubErr, entryErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, pubErr = s.PublishTransition(ctx, id, nil)
		}()
		go func() {
			defer wg.Done()
			entryErr = s.SetTeamEntry(ctx, teamID(t, s, "q6"), 4, TeamEntry{Division: 2}, nil)
		}()
		wg.Wait()
		entries := rows(t, s, "SELECT count(*) FROM season_teams WHERE season_id = 4")
		switch {
		case pubErr == nil && errors.Is(entryErr, ErrSeasonTeamsPublished):
			if entries != "24" {
				t.Errorf("published first, %s entries", entries)
			}
		case entryErr == nil && errors.Is(pubErr, ErrTransitionConflicts):
			if entries != "1" {
				t.Errorf("entered first, %s entries", entries)
			}
		default:
			t.Errorf("publish %v, entry %v", pubErr, entryErr)
		}
	}
}

func TestDeleteTeamInTransition(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := readyTransition(t, s)
	if err := s.DeleteTeam(ctx, teamID(t, s, "q1"), nil); !errors.Is(err, ErrTeamInTransition) {
		t.Errorf("ranked qualifier team: %v", err)
	}
	if err := s.DeleteTeam(ctx, teamID(t, s, "a1"), nil); !errors.Is(err, ErrTeamInUse) {
		t.Errorf("frozen team: %v", err)
	}
	if err := s.DeleteTeam(ctx, teamID(t, s, "q7"), nil); err != nil {
		t.Errorf("unranked team: %v", err)
	}
	if err := s.DiscardTransition(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTeam(ctx, teamID(t, s, "q1"), nil); err != nil {
		t.Errorf("after discarding: %v", err)
	}
}

func TestDeleteTeamOnlyInFrozenTablesOrTies(t *testing.T) {
	s := transitionFixture(t)
	ctx := context.Background()
	id := tiedTransition(t, s)
	mustExec(t, s, "INSERT INTO teams (id, slug, name) VALUES (90, 'x', 'Team x'), (91, 'y', 'Team y')")
	mustExec(t, s, `UPDATE league_transitions SET standings = json_insert(standings, '$.division2[#]', json_object('rank', 11, 'teamId', 90))
		WHERE id = ?`, id)
	mustExec(t, s, "UPDATE transition_ties SET no_show_team_id = 91 WHERE transition_id = ? AND tie = ?", id, league.TieDivision1Division2)
	for _, team := range []int64{90, 91} {
		if err := s.DeleteTeam(ctx, team, nil); !errors.Is(err, ErrTeamInTransition) {
			t.Errorf("team %d: %v", team, err)
		}
	}
}
