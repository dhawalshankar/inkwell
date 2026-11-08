package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

// managerLeague sets up a current season with crows and bears (and ducks,
// which don't play it), a data directory, and a manager of crows; it returns
// the manager's cookie header.
func managerLeague(t *testing.T) (*API, *store.Store, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	a.WithDataDir(t.TempDir())
	exec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name, short, discord, founded) VALUES
			(1, 'crows', 'Soot Crows', 'SC', NULL, '2023'), (2, 'bears', 'Bramble Badgers', NULL, NULL, NULL),
			(3, 'ducks', 'Puddle Ducks', NULL, NULL, NULL);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 2), (1, 2, 2);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1), (2, 1, 2);
		INSERT INTO players (id, slug, name) VALUES (1, 'ann', 'Ann'), (2, 'bo', 'Bo');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (1, 1, 1, 'captain'), (1, 2, 1, 'player');
		INSERT INTO matches (id, season_id, stage, matchday_id, team_a, team_b, scheduled_at, published, has_result, score_a, score_b) VALUES
			(10, 1, 'regular', 2, 2, 1, '2026-09-20T18:00:00Z', 1, 1, 4, 2),
			(11, 1, 'regular', 1, 1, 2, '2026-09-10T18:00:00Z', 0, 1, 3, 3),
			(12, 1, 'final', NULL, 1, 2, NULL, 0, 0, NULL, NULL);`)
	acc, session := loggedIn(t, s, "m@example.org", "manager")
	if _, _, err := s.AddManager(context.Background(), 1, acc.Email, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	return a, s, []string{"Cookie", cookie + "=" + session}
}

func TestManagerAuthorization(t *testing.T) {
	a, s, c := managerLeague(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	_, admin := loggedIn(t, s, "admin@example.org", "admin")

	wantStatus(t, get(t, a, "/api/manager/teams"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/manager/teams", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, a, "/api/manager/team/crows", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")

	if teams := decode[[]managerTeamJSON](t, get(t, a, "/api/manager/teams", c...).Body.Bytes()); len(teams) != 1 || teams[0].Slug != "crows" {
		t.Fatalf("manager's teams = %+v", teams)
	}
	wantStatus(t, get(t, a, "/api/manager/team/crows", c...), http.StatusOK, "")
	for _, path := range []string{"/api/manager/team/bears", "/api/manager/team/nope"} {
		rec := get(t, a, path, c...)
		wantStatus(t, rec, http.StatusNotFound, "not_found")
		if !strings.Contains(rec.Body.String(), "Team nicht gefunden.") {
			t.Fatalf("%s: %s", path, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/manager/team/bears/profile", `{"discord":"","founded":""}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/manager/team/bears/onboarding/rules", `{"done":true}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/manager/team/bears/logo/delete", `{}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, postImage(t, a, "/api/manager/team/bears/logo", "image/png", pngBytes(t, 8, 8), c...), http.StatusNotFound, "not_found")

	ac := []string{"Cookie", cookie + "=" + admin}
	exec(t, s, "UPDATE teams SET active = 0 WHERE id = 3")
	if teams := decode[[]managerTeamJSON](t, get(t, a, "/api/manager/teams", ac...).Body.Bytes()); len(teams) != 2 ||
		teams[0].Slug != "bears" || teams[1].Slug != "crows" {
		t.Fatalf("admin's teams = %+v", teams)
	}
	wantStatus(t, get(t, a, "/api/manager/team/bears", ac...), http.StatusOK, "")
}

func TestManagerDashboard(t *testing.T) {
	a, _, c := managerLeague(t)
	rec := get(t, a, "/api/manager/team/crows", c...)
	wantStatus(t, rec, http.StatusOK, "")
	for _, key := range []string{`"logoUrl":null`, `"logoScale":1`, `"discord":""`, `"short":"SC"`, `"division":2`,
		`"season":{"id":1,"name":"Saison 2"}`, `"scoreFor":2`, `"scoreAgainst":4`, `"isA":false`, `"hasResult":true`,
		`"matchday":"Spieltag 2"`, `"doneAt":null`, `"manual":true`} {
		if !strings.Contains(rec.Body.String(), key) {
			t.Fatalf("missing %s in %s", key, rec.Body)
		}
	}
	d := decode[managerDashboardJSON](t, rec.Body.Bytes())
	if len(d.Roster) != 2 || d.Roster[0] != (managerRosterJSON{"ann", "Ann", "captain"}) {
		t.Fatalf("roster = %+v", d.Roster)
	}
	if len(d.Matches) != 3 || d.Matches[0].ID != 11 || d.Matches[1].ID != 10 || d.Matches[2].ID != 12 {
		t.Fatalf("matches = %+v", d.Matches)
	}
	if m := d.Matches[0]; m.ScoreFor != nil || m.Published || !m.HasResult || !m.IsA || m.Opponent.Slug != "bears" || m.Matchday == nil {
		t.Fatalf("unpublished match = %+v", m)
	}
	if m := d.Matches[2]; m.Stage != "final" || m.Matchday != nil || m.ScheduledAt != nil {
		t.Fatalf("final = %+v", m)
	}
	if len(d.Onboarding) != 5 || d.Onboarding[0].Step != "profile" || d.Onboarding[0].Done || d.Onboarding[4].Step != "discord" {
		t.Fatalf("onboarding = %+v", d.Onboarding)
	}
}

func TestManagerProfile(t *testing.T) {
	a, s, c := managerLeague(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	path := "/api/manager/team/crows/profile"
	rec := post(t, a, path, `{"discord":"http://discord.example/x","founded":"2023"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"discord"`) {
		t.Fatalf("no field: %s", rec.Body)
	}
	rec = post(t, a, path, `{"discord":"","founded":"`+strings.Repeat("x", maxFounded+1)+`"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"founded"`) {
		t.Fatalf("no field: %s", rec.Body)
	}

	rec = post(t, a, path, `{"discord":" https://discord.example/crows ","founded":"2023"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[managerDashboardJSON](t, rec.Body.Bytes())
	if d.Team.Discord != "https://discord.example/crows" || d.Team.Founded != "2023" || !d.Onboarding[0].Done {
		t.Fatalf("after profile = %+v %+v", d.Team, d.Onboarding[0])
	}
	edits, err := s.AdminEdits(context.Background())
	if err != nil || len(edits.Teams) != 1 || edits.Teams[0].Slug != "crows" {
		t.Fatalf("edited teams = %+v %v", edits.Teams, err)
	}
	if e := lastAudit(t, a, []string{"Cookie", cookie + "=" + admin}); e.Action != "manager.profile" ||
		string(e.Detail) != `{"from":{"discord":"–"},"to":{"discord":"https://discord.example/crows"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
}

func TestManagerOnboarding(t *testing.T) {
	a, _, c := managerLeague(t)
	rec := post(t, a, "/api/manager/team/crows/onboarding/rules", `{"done":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if d := decode[managerDashboardJSON](t, rec.Body.Bytes()); !d.Onboarding[3].Done || d.Onboarding[3].DoneAt == nil {
		t.Fatalf("rules = %+v", d.Onboarding[3])
	}
	rec = post(t, a, "/api/manager/team/crows/onboarding/rules", `{"done":false}`, c...)
	if d := decode[managerDashboardJSON](t, rec.Body.Bytes()); d.Onboarding[3].Done {
		t.Fatalf("rules = %+v", d.Onboarding[3])
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/onboarding/logo", `{"done":true}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/manager/team/crows/onboarding/nope", `{"done":true}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/manager/team/crows/onboarding/rules", `{}`, c...), http.StatusBadRequest, "bad_request")
}

func TestManagerLogo(t *testing.T) {
	a, s, c := managerLeague(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	ac := []string{"Cookie", cookie + "=" + admin}
	rec := postImage(t, a, "/api/manager/team/crows/logo", "image/png", pngBytes(t, 8, 8), c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[managerDashboardJSON](t, rec.Body.Bytes())
	if d.Team.LogoURL == nil || !strings.HasPrefix(*d.Team.LogoURL, "/media/teams/crows?v=") || !d.Onboarding[1].Done {
		t.Fatalf("after upload = %+v", d.Team)
	}
	if teams := decode[[]managerTeamJSON](t, get(t, a, "/api/manager/teams", c...).Body.Bytes()); teams[0].LogoURL == nil || *teams[0].LogoURL != *d.Team.LogoURL {
		t.Fatalf("teams = %+v", teams)
	}
	if e := lastAudit(t, a, ac); e.Action != "manager.logo" {
		t.Fatalf("audit = %s", e.Action)
	}
	rec = post(t, a, "/api/manager/team/crows/logo/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if d := decode[managerDashboardJSON](t, rec.Body.Bytes()); d.Team.LogoURL != nil {
		t.Fatalf("after delete = %+v", d.Team)
	}
	if e := lastAudit(t, a, ac); e.Action != "manager.logo_delete" {
		t.Fatalf("audit = %s", e.Action)
	}
}

func TestLinkNamesManagedTeams(t *testing.T) {
	a, s, _ := managerLeague(t)
	ctx := context.Background()
	_, token, err := s.AddManager(ctx, 2, "neu@example.org", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := post(t, a, "/api/auth/link", `{"kind":"invite","token":"`+token+`"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"teams":[{"slug":"bears","name":"Bramble Badgers"}]`) {
		t.Fatalf("link = %s", rec.Body)
	}
	plain, err := s.Invite(ctx, "plain@example.org", nil, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rec := post(t, a, "/api/auth/link", `{"kind":"invite","token":"`+plain+`"}`); !strings.Contains(rec.Body.String(), `"teams":[]`) {
		t.Fatalf("link = %s", rec.Body)
	}
}
