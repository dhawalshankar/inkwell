package api

import (
	"net/http"
	"strings"
	"testing"
)

func qualiBo3sFixture(t *testing.T, a *API) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 1, 'dach2027')",
		"INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'bears', 'Bears')",
		"INSERT INTO players (id, slug, name) VALUES (11, 'p11', 'P11'), (21, 'p21', 'P21')",
		`INSERT INTO tournaments (id, season_id, slug, name, rounds_total, status, created_at)
			VALUES (7, 4, 'quali-s4', 'Qualifikation S4', 3, 'running', '2027-01-01T00:00:00Z')`,
		`INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES
			(71, 7, 1, 1, '2027-01-01T00:00:00Z'), (72, 7, 2, 2, '2027-01-01T00:00:00Z')`,
		`INSERT INTO t_roster (participant_id, player_id, added_at) VALUES
			(71, 11, '2027-01-01T00:00:00Z'), (72, 21, '2027-01-01T00:00:00Z')`,
		"INSERT INTO rounds (tournament_id, no, started_at) VALUES (7, 1, '2027-02-06T10:00:00Z')",
		`INSERT INTO t_pairings (id, tournament_id, round_no, table_no, a_participant, b_participant, games_a, games_b, status)
			VALUES (1, 7, 1, 1, 71, 72, 2, 0, 'confirmed')`,
	} {
		exec(t, a.store, q)
	}
}

func TestAdminQualiBo3s(t *testing.T) {
	a, s := newTestAPI(t)
	qualiBo3sFixture(t, a)
	admin, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	_, managerSession := loggedIn(t, s, "manager@example.org", "manager")
	const path = "/api/admin/quali/pairings/1/bo3s"
	entry := `{"tournamentId":7,"baseRevision":0,"tables":[{"table":1,"status":"completed","playerA":11,"playerB":21,"gamesA":2,"gamesB":1,"winner":"a"}]}`

	wantStatus(t, get(t, a, path, "Cookie", cookie+"="+managerSession), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, path, entry, "Cookie", cookie+"="+managerSession), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, path, entry), http.StatusUnauthorized, "")

	before := decode[qualiBo3sJSON](t, get(t, a, path, c...).Body.Bytes())
	if before.RatingSeasonID == nil || *before.RatingSeasonID != 4 || before.Current != 0 || before.B == nil || len(before.A.Roster) != 1 || before.Format != "dach2027" {
		t.Fatalf("before = %+v", before)
	}

	wantStatus(t, post(t, a, path, strings.Replace(entry, `"tournamentId":7`, `"tournamentId":8`, 1), c...), http.StatusConflict, "wrong_tournament")
	wantStatus(t, post(t, a, path, strings.Replace(entry, `"playerB":21`, `"playerB":11`, 1), c...), http.StatusBadRequest, "invalid_bo3s")
	wantStatus(t, post(t, a, "/api/admin/quali/pairings/9/bo3s", entry, c...), http.StatusNotFound, "not_found")

	rec := post(t, a, path, entry, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[qualiBo3sJSON](t, rec.Body.Bytes())
	if got.Current != 1 || got.Revision == nil || *got.Revision != 1 || !*got.Created ||
		*got.Revisions[0].EnteredBy != admin.ID || *got.Revisions[0].Tables[0].PlayerA != 11 {
		t.Fatalf("entered = %+v", got)
	}
	got = decode[qualiBo3sJSON](t, post(t, a, path, entry, c...).Body.Bytes())
	if got.Current != 1 || *got.Created {
		t.Fatalf("repeat = %+v", got)
	}

	correction := strings.Replace(strings.Replace(entry, `"gamesB":1`, `"gamesB":0`, 1), `"baseRevision":0`, `"baseRevision":1`, 1)
	wantStatus(t, post(t, a, path, correction, c...), http.StatusBadRequest, "bad_request")
	correction = strings.Replace(correction, `"tables"`, `"reason":"Tippfehler","tables"`, 1)
	wantStatus(t, post(t, a, path, strings.Replace(correction, `"baseRevision":1`, `"baseRevision":0`, 1), c...), http.StatusConflict, "stale")
	rec = post(t, a, path, correction, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[qualiBo3sJSON](t, rec.Body.Bytes()); got.Current != 2 || *got.Revisions[1].Reason != "Tippfehler" {
		t.Fatalf("corrected = %+v", got)
	}
	if entries, err := s.AuditLog(t.Context(), 1, 0); err != nil || len(entries) != 1 || entries[0].Action != "quali.bo3s" ||
		*entries[0].AccountID != admin.ID {
		t.Fatalf("audit %+v, %v", entries, err)
	}
}
