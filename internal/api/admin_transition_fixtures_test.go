package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAdminTransitionFixture(t *testing.T) {
	a, s := newTestAPI(t)
	transitionSeasons(t, s)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	tr := decode[adminTransitionJSON](t, post(t, a, "/api/admin/transition", `{"from":3,"to":4}`, c...).Body.Bytes())
	path := fmt.Sprintf("/api/admin/transition/%d", tr.ID)

	rec := post(t, a, path+"/ties/division1_division2/fixture", `{}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Quali-Platzierung") {
		t.Errorf("before the ranking: %s", rec.Body.String())
	}
	tr = decode[adminTransitionJSON](t, post(t, a, path+"/qualifier", `{"teams":["q1","q2","q3","q4","q5"],"finalize":true}`, c...).Body.Bytes())
	if !tr.Preview.Ties[0].CanCreateFixture || !tr.Preview.Ties[1].CanCreateFixture {
		t.Fatalf("ties = %+v", tr.Preview.Ties)
	}

	rec = post(t, a, path+"/ties/division1_division2/fixture", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	tr = decode[adminTransitionJSON](t, rec.Body.Bytes())
	tie := tr.Preview.Ties[0]
	if tie.CanCreateFixture || tie.Match == nil || tie.Match.ID == 0 || tie.Match.Format != "dach2027" || tie.Match.State != "open" {
		t.Fatalf("tie 1 = %+v, match %+v", tie, tie.Match)
	}
	if got := sqlString(t, s, fmt.Sprintf("SELECT season_id || ' ' || stage FROM matches WHERE id = %d", tie.Match.ID)); got != "4 div1_relegation" {
		t.Errorf("fixture = %s", got)
	}
	rec = post(t, a, path+"/ties/division1_division2/fixture", `{}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "schon ein Spiel") {
		t.Errorf("second fixture: %s", rec.Body.String())
	}
	wantStatus(t, post(t, a, path+"/ties/nope/fixture", `{}`, c...), http.StatusNotFound, "not_found")

	rec = post(t, a, path+"/ties/division2_qualifier/fixture", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	tr = decode[adminTransitionJSON](t, rec.Body.Bytes())
	if len(tr.Fixtures) != 2 || !tr.Fixtures[1].PairsTie || tr.Fixtures[1].Started || tr.Fixtures[1].TeamB.Slug != "q5" {
		t.Fatalf("fixtures = %+v", tr.Fixtures)
	}
	rec = post(t, a, path+"/qualifier/reopen", `{}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Quali-Relegation ist schon angesetzt") {
		t.Errorf("reopen: %s", rec.Body.String())
	}

	// Frozen anew with q6 in place of q5, the qualifier duel is left over.
	wantStatus(t, post(t, a, path+"/discard", `{}`, c...), http.StatusOK, "")
	tr = decode[adminTransitionJSON](t, post(t, a, "/api/admin/transition", `{"from":3,"to":4}`, c...).Body.Bytes())
	path = fmt.Sprintf("/api/admin/transition/%d", tr.ID)
	tr = decode[adminTransitionJSON](t, post(t, a, path+"/qualifier", `{"teams":["q1","q2","q3","q4","q6"],"finalize":true}`, c...).Body.Bytes())
	stray := tr.Preview.Ties[1]
	if stray.CanCreateFixture || stray.Match == nil || stray.Match.State != "teams" || len(tr.Fixtures) != 2 || tr.Fixtures[1].PairsTie {
		t.Fatalf("after refreezing: tie %+v, match %+v, fixtures %+v", stray, stray.Match, tr.Fixtures)
	}
	rec = post(t, a, path+"/ties/division2_qualifier", `{"tablesUpper":3,"tablesLower":1,"gamesUpper":6,"gamesLower":2}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "früheren Einfrieren") {
		t.Errorf("record beside the stray duel: %s", rec.Body.String())
	}
	rec = post(t, a, path+"/ties/division2_qualifier/fixture/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	tr = decode[adminTransitionJSON](t, rec.Body.Bytes())
	if len(tr.Fixtures) != 1 || tr.Preview.Ties[1].Match != nil || !tr.Preview.Ties[1].CanCreateFixture {
		t.Fatalf("after deleting: fixtures %+v, tie %+v", tr.Fixtures, tr.Preview.Ties[1])
	}
	rec = post(t, a, path+"/ties/division2_qualifier/fixture/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusNotFound, "not_found")
	if !strings.Contains(rec.Body.String(), "kein Relegationsduell") {
		t.Errorf("second delete: %s", rec.Body.String())
	}

	rec = post(t, a, "/api/admin/playoffs/relegation", `{"season":3,"kind":"div1"}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Saisonübergang") {
		t.Errorf("legacy relegation: %s", rec.Body.String())
	}
}
