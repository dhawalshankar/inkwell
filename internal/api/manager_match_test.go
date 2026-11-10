package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestManagedMatch(t *testing.T) {
	a, s, c := managerLeague(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	a.mux.Handle("GET /api/test/team/{slug}/matches/{id}", a.authed("manager", func(w http.ResponseWriter, r *http.Request) error {
		teamID, m, err := a.managedMatch(r)
		if err != nil {
			return err
		}
		writeJSON(w, map[string]any{"team": teamID, "match": m.ID, "isA": m.IsA})
		return nil
	}))

	rec := get(t, a, "/api/test/team/crows/matches/10", c...)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"match":10`) || !strings.Contains(rec.Body.String(), `"isA":false`) {
		t.Fatalf("body = %s", rec.Body)
	}
	wantStatus(t, get(t, a, "/api/test/team/crows/matches/10", "Cookie", cookie+"="+admin), http.StatusOK, "")
	for _, path := range []string{"/api/test/team/bears/matches/10", "/api/test/team/crows/matches/99", "/api/test/team/crows/matches/x"} {
		rec := get(t, a, path, c...)
		wantStatus(t, rec, http.StatusNotFound, "not_found")
		if !strings.Contains(rec.Body.String(), "nicht gefunden.") {
			t.Fatalf("%s: %s", path, rec.Body)
		}
	}
	exec(t, a.store, `INSERT INTO teams (id, slug, name) VALUES (4, 'owls', 'Owls')`)
	wantStatus(t, get(t, a, "/api/test/team/owls/matches/10", "Cookie", cookie+"="+admin), http.StatusNotFound, "not_found")
}
