package store

import (
	"context"
	"strings"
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
	done := func(team int64) string {
		t.Helper()
		d, err := s.ManagerDashboard(ctx, team)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, step := range d.Onboarding {
			if step.Done {
				out = append(out, step.Step)
			}
		}
		return strings.Join(out, " ")
	}
	// The rules ticked for Season 3 are the old ones.
	if err := s.SetOnboardingStep(ctx, 1, "rules", true, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := done(1); len(d.Onboarding) != len(DACHOnboardingSteps) || got != "country dach_roster" {
		t.Errorf("six attested players: %d steps, done %q", len(d.Onboarding), got)
	}
	if err := s.SetOnboardingStep(ctx, 1, "dach_rules", true, nil, now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "DELETE FROM player_attestations WHERE player_id = 1")
	if got := done(1); got != "country dach_rules" {
		t.Errorf("one player without the attestation: done %q", got)
	}
	mustExec(t, s, "INSERT INTO player_attestations (player_id, kind, attested_at) VALUES (1, 'min_age_13', '2027-01-01T00:00:00Z')")
	if got := done(2); got != "country" {
		t.Errorf("five players: done %q", got)
	}
	if got := done(4); got != "" {
		t.Errorf("no country and no players: done %q", got)
	}
	// Without the erased player, who has no attestation, six are left; without a seventh only five.
	mustExec(t, s, "DELETE FROM player_attestations WHERE player_id = 7")
	mustExec(t, s, "UPDATE roster_memberships SET left_at = NULL WHERE player_id = 7")
	if got := done(1); got != "country dach_rules" {
		t.Errorf("seven players, one without the attestation: done %q", got)
	}
	mustExec(t, s, "UPDATE players SET erased_at = '2027-01-21T00:00:00Z' WHERE id = 7")
	if got := done(1); got != "country dach_roster dach_rules" {
		t.Errorf("an erased player counts: done %q", got)
	}
	mustExec(t, s, "UPDATE players SET erased_at = '2027-01-21T00:00:00Z' WHERE id = 6")
	if got := done(1); got != "country dach_rules" {
		t.Errorf("five players and two erased: done %q", got)
	}
	mustExec(t, s, "UPDATE players SET erased_at = NULL WHERE id = 6")
	mustExec(t, s, "UPDATE roster_memberships SET left_at = '2027-01-20T13:00:00Z' WHERE player_id = 7")
	mustExec(t, s, "INSERT INTO teams (id, slug, name, country) VALUES (90, 'herons', 'Herons', 'AT')")
	if got := done(90); got != "country" {
		t.Errorf("a team that isn't entered: done %q", got)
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
