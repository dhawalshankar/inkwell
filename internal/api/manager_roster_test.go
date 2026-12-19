package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

func rosterAPI(t *testing.T) (*API, *store.Store, []string, *store.Account) {
	t.Helper()
	a, s := newTestAPI(t)
	a.WithDataDir(t.TempDir())
	a.now = func() time.Time { return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC) }
	exec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (2, 1, 2), (2, 2, 2);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (1, 2, 1, '2026-09-14', '2026-09-27');
		INSERT INTO players (id, slug, name, nickname, discord) VALUES
			(1, 'ann', 'Ann', NULL, 'ann.k'), (2, 'bo', 'Bo', NULL, NULL), (3, 'di', 'Di', NULL, NULL), (4, 'eve', 'Eve', 'Evi', 'eve#1');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(1, 4, 1, 'player'), (2, 1, 1, 'captain'), (2, 2, 1, 'player'), (2, 3, 2, 'player');`)
	acc, session := loggedIn(t, s, "m@example.org", "manager")
	if _, _, err := s.AddManager(context.Background(), 1, acc.Email, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	return a, s, []string{"Cookie", cookie + "=" + session}, acc
}

func TestManagerRosterAuthorization(t *testing.T) {
	a, s, c, _ := rosterAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	_, admin := loggedIn(t, s, "admin@example.org", "admin")

	wantStatus(t, get(t, a, "/api/manager/team/crows/roster"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/manager/team/crows/roster", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, a, "/api/manager/team/crows/roster", c...), http.StatusOK, "")
	wantStatus(t, get(t, a, "/api/manager/team/crows/roster", "Cookie", cookie+"="+admin), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/2", `{"name":"Bo","role":"sub"}`, "Cookie", cookie+"="+admin), http.StatusOK, "")

	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/manager/team/bears/roster", ""},
		{"GET", "/api/manager/team/bears/roster/candidates?q=ev", ""},
		{"POST", "/api/manager/team/bears/roster/players", `{"name":"Neu","role":"player"}`},
		{"POST", "/api/manager/team/bears/roster/add", `{"player":4,"role":"player"}`},
		{"POST", "/api/manager/team/bears/roster/3", `{"name":"Dee","role":"player"}`},
		{"POST", "/api/manager/team/bears/roster/3/remove", `{}`},
		{"POST", "/api/manager/team/bears/roster/3/photo/delete", `{}`},
		// Another team's player is answered like no player.
		{"POST", "/api/manager/team/crows/roster/3", `{"name":"Dee","role":"player"}`},
		{"POST", "/api/manager/team/crows/roster/3/remove", `{}`},
	} {
		if req.method == "GET" {
			wantStatus(t, get(t, a, req.path, c...), http.StatusNotFound, "not_found")
		} else {
			wantStatus(t, post(t, a, req.path, req.body, c...), http.StatusNotFound, "not_found")
		}
	}
	wantStatus(t, postImage(t, a, "/api/manager/team/bears/roster/3/photo", "image/png", pngBytes(t, 8, 8), c...), http.StatusNotFound, "not_found")
	if p, _ := s.PlayerAdmin(context.Background(), 3, 2); p.Name != "Di" || p.Roster == nil {
		t.Fatalf("di changed: %+v", p)
	}
}

func TestManagerRosterEdits(t *testing.T) {
	a, s, c, acc := rosterAPI(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	ac := []string{"Cookie", cookie + "=" + admin}

	got := decode[managerRosterResponse](t, get(t, a, "/api/manager/team/crows/roster", c...).Body.Bytes())
	if got.Season == nil || got.Season.Name != "Saison 2" || got.Locked || got.LockedSince != nil || got.Min != 5 || got.Max != 8 ||
		len(got.Players) != 2 || got.Players[0].Slug != "ann" || got.Players[0].Role != "captain" || deref(got.Players[0].Discord) != "ann.k" ||
		!got.Players[0].CanRemove || got.Players[0].PhotoURL != nil {
		t.Fatalf("roster = %+v", got)
	}

	cands := decode[[]rosterCandidateJSON](t, get(t, a, "/api/manager/team/crows/roster/candidates?q=EVI", c...).Body.Bytes())
	if len(cands) != 1 || cands[0].Slug != "eve" || cands[0].LastTeam == nil || cands[0].LastTeam.Slug != "crows" {
		t.Fatalf("candidates = %+v", cands)
	}
	if rec := get(t, a, "/api/manager/team/crows/roster/candidates?q=e", c...); rec.Body.String() != "[]\n" || strings.Contains(rec.Body.String(), "eve#1") {
		t.Fatalf("short query = %s", rec.Body)
	}

	rec := post(t, a, "/api/manager/team/crows/roster/players", `{"name":" Jörg Müller ","nickname":"","discord":"joerg","role":"sub"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[managerRosterResponse](t, rec.Body.Bytes())
	if len(got.Players) != 3 || got.Players[2].Slug != "joerg-mueller" || got.Players[2].Name != "Jörg Müller" || got.Players[2].Nickname != nil {
		t.Fatalf("after create = %+v", got.Players)
	}
	if e := lastAudit(t, a, ac); e.Action != "roster.create" || e.Actor == nil || e.Actor.ID != acc.ID {
		t.Fatalf("audit = %+v, want the manager", e)
	}

	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/add", `{"player":4,"role":"captain"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/add", `{"player":3,"role":"player"}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, "/api/manager/team/crows/roster/1", `{"name":"Ann K","nickname":"Annie","discord":"ann.k","role":"player"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[managerRosterResponse](t, rec.Body.Bytes())
	if got.Players[0].Slug != "eve" || got.Players[0].Role != "captain" {
		t.Fatalf("after edits = %+v", got.Players)
	}
	if p, _ := s.PlayerAdmin(context.Background(), 1, 2); p.Slug != "ann" || p.Name != "Ann K" || deref(p.Nickname) != "Annie" {
		t.Fatalf("ann = %+v", p)
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/2/remove", `{}`, c...), http.StatusOK, "")

	for body, field := range map[string]string{
		`{"name":"","role":"player"}`:                                                 "name",
		`{"name":"` + strings.Repeat("x", 61) + `","role":"player"}`:                  "name",
		`{"name":"Neu","role":"coach"}`:                                               "role",
		`{"name":"Neu","nickname":"` + strings.Repeat("x", 41) + `","role":"player"}`: "nickname",
		`{"name":"Neu","discord":"a b","role":"player"}`:                              "discord",
	} {
		rec := post(t, a, "/api/manager/team/crows/roster/players", body, c...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+field+`"`) {
			t.Errorf("%s: %s, want field %s", body, rec.Body, field)
		}
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/add", `{"role":"player"}`, c...), http.StatusBadRequest, "bad_request")
}

func TestManagerRosterLocked(t *testing.T) {
	a, _, c, _ := rosterAPI(t)
	a.now = func() time.Time { return time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC) }

	got := decode[managerRosterResponse](t, get(t, a, "/api/manager/team/crows/roster", c...).Body.Bytes())
	if !got.Locked || got.LockedSince == nil || *got.LockedSince != "2026-09-14" || got.Players[0].CanRemove {
		t.Fatalf("locked roster = %+v", got)
	}
	for path, body := range map[string]string{
		"/api/manager/team/crows/roster/players":  `{"name":"Neu","role":"player"}`,
		"/api/manager/team/crows/roster/add":      `{"player":4,"role":"player"}`,
		"/api/manager/team/crows/roster/2/remove": `{}`,
	} {
		rec := post(t, a, path, body, c...)
		wantStatus(t, rec, http.StatusConflict, "conflict")
		if !strings.Contains(rec.Body.String(), "§1.2") {
			t.Errorf("%s: %s", path, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/2", `{"name":"Bo","role":"sub"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/2", `{"name":"Bo","role":"captain"}`, c...), http.StatusOK, "")
	got = decode[managerRosterResponse](t, get(t, a, "/api/manager/team/crows/roster", c...).Body.Bytes())
	if !got.CaptainChangeUsed || got.Players[0].Slug != "bo" {
		t.Fatalf("after the captain change = %+v", got)
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/1", `{"name":"Ann","role":"captain"}`, c...), http.StatusConflict, "conflict")
}

func TestManagerRosterPhoto(t *testing.T) {
	a, _, c, _ := rosterAPI(t)
	rec := postImage(t, a, "/api/manager/team/crows/roster/2/photo", "image/png", pngBytes(t, 8, 8), c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[managerRosterResponse](t, rec.Body.Bytes())
	if got.Players[1].Slug != "bo" || got.Players[1].PhotoURL == nil || !strings.HasPrefix(*got.Players[1].PhotoURL, "/media/players/bo?v=") {
		t.Fatalf("players = %+v", got.Players)
	}
	if rec := get(t, a, "/media/players/bo", c...); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("photo for the manager = %d %s", rec.Code, rec.Header())
	}
	wantStatus(t, get(t, a, "/media/players/bo"), http.StatusNotFound, "")
	rec = post(t, a, "/api/manager/team/crows/roster/2/photo-consent", `{"consent":true,"over16":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[managerRosterResponse](t, rec.Body.Bytes()); !got.Players[1].PhotoConsent {
		t.Fatalf("consent not reported: %+v", got.Players)
	}
	if rec := get(t, a, "/media/players/bo"); rec.Code != http.StatusOK {
		t.Fatalf("public photo = %d %s", rec.Code, rec.Header())
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/2/photo/delete", `{}`, c...), http.StatusOK, "")
	if rec := get(t, a, "/media/players/bo"); rec.Code != http.StatusNotFound {
		t.Fatalf("removed photo = %d", rec.Code)
	}
}
