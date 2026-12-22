package store

import (
	"context"
	"testing"
	"time"
)

// Pages that show or count a team's players take a dach2027 season's from its
// memberships, without those who left.
func TestSeasonRostersIncludeDACHMemberships(t *testing.T) {
	ctx := context.Background()
	s := dachLeague(t)
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	mustJoin(t, s, 1, now, span(1, 7)...)
	mustJoin(t, s, 2, now, span(8, 12)...)
	if err := s.LeaveDACHRoster(ctx, 4, 1, 7, nil, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	season := int64(4)

	team, err := s.TeamProfile(ctx, "crows")
	if err != nil || len(team.Roster) != 6 {
		t.Errorf("team page: %+v, %v", team, err)
	}
	teams, err := s.Teams(ctx, &season)
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range teams {
		if tm.Team.Slug == "crows" && tm.Players != 6 {
			t.Errorf("team list: %d players", tm.Players)
		}
	}
	if players, err := s.Players(ctx, season); err != nil || len(players) != 11 {
		t.Errorf("player list: %d, %v", len(players), err)
	}
	o, err := s.Overview(ctx, season, now)
	if err != nil {
		t.Fatal(err)
	}
	if !o.DACH || o.MinRoster != 6 || len(o.ShortRosters) != 4 || o.ShortRosters[0].Slug != "badgers" || o.ShortRosters[0].Players != 5 {
		t.Errorf("overview: at least %d, short %+v", o.MinRoster, o.ShortRosters)
	}
	d, err := s.ManagerDashboard(ctx, 1)
	if err != nil || len(d.Roster) != 6 {
		t.Fatalf("dashboard: %+v, %v", d, err)
	}
	for _, step := range d.Onboarding {
		if step.Step == "roster" && !step.Done {
			t.Error("a full roster isn't ticked off")
		}
	}

	mustExec(t, s, "INSERT OR IGNORE INTO warning_categories (id, name) VALUES (90, 'Test')")
	by := int64(1)
	player, left := int64(3), int64(7)
	if _, err := s.CreateWarning(ctx, season, WarningSettings{TeamID: 1, PlayerID: &player, CategoryID: 90}, nil, &by); err != nil {
		t.Errorf("a warning for a player: %v", err)
	}
	if _, err := s.CreateWarning(ctx, season, WarningSettings{TeamID: 1, PlayerID: &left, CategoryID: 90}, nil, &by); err != ErrNotOnTeam {
		t.Errorf("a warning for a player who left: %v", err)
	}

	if err := s.SetRoster(ctx, 20, season, 1, "player", &by); err != ErrDACHSeason {
		t.Errorf("a legacy roster entry: %v", err)
	}
	if _, err := s.CopyRosters(ctx, season, 0, &by); err != ErrDACHSeason {
		t.Errorf("copied legacy rosters: %v", err)
	}
	// Left from before the season became a dach2027 one.
	mustExec(t, s, "INSERT INTO rosters (season_id, team_id, player_id, role) VALUES (4, 1, 1, 'player')")
	if team, err := s.TeamProfile(ctx, "crows"); err != nil || len(team.Roster) != 6 {
		t.Errorf("a player on both rosters counts twice: %+v, %v", team, err)
	}
}
