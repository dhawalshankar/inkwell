package store

import (
	"context"
	"errors"
	"strconv"
	"testing"
)

func managerLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name, discord, founded) VALUES
			(1, 'crows', 'Soot Crows', 'https://discord.example/crows', NULL), (2, 'bears', 'Bramble Badgers', NULL, NULL),
			(3, 'ducks', 'Puddle Ducks', NULL, NULL);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (2, 1, 2), (2, 2, 2);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1), (2, 2, 1), (3, 2, 2);
		INSERT INTO players (id, slug, name, erased_at) VALUES
			(1, 'ann', 'Ann', NULL), (2, 'bo', 'Bo', NULL), (3, 'cy', 'Cy', NULL), (4, 'di', 'Di', NULL),
			(5, 'gone', 'Gelöscht', '2026-10-01T00:00:00Z'), (6, 'eve', 'Eve', NULL);
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(1, 6, 1, 'player'),
			(2, 2, 1, 'player'), (2, 1, 1, 'captain'), (2, 3, 1, 'sub'), (2, 4, 1, 'player'), (2, 5, 1, 'player');
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, scheduled_at, published, has_result, score_a, score_b) VALUES
			(10, 1, 1, 1, 2, '2025-09-10T18:00:00Z', 1, 1, NULL, NULL),
			(11, 2, 3, 2, 1, '2026-09-20T18:00:00Z', 1, 1, 4, 2),
			(12, 2, 2, 1, 2, NULL, 0, 0, NULL, NULL),
			(13, 2, 2, 1, 2, '2026-09-10T18:00:00Z', 0, 1, 3, 3);`)
	return s
}

func TestAddManagerCases(t *testing.T) {
	s := managerLeague(t)
	ctx := context.Background()
	admin, _ := signUp(t, s, "admin@example.org", "admin")

	m, token, err := s.AddManager(ctx, 1, " Neu@Example.org ", &admin.ID, t0)
	if err != nil || token == "" || m.Email != "neu@example.org" || m.Active || m.AddedAt != stamp(t0) {
		t.Fatalf("new account: %+v %q %v", m, token, err)
	}
	if acc, err := s.TokenAccount(ctx, TokenInvite, token, t0); err != nil || !acc.HasRole("manager") {
		t.Fatalf("invite = %+v %v", acc, err)
	}

	// Pending: a new invite replaces the old one.
	m2, token2, err := s.AddManager(ctx, 2, "neu@example.org", &admin.ID, t0)
	if err != nil || token2 == "" || token2 == token || m2.AccountID != m.AccountID {
		t.Fatalf("pending account: %+v %q %v", m2, token2, err)
	}
	if _, err := s.TokenAccount(ctx, TokenInvite, token, t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("old invite still valid: %v", err)
	}

	judge, _ := signUp(t, s, "judge@example.org", "judge")
	m3, token3, err := s.AddManager(ctx, 1, "judge@example.org", &admin.ID, t0)
	if err != nil || token3 != "" || !m3.Active || m3.Name != "Kim" {
		t.Fatalf("active account: %+v %q %v", m3, token3, err)
	}
	if acc, _ := s.AccountByID(ctx, judge.ID); !acc.HasRole("manager") || !acc.HasRole("judge") {
		t.Fatalf("roles = %v", acc.Roles)
	}

	if _, _, err := s.AddManager(ctx, 1, "judge@example.org", &admin.ID, t0); !errors.Is(err, ErrAlreadyManager) {
		t.Fatalf("again: %v", err)
	}
	if err := s.SetDisabled(ctx, judge.ID, true, &admin.ID, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddManager(ctx, 2, "judge@example.org", &admin.ID, t0); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("disabled: %v", err)
	}
	if _, _, err := s.AddManager(ctx, 99, "x@example.org", &admin.ID, t0); !errors.Is(err, ErrNoTeam) {
		t.Fatalf("no team: %v", err)
	}
	if _, _, err := s.AddManager(ctx, 1, "kein-at", &admin.ID, t0); !errors.Is(err, ErrBadEmail) {
		t.Fatalf("bad email: %v", err)
	}

	list, err := s.Managers(ctx, 1)
	if err != nil || len(list) != 2 || list[0].Email != "neu@example.org" || list[1].Email != "judge@example.org" {
		t.Fatalf("managers = %+v %v", list, err)
	}
	if teams, err := s.ManagedTeams(ctx, m.AccountID); err != nil || len(teams) != 2 || teams[0].Slug != "bears" {
		t.Fatalf("teams = %+v %v", teams, err)
	}
	if ok, _ := s.ManagesTeam(ctx, judge.ID, 2); ok {
		t.Fatal("judge manages bears")
	}

	var action, target, detail string
	if err := s.db.QueryRow("SELECT action, target, detail FROM audit_log WHERE action = 'manager.add' ORDER BY id LIMIT 1").
		Scan(&action, &target, &detail); err != nil || target != "Soot Crows" || detail != `{"account":`+strconv.FormatInt(m.AccountID, 10)+`}` {
		t.Fatalf("audit = %s %s %s %v", action, target, detail, err)
	}

	if err := s.RemoveManager(ctx, 1, judge.ID, &admin.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveManager(ctx, 1, judge.ID, &admin.ID); !errors.Is(err, ErrNotManager) {
		t.Fatalf("remove again: %v", err)
	}
	if acc, _ := s.AccountByID(ctx, judge.ID); !acc.HasRole("manager") {
		t.Fatal("removing the link took the role")
	}
	if ta, _ := s.TeamAdmin(ctx, 1, 0); ta.Managers != 1 {
		t.Fatalf("managers count = %d", ta.Managers)
	}
}

func TestManagerDashboardAndOnboarding(t *testing.T) {
	s := managerLeague(t)
	ctx := context.Background()
	v0, _ := s.DataVersion(ctx)

	d, err := s.ManagerDashboard(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Season == nil || d.Season.ID != 2 || d.Division == nil || *d.Division != 2 {
		t.Fatalf("season = %+v, division %v", d.Season, d.Division)
	}
	if len(d.Roster) != 4 || d.Roster[0].Slug != "ann" || d.Roster[0].Role != "captain" || d.Roster[3].Role != "sub" {
		t.Fatalf("roster = %+v", d.Roster)
	}
	if len(d.Matches) != 3 || d.Matches[0].ID != 13 || d.Matches[1].ID != 11 || d.Matches[2].ID != 12 {
		t.Fatalf("matches = %+v", d.Matches)
	}
	want := []OnboardingStep{{"profile", false, false, nil}, {"logo", false, false, nil}, {"roster", false, false, nil},
		{"rules", false, true, nil}, {"discord", false, true, nil}}
	for i, st := range d.Onboarding {
		if st != want[i] {
			t.Fatalf("onboarding[%d] = %+v, want %+v", i, st, want[i])
		}
	}

	if err := s.SetOnboardingStep(ctx, 1, "logo", true, nil, t0); !errors.Is(err, ErrNotManualStep) {
		t.Fatalf("computed step: %v", err)
	}
	if err := s.SetOnboardingStep(ctx, 1, "rules", true, nil, t0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (2, 6, 1, 'player')")
	if err := s.UpdateTeamProfile(ctx, 1, ptr("https://discord.example/crows"), ptr("2024"), TeamLinks{}, nil); err != nil {
		t.Fatal(err)
	}
	path := "uploads/teams/abc.png"
	if err := s.SetManagedTeamLogo(ctx, 1, &path, nil); err != nil {
		t.Fatal(err)
	}
	d, _ = s.ManagerDashboard(ctx, 1)
	for _, st := range d.Onboarding {
		wantDone := st.Step != "discord"
		if st.Done != wantDone || (st.Step == "rules") != (st.DoneAt != nil) {
			t.Fatalf("after ticking: %+v", d.Onboarding)
		}
	}
	if *d.Team.Founded != "2024" || *d.Team.Discord != "https://discord.example/crows" {
		t.Fatalf("profile = %+v", d.Team.TeamSettings)
	}
	var edited bool
	if err := s.db.QueryRow("SELECT edited_at IS NOT NULL FROM teams WHERE id = 1").Scan(&edited); err != nil || !edited {
		t.Fatalf("edited_at not set: %v", err)
	}
	var actions string
	if err := s.db.QueryRow(`SELECT group_concat(action || ' ' || coalesce(detail, ''), '; ') FROM audit_log WHERE action LIKE 'manager.%'`).Scan(&actions); err != nil ||
		actions != `manager.onboarding {"done":true,"step":"rules"}; `+
			`manager.profile {"from":{"founded":"–"},"to":{"founded":"2024"}}; manager.logo ` {
		t.Fatalf("audit = %s %v", actions, err)
	}
	if v1, _ := s.DataVersion(ctx); v1 != v0+2 {
		t.Fatalf("data_version %d -> %d, want only the profile and logo to bump it", v0, v1)
	}

	if err := s.SetOnboardingStep(ctx, 1, "rules", false, nil, t0); err != nil {
		t.Fatal(err)
	}
	if d, _ = s.ManagerDashboard(ctx, 1); d.Onboarding[3].Done {
		t.Fatal("rules still ticked")
	}

	empty, err := s.ManagerDashboard(ctx, 3)
	if err != nil || empty.Division != nil || len(empty.Roster) != 0 || len(empty.Matches) != 0 {
		t.Fatalf("team without entry = %+v %v", empty, err)
	}
	if _, err := s.ManagerDashboard(ctx, 99); !errors.Is(err, ErrNoTeam) {
		t.Fatalf("no team: %v", err)
	}
}

func TestRemovingThePendingManagersLastTeamDropsTheInvite(t *testing.T) {
	s := managerLeague(t)
	ctx := context.Background()
	_, token, err := s.AddManager(ctx, 1, "neu@example.org", nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	m, token, err := s.AddManager(ctx, 2, "neu@example.org", nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveManager(ctx, 1, m.AccountID, nil); err != nil {
		t.Fatal(err)
	}
	if acc, err := s.TokenAccount(ctx, TokenInvite, token, t0); err != nil || !acc.HasRole("manager") {
		t.Fatalf("still managing bears: %+v %v", acc, err)
	}
	if err := s.RemoveManager(ctx, 2, m.AccountID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TokenAccount(ctx, TokenInvite, token, t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("invite survived: %v", err)
	}
	if acc, _ := s.AccountByID(ctx, m.AccountID); len(acc.Roles) != 0 {
		t.Fatalf("roles = %v", acc.Roles)
	}
	var actions string
	if err := s.db.QueryRow(`SELECT group_concat(action, ' ') FROM (SELECT action FROM audit_log ORDER BY id DESC LIMIT 3)`).Scan(&actions); err != nil ||
		actions != "account.invite_revoke account.roles manager.remove" {
		t.Fatalf("audit = %s %v", actions, err)
	}

	// Another role still needs the invite; an active account keeps everything.
	if _, err := s.Invite(ctx, "judge@example.org", []string{"judge"}, nil, t0); err != nil {
		t.Fatal(err)
	}
	j, token, err := s.AddManager(ctx, 1, "judge@example.org", nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveManager(ctx, 1, j.AccountID, nil); err != nil {
		t.Fatal(err)
	}
	if acc, err := s.TokenAccount(ctx, TokenInvite, token, t0); err != nil || acc.HasRole("manager") || !acc.HasRole("judge") {
		t.Fatalf("judge invite = %+v %v", acc, err)
	}
	active, _ := signUp(t, s, "active@example.org", "manager")
	if _, _, err := s.AddManager(ctx, 1, active.Email, nil, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveManager(ctx, 1, active.ID, nil); err != nil {
		t.Fatal(err)
	}
	if acc, _ := s.AccountByID(ctx, active.ID); !acc.HasRole("manager") {
		t.Fatal("active account lost its role")
	}
}

func TestAddManagerRegrantsALostRole(t *testing.T) {
	s := managerLeague(t)
	ctx := context.Background()
	acc, _ := signUp(t, s, "m@example.org", "manager", "judge")
	if _, _, err := s.AddManager(ctx, 1, acc.Email, nil, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoles(ctx, acc.ID, []string{"judge"}, nil); err != nil {
		t.Fatal(err)
	}
	m, token, err := s.AddManager(ctx, 1, acc.Email, nil, t0)
	if err != nil || token != "" || m.AccountID != acc.ID {
		t.Fatalf("re-add = %+v %q %v", m, token, err)
	}
	if a, _ := s.AccountByID(ctx, acc.ID); !a.HasRole("manager") {
		t.Fatalf("roles = %v", a.Roles)
	}
	var action, detail string
	if err := s.db.QueryRow("SELECT action, detail FROM audit_log ORDER BY id DESC LIMIT 1").Scan(&action, &detail); err != nil ||
		action != "account.roles" || detail != `{"from":["judge"],"to":["judge","manager"]}` {
		t.Fatalf("audit = %s %s %v", action, detail, err)
	}
	if _, _, err := s.AddManager(ctx, 1, acc.Email, nil, t0); !errors.Is(err, ErrAlreadyManager) {
		t.Fatalf("again: %v", err)
	}
}
