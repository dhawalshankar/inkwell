package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// warningSeason sets up an admin and a season whose Division 1 has Alpha on
// top (it beat Beta 4:2) and Beta second (it beat Gamma 4:2). Kim plays for
// Alpha, Sam for Beta.
func warningSeason(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	exec(t, s, `INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 3', 1), (2, 'Saison 2', 0);
		INSERT INTO teams (id, slug, name) VALUES (1, 'alpha', 'Alpha'), (2, 'beta', 'Beta'), (3, 'gamma', 'Gamma');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'sam', 'Sam');
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (1, 1, 1), (1, 2, 2);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1), (2, 1, 2);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, published, has_result, score_a, score_b) VALUES
			(1, 1, 1, 1, 2, 1, 1, 4, 2), (2, 1, 2, 2, 3, 1, 1, 4, 2);`)
	return a, []string{"Cookie", cookie + "=" + session}
}

func TestAdminWarningsOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/warnings"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/warnings", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/point-deductions", `{"season":1,"team":1,"points":1}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func categoryNamed(t *testing.T, list adminWarningsResponse, name string) warningCategoryJSON {
	t.Helper()
	for _, c := range list.Categories {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no category %q in %+v", name, list.Categories)
	return warningCategoryJSON{}
}

func TestAdminWarningWithDeductionMovesTheTable(t *testing.T) {
	a, c := warningSeason(t)
	list := decode[adminWarningsResponse](t, get(t, a, "/api/admin/warnings", c...).Body.Bytes())
	if list.Season == nil || list.Season.ID != 1 || len(list.Teams) != 3 || len(list.Teams[0].Players) != 1 ||
		len(list.Matches) != 2 || len(list.Warnings) != 0 || len(list.Deductions) != 0 {
		t.Fatalf("empty list = %+v", list)
	}
	deduct := categoryNamed(t, list, "Punktabzug")
	if deduct.Penalty != "point_deduction" || deduct.Points == nil {
		t.Fatalf("deduction category = %+v", deduct)
	}

	// Kim's warning in match 1 costs Alpha four points: 3 - 4 = -1, below Gamma.
	body := fmt.Sprintf(`{"season":1,"team":1,"player":1,"match":1,"category":%d,"note":"  zu spät  ","deduction":{"points":4,"reason":"wiederholt"}}`, deduct.ID)
	rec := post(t, a, "/api/admin/warnings", body, c...)
	wantStatus(t, rec, http.StatusOK, "")
	w := decode[warningJSON](t, rec.Body.Bytes())
	if w.Player == nil || w.Player.Name != "Kim" || w.Note != "zu spät" || w.Deduction == nil || w.Deduction.Points != 4 ||
		w.IssuedBy == nil || !w.Deletable || w.Match == nil || *w.Match != 1 {
		t.Fatalf("created = %+v", w)
	}
	table := getJSON[tableResponse](t, a, "/api/table/1")
	if got := table.Rows[2]; got.Slug != "alpha" || got.Points != -1 || got.PointDeduction != 4 || got.Rank != 3 {
		t.Fatalf("alpha = %+v", got)
	}
	if got := table.Rows[0]; got.Slug != "beta" || got.PointDeduction != 0 {
		t.Fatalf("top = %+v", got)
	}

	// The log names the player and the deduction; the entries are linked to Kim.
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "deduction.create" || *e.Target != "Alpha, Saison 3" {
		t.Fatalf("audit = %s %v", e.Action, *e.Target)
	}
	if e := audit.Entries[1]; e.Action != "warning.create" || *e.Target != "Kim (Alpha), Saison 3" || !strings.Contains(string(e.Detail), `"match":"Spieltag 1: Alpha – Beta"`) {
		t.Fatalf("audit = %s %v %s", e.Action, *e.Target, e.Detail)
	}
	if n := sqlString(t, a.store, "SELECT count(*) FROM audit_log WHERE player_id = 1"); n != "2" {
		t.Errorf("entries about Kim = %s", n)
	}

	// Revoking with the deduction gives Alpha its points back.
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/warnings/%d/revoke", w.ID), `{"withDeduction":true}`, c...), http.StatusOK, "")
	if got := getJSON[tableResponse](t, a, "/api/table/1").Rows[0]; got.Slug != "alpha" || got.Points != 3 {
		t.Fatalf("after revoke: top = %+v", got)
	}
	list = decode[adminWarningsResponse](t, get(t, a, "/api/admin/warnings", c...).Body.Bytes())
	if len(list.Warnings) != 1 || list.Warnings[0].RevokedAt == nil || list.Warnings[0].Deduction != nil || len(list.Deductions) != 0 {
		t.Fatalf("after revoke = %+v", list)
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/warnings/%d/restore", w.ID), `{}`, c...), http.StatusOK, "")
}

func TestAdminWarningRules(t *testing.T) {
	a, c := warningSeason(t)
	list := decode[adminWarningsResponse](t, get(t, a, "/api/admin/warnings", c...).Body.Bytes())
	late := categoryNamed(t, list, "Verspätung")

	for _, tc := range []struct {
		body, field string
		status      int
	}{
		{`{"season":1,"team":1,"player":2,"category":%d}`, "player", http.StatusBadRequest},
		{`{"season":1,"team":3,"match":1,"category":%d}`, "match", http.StatusBadRequest},
		{`{"season":1,"team":9,"category":%d}`, "team", http.StatusBadRequest},
		{`{"season":1,"team":1,"category":%d,"deduction":{"points":2}}`, "", http.StatusBadRequest},
		{`{"season":1,"team":1,"category":%d,"note":"` + strings.Repeat("x", 1001) + `"}`, "note", http.StatusBadRequest},
		{`{"season":9,"team":1,"category":%d}`, "", http.StatusNotFound},
	} {
		rec := post(t, a, "/api/admin/warnings", fmt.Sprintf(tc.body, late.ID), c...)
		if rec.Code != tc.status || (tc.field != "" && !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`)) {
			t.Errorf("%s = %d %s", tc.body, rec.Code, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/admin/warnings", `{"season":1,"team":1,"category":999}`, c...), http.StatusBadRequest, "bad_request")

	rec := post(t, a, "/api/admin/warnings", fmt.Sprintf(`{"season":1,"team":2,"category":%d}`, late.ID), c...)
	wantStatus(t, rec, http.StatusOK, "")
	w := decode[warningJSON](t, rec.Body.Bytes())

	// Edit: a player and a note; the log keeps only what changed.
	rec = post(t, a, fmt.Sprintf("/api/admin/warnings/%d", w.ID), fmt.Sprintf(`{"team":2,"player":2,"category":%d,"note":"Tisch 2"}`, late.ID), c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[warningJSON](t, rec.Body.Bytes()); got.Player == nil || got.Player.Name != "Sam" {
		t.Fatalf("edited = %+v", got)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "warning.update" || string(e.Detail) != `{"from":{"note":"","player":"–"},"to":{"note":"Tisch 2","player":"Sam"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// Deleting is for mistakes: a day later only revoking is left.
	a.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if got := decode[adminWarningsResponse](t, get(t, a, "/api/admin/warnings", c...).Body.Bytes()); got.Warnings[0].Deletable {
		t.Error("an old warning is deletable")
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/warnings/%d/delete", w.ID), `{}`, c...), http.StatusConflict, "conflict")
	a.now = time.Now
	if rec := post(t, a, fmt.Sprintf("/api/admin/warnings/%d/delete", w.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/warnings/%d/delete", w.ID), `{}`, c...), http.StatusNotFound, "not_found")
}

func TestAdminWarningCategories(t *testing.T) {
	a, c := warningSeason(t)
	for _, body := range []string{
		`{"name":"","penalty":"warning","active":true}`,
		`{"name":"X","penalty":"pranger","active":true}`,
		`{"name":"X","penalty":"point_deduction","active":true}`,
		`{"name":"X","penalty":"warning","points":2,"active":true}`,
		`{"name":"Verspätung","penalty":"warning","active":true}`,
	} {
		rec := post(t, a, "/api/admin/warning-categories", body, c...)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict {
			t.Errorf("%s = %d %s", body, rec.Code, rec.Body)
		}
	}
	rec := post(t, a, "/api/admin/warning-categories", `{"name":"Lärm","description":"Zu laut im Voice","penalty":"warning","sortOrder":5,"active":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	cat := decode[warningCategoryJSON](t, rec.Body.Bytes())
	if cat.Uses != 0 || !cat.Active || cat.Points != nil {
		t.Fatalf("created = %+v", cat)
	}
	wantStatus(t, post(t, a, "/api/admin/warnings", fmt.Sprintf(`{"season":1,"team":1,"category":%d}`, cat.ID), c...), http.StatusOK, "")

	// In use: it can't go, but it can be switched off.
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/warning-categories/%d/delete", cat.ID), `{}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, fmt.Sprintf("/api/admin/warning-categories/%d", cat.ID), `{"name":"Lärm","description":"Zu laut im Voice","penalty":"warning","sortOrder":5,"active":false}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[warningCategoryJSON](t, rec.Body.Bytes()); got.Active || got.Uses != 1 {
		t.Fatalf("deactivated = %+v", got)
	}
	rec = post(t, a, "/api/admin/warnings", fmt.Sprintf(`{"season":1,"team":1,"category":%d}`, cat.ID), c...)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"field":"category"`) {
		t.Fatalf("inactive category = %d %s", rec.Code, rec.Body)
	}

	rec = post(t, a, "/api/admin/warning-categories", `{"name":"Leer","penalty":"point_deduction","points":2,"active":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	unused := decode[warningCategoryJSON](t, rec.Body.Bytes())
	if rec := post(t, a, fmt.Sprintf("/api/admin/warning-categories/%d/delete", unused.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
}

func TestDemoDeductionShowsInTheTable(t *testing.T) {
	a := seededAPI(t)
	for _, r := range getJSON[tableResponse](t, a, "/api/table/1").Rows {
		if want := map[string]int{"glimmer-gang": 1}[r.Slug]; r.PointDeduction != want {
			t.Errorf("%s: pointDeduction %d, want %d", r.Slug, r.PointDeduction, want)
		}
	}
}

func TestAdminPointDeductions(t *testing.T) {
	a, c := warningSeason(t)
	for _, body := range []string{`{"season":1,"team":1,"points":0}`, `{"season":1,"team":1,"points":100}`, `{"season":1,"team":9,"points":1}`} {
		wantStatus(t, post(t, a, "/api/admin/point-deductions", body, c...), http.StatusBadRequest, "bad_request")
	}
	rec := post(t, a, "/api/admin/point-deductions", `{"season":1,"team":1,"points":1,"reason":"Formular zu spät"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[deductionJSON](t, rec.Body.Bytes())
	if d.Team.Name != "Alpha" || d.Points != 1 || d.Warning != nil {
		t.Fatalf("created = %+v", d)
	}
	rec = post(t, a, fmt.Sprintf("/api/admin/point-deductions/%d", d.ID), `{"team":1,"points":3,"reason":"Formular zu spät"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	// Alpha and Gamma are level on 0 points; Alpha's game difference keeps it ahead.
	if got := getJSON[tableResponse](t, a, "/api/table/1"); got.Rows[0].Slug != "beta" || got.Rows[1].Slug != "alpha" ||
		got.Rows[1].Points != 0 || got.Rows[1].PointDeduction != 3 {
		t.Fatalf("table = %+v", got.Rows)
	}
	if rec := post(t, a, fmt.Sprintf("/api/admin/point-deductions/%d/delete", d.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/point-deductions/%d/delete", d.ID), `{}`, c...), http.StatusNotFound, "not_found")
}
