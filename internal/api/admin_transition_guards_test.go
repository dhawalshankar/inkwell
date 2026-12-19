package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAdminTransitionGuardsTeamsAndEntries(t *testing.T) {
	a, s := newTestAPI(t)
	transitionSeasons(t, s)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}

	rec := post(t, a, "/api/admin/transition", `{"from":3,"to":4}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	path := fmt.Sprintf("/api/admin/transition/%d", decode[adminTransitionJSON](t, rec.Body.Bytes()).ID)
	wantStatus(t, post(t, a, path+"/qualifier", `{"teams":["q1","q2","q3","q4","q5"],"finalize":true}`, c...), http.StatusOK, "")

	// q1 plays no season but is ranked in the qualifier.
	rec = post(t, a, "/api/admin/teams/21/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Saisonübergang") {
		t.Errorf("delete ranked team: %s", rec.Body)
	}
	win := `{"tablesUpper":4,"tablesLower":0,"gamesUpper":8,"gamesLower":0}`
	wantStatus(t, post(t, a, path+"/ties/division1_division2", win, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path+"/ties/division2_qualifier", win, c...), http.StatusOK, "")

	// Before publication the target season stays editable; the entry shows as a conflict.
	wantStatus(t, post(t, a, "/api/admin/teams/26/seasons/4", `{"division":2,"qualifier":false}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path+"/publish", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/teams/26/seasons/4/delete", `{}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path+"/publish", `{}`, c...), http.StatusOK, "")

	for _, req := range []struct{ path, body string }{
		{"/api/admin/teams/26/seasons/4", `{"division":2,"qualifier":false}`},
		{"/api/admin/teams/1/seasons/4", `{"division":2,"qualifier":false}`},
		{"/api/admin/teams/1/seasons/4/delete", `{}`},
		{"/api/admin/playoffs/outcome", `{"season":3,"to":4}`},
	} {
		rec := post(t, a, req.path, req.body, c...)
		wantStatus(t, rec, http.StatusConflict, "conflict")
		if !strings.Contains(rec.Body.String(), "veröffentlichten Saisonübergang") {
			t.Errorf("%s: %s", req.path, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/admin/teams/21/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/teams/3/seasons/3", `{"division":1,"qualifier":false}`, c...), http.StatusOK, "")
}
