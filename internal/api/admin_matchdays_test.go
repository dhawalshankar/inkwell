package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"inkwell/internal/store"
)

// matchdaySeason sets up an admin and two seasons (1 current, 2 not) and
// returns the admin's cookie header.
func matchdaySeason(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	exec(t, s, `INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1), (2, 'Saison 2', '2025-09-01', 0);
		INSERT INTO sets (code, lorcast_id, name) VALUES ('10', 'set_10', 'Fabled'), ('D23', 'set_d23', 'Promo')`)
	return a, []string{"Cookie", cookie + "=" + session}
}

func TestAdminMatchdaysOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/matchdays"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/matchdays", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/matchdays/import", `{"season":1,"text":"1;2026-09-07;2026-09-20"}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func TestAdminMatchdaysCreateEditDelete(t *testing.T) {
	a, c := matchdaySeason(t)

	list := decode[adminMatchdaysResponse](t, get(t, a, "/api/admin/matchdays", c...).Body.Bytes())
	if list.Season == nil || list.Season.ID != 1 || len(list.Seasons) != 2 || len(list.Matchdays) != 0 ||
		fmt.Sprint(list.Sets) != "[{10 Fabled}]" {
		t.Fatalf("empty list = %+v", list)
	}

	rec := post(t, a, "/api/admin/matchdays", `{"season":1,"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-20","setNo":10}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	md1 := decode[adminMatchdayJSON](t, rec.Body.Bytes())
	rec = post(t, a, "/api/admin/matchdays", `{"season":1,"no":2,"dateFrom":"2026-09-21","dateTo":"2026-10-04","setNo":null}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	md2 := decode[adminMatchdayJSON](t, rec.Body.Bytes())
	if md2.No != 2 || md2.SetNo != nil || md2.Imported {
		t.Fatalf("created = %+v", md2)
	}

	// The public calendar has them at once.
	pub := getJSON[map[string]any](t, a, "/api/public/matches?season=1")
	if mds := pub["matchdays"].([]any); len(mds) != 2 {
		t.Fatalf("public matchdays = %v", mds)
	}

	// Taken numbers, overlaps and an order against the dates are refused.
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":1,"no":2,"dateFrom":"2026-10-05","dateTo":"2026-10-18"}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, "/api/admin/matchdays", `{"season":1,"no":3,"dateFrom":"2026-10-01","dateTo":"2026-10-18"}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Spieltag 2 und Spieltag 3 überschneiden sich") {
		t.Fatalf("overlap = %s", rec.Body)
	}
	rec = post(t, a, "/api/admin/matchdays", `{"season":1,"no":3,"dateFrom":"2026-08-01","dateTo":"2026-08-14"}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Spieltag 3 beginnt vor Spieltag 2") {
		t.Fatalf("order = %s", rec.Body)
	}
	// Another season's calendar is its own.
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":2,"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-20"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":9,"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-20"}`, c...), http.StatusNotFound, "not_found")

	// Edit: the set and the end change; the audit keeps only that.
	rec = post(t, a, fmt.Sprintf("/api/admin/matchdays/%d", md1.ID), `{"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-19","setNo":11}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminMatchdayJSON](t, rec.Body.Bytes()); got.DateTo != "2026-09-19" || *got.SetNo != 11 {
		t.Fatalf("edited = %+v", got)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "matchday.update" || *e.Target != "Saison 3, Spieltag 1" ||
		string(e.Detail) != `{"from":{"dateTo":"2026-09-20","setNo":"10"},"to":{"dateTo":"2026-09-19","setNo":"11"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	// Renumbering onto another matchday is refused; an edit can keep its own number.
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/matchdays/%d", md1.ID), `{"no":2,"dateFrom":"2026-09-07","dateTo":"2026-09-19"}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/matchdays/999", `{"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-19"}`, c...), http.StatusNotFound, "not_found")

	// A matchday with a match stays; an empty one goes.
	exec(t, a.store, fmt.Sprintf(`INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO matches (season_id, matchday_id, stage, team_a, team_b) VALUES (1, %d, 'regular', 1, 2)`, md1.ID))
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/matchdays/%d/delete", md1.ID), `{}`, c...), http.StatusConflict, "conflict")
	if rec := post(t, a, fmt.Sprintf("/api/admin/matchdays/%d/delete", md2.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	list = decode[adminMatchdaysResponse](t, get(t, a, "/api/admin/matchdays?season=1", c...).Body.Bytes())
	if len(list.Matchdays) != 1 || list.Matchdays[0].Matches != 1 {
		t.Fatalf("after delete = %+v", list.Matchdays)
	}
	wantStatus(t, get(t, a, "/api/admin/matchdays?season=9", c...), http.StatusNotFound, "not_found")
}

func TestAdminMatchdayValidation(t *testing.T) {
	a, c := matchdaySeason(t)
	const ok = `{"season":1,"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-20","setNo":10}`
	for _, tc := range []struct{ from, to string }{
		{`"no":1,`, ``},
		{`"no":1`, `"no":0`},
		{`"no":1`, `"no":100`},
		{`"2026-09-07"`, `"7.9.2026"`},
		{`"2026-09-20"`, `"2026-09-01"`},
		{`"2026-09-20"`, `"2026-12-31"`},
		{`"setNo":10`, `"setNo":0`},
	} {
		body := strings.Replace(ok, tc.from, tc.to, 1)
		wantStatus(t, post(t, a, "/api/admin/matchdays", body, c...), http.StatusBadRequest, "bad_request")
	}
}

// fakeCalendar is the original's calendar for the import tests: seasons 2 and
// 3, the newest with an end before its start in matchday 9 when broken.
func fakeCalendar(calls *[]int, broken bool) CalendarFetcher {
	set := func(n int) *int { return &n }
	return func(_ context.Context, season int) (*OriginalCalendar, error) {
		*calls = append(*calls, season)
		if season == 0 {
			season = 3
		}
		c := &OriginalCalendar{Season: season, Seasons: []int{2, 3}}
		switch season {
		case 2:
			c.Matchdays = []store.MatchdaySettings{{No: 1, DateFrom: "2025-09-08", DateTo: "2025-09-21", SetNo: set(8)}}
		case 3:
			c.Matchdays = []store.MatchdaySettings{
				{No: 1, DateFrom: "2026-09-07", DateTo: "2026-09-20", SetNo: set(10)},
				{No: 2, DateFrom: "2026-09-21", DateTo: "2026-10-03"},
				{No: 3, DateFrom: "2026-10-05", DateTo: "2026-10-18", SetNo: set(11)},
			}
			if broken {
				c.Matchdays = append(c.Matchdays, store.MatchdaySettings{No: 9, DateFrom: "2026-12-20", DateTo: "2026-12-01"})
			}
		}
		return c, nil
	}
}

func TestAdminMatchdayImport(t *testing.T) {
	a, c := matchdaySeason(t)
	body := func(season int64, original *int, dry bool) string {
		b, _ := json.Marshal(importRequest{Season: season, Original: original, DryRun: dry})
		return string(b)
	}
	wantStatus(t, post(t, a, "/api/admin/matchdays/import", body(1, nil, true), c...), http.StatusServiceUnavailable, "unavailable")

	var calls []int
	a.WithOriginalCalendar(fakeCalendar(&calls, false))
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":1,"no":1,"dateFrom":"2026-09-07","dateTo":"2026-09-20","setNo":10}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":1,"no":2,"dateFrom":"2026-09-21","dateTo":"2026-10-04","setNo":10}`, c...), http.StatusOK, "")

	// "Saison 3" reads the original's Saison 3. The preview writes nothing; the
	// original names no set for matchday 2, so it keeps its own.
	rec := post(t, a, "/api/admin/matchdays/import", body(1, nil, true), c...)
	wantStatus(t, rec, http.StatusOK, "")
	preview := decode[importResponse](t, rec.Body.Bytes())
	var actions []string
	for _, ch := range preview.Changes {
		actions = append(actions, fmt.Sprintf("%d:%s", ch.No, ch.Action))
	}
	if preview.Applied || preview.Original != 3 || fmt.Sprint(preview.Originals) != "[2 3]" || fmt.Sprint(calls) != "[3]" ||
		strings.Join(actions, " ") != "1:same 2:update 3:create" ||
		preview.Changes[1].From.DateTo != "2026-10-04" || *preview.Changes[1].To.SetNo != 10 {
		t.Fatalf("preview = %+v (calls %v)", preview, calls)
	}
	if list := decode[adminMatchdaysResponse](t, get(t, a, "/api/admin/matchdays", c...).Body.Bytes()); len(list.Matchdays) != 2 {
		t.Fatalf("preview wrote: %+v", list.Matchdays)
	}

	rec = post(t, a, "/api/admin/matchdays/import", body(1, nil, false), c...)
	wantStatus(t, rec, http.StatusOK, "")
	if !decode[importResponse](t, rec.Body.Bytes()).Applied {
		t.Fatal("not applied")
	}
	list := decode[adminMatchdaysResponse](t, get(t, a, "/api/admin/matchdays", c...).Body.Bytes())
	if len(list.Matchdays) != 3 || list.Matchdays[1].DateTo != "2026-10-03" || *list.Matchdays[2].SetNo != 11 || list.Matchdays[2].Imported {
		t.Fatalf("after import = %+v", list.Matchdays)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "matchday.import" || *e.Target != "Saison 3" || string(e.Detail) != `{"created":1,"original":3,"updated":1}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// A season the importer wrote reads its own original season, and what the
	// calendar import creates there is linked for the next import run.
	exec(t, a.store, `UPDATE seasons SET source_id = 'season:2' WHERE id = 2`)
	rec = post(t, a, "/api/admin/matchdays/import", body(2, nil, false), c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[importResponse](t, rec.Body.Bytes()); got.Original != 2 || len(got.Changes) != 1 {
		t.Fatalf("season 2 import = %+v", got)
	}
	list = decode[adminMatchdaysResponse](t, get(t, a, "/api/admin/matchdays?season=2", c...).Body.Bytes())
	if len(list.Matchdays) != 1 || !list.Matchdays[0].Imported {
		t.Fatalf("season 2 = %+v", list.Matchdays)
	}

	// A season the original's calendar lacks: nothing to do, and the seasons to pick from.
	nine := 9
	rec = post(t, a, "/api/admin/matchdays/import", body(1, &nine, true), c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[importResponse](t, rec.Body.Bytes()); got.Original != 9 || len(got.Changes) != 0 || fmt.Sprint(got.Originals) != "[2 3]" {
		t.Fatalf("season 9 = %+v", got)
	}
	wantStatus(t, post(t, a, "/api/admin/matchdays/import", body(99, nil, true), c...), http.StatusNotFound, "not_found")

	// A broken entry names its matchday; a clash with a matchday the calendar
	// leaves out counts too; an unreachable original is a 502.
	a.WithOriginalCalendar(fakeCalendar(&calls, true))
	rec = post(t, a, "/api/admin/matchdays/import", body(1, nil, true), c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), "Spieltag 9 im Kalender der alten Seite") {
		t.Errorf("broken = %s", rec.Body)
	}
	a.WithOriginalCalendar(fakeCalendar(&calls, false))
	wantStatus(t, post(t, a, "/api/admin/matchdays", `{"season":1,"no":4,"dateFrom":"2026-10-19","dateTo":"2026-11-01"}`, c...), http.StatusOK, "")
	exec(t, a.store, `UPDATE matchdays SET date_from = '2026-10-10' WHERE season_id = 1 AND no = 4`)
	rec = post(t, a, "/api/admin/matchdays/import", body(1, nil, true), c...)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Spieltag 3 und Spieltag 4 überschneiden sich") {
		t.Errorf("clash = %d %s", rec.Code, rec.Body)
	}
	a.WithOriginalCalendar(func(context.Context, int) (*OriginalCalendar, error) { return nil, errors.New("timeout") })
	wantStatus(t, post(t, a, "/api/admin/matchdays/import", body(1, nil, true), c...), http.StatusBadGateway, "bad_gateway")
}
