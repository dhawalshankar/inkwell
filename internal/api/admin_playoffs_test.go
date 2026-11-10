package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func playoffsAdmin(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := seeded(t)
	_, session := loggedIn(t, s, "playoffs@example.org", "admin")
	return a, []string{"Cookie", cookie + "=" + session}
}

func adminPlayoffsGet(t *testing.T, a *API, c []string, season int) adminPlayoffsResponse {
	t.Helper()
	rec := get(t, a, fmt.Sprintf("/api/admin/playoffs?season=%d", season), c...)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[adminPlayoffsResponse](t, rec.Body.Bytes())
}

func TestAdminPlayoffsOnlyForAdmins(t *testing.T) {
	a, s := seeded(t)
	_, judge := loggedIn(t, s, "playoffs-judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/playoffs"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/playoffs", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":2,"division":1}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func TestAdminPlayoffsFinishedSeason(t *testing.T) {
	a, c := playoffsAdmin(t)
	resp := adminPlayoffsGet(t, a, c, 1)
	if resp.Season == nil || resp.Season.ID != 1 || len(resp.Divisions) != 2 {
		t.Fatalf("season 1 = %+v", resp)
	}
	d := resp.Divisions[0]
	if !d.Complete || d.OpenMatches != 0 || len(d.Seeds) != 4 || d.CanSeed || d.CanAdvance {
		t.Fatalf("division 1 = %+v", d)
	}
	if d.Semi1 == nil || d.Semi1.TeamA.Slug != d.Seeds[0].Slug || d.Semi1.TeamB.Slug != d.Seeds[3].Slug ||
		d.Semi2.TeamA.Slug != d.Seeds[1].Slug || d.Semi2.TeamB.Slug != d.Seeds[2].Slug {
		t.Fatalf("semis = %+v %+v, seeds %+v", d.Semi1, d.Semi2, d.Seeds)
	}
	f := d.Final
	if f == nil || f.ID != 93 || !f.HasResult || f.Winner == nil || *f.Winner != "b" || f.Deciders != 1 ||
		f.Blocked == nil || *f.Blocked != "result" || f.ScheduledAt == nil || *f.ScheduledAt != "2026-01-31T18:30:00Z" ||
		f.LocalDate == nil || *f.LocalDate != "2026-01-31T19:30" {
		t.Fatalf("final = %+v", f)
	}
	if d.Semi1.Blocked == nil || *d.Semi1.Blocked != "result" {
		t.Fatalf("semi 1 blocked = %v", d.Semi1.Blocked)
	}
	rel := resp.Relegation
	if !rel.Available || !rel.Complete || rel.DirectMoves != 1 || rel.Div1.Match == nil || rel.Div1.Match.ID != 99 ||
		rel.Qualifier.Match == nil || rel.Qualifier.Match.ID != 100 || rel.Div1.CanCreate || rel.Qualifier.CanCreate ||
		len(rel.Qualifier.Qualifiers) != 1 || rel.Qualifier.Qualifiers[0].Slug != "morgentau-muenster" {
		t.Fatalf("relegation = %+v", rel)
	}
	if rel.Div1.Upper.Rank != 9 || rel.Div1.Upper.Slug != rel.Div1.Match.TeamA.Slug || rel.Div1.Lower.Slug != rel.Div1.Match.TeamB.Slug {
		t.Fatalf("div 1 relegation plan = %+v %+v", rel.Div1.Upper, rel.Div1.Lower)
	}
}

func TestAdminPlayoffsRunningSeason(t *testing.T) {
	a, c := playoffsAdmin(t)
	resp := adminPlayoffsGet(t, a, c, 2)
	d := resp.Divisions[0]
	if d.Complete || d.OpenMatches == 0 || !d.CanSeed || d.CanAdvance || d.Semi1 != nil {
		t.Fatalf("running division 1 = %+v", d)
	}
	rel := resp.Relegation
	if rel.Complete || rel.DirectMoves != 2 || rel.Div1.Upper.Rank == 0 || !rel.Div1.CanCreate ||
		rel.Qualifier.CanCreate || len(rel.Qualifier.Qualifiers) != 0 || rel.Qualifier.Team == nil {
		t.Fatalf("running relegation = %+v", rel)
	}

	rec := post(t, a, "/api/admin/playoffs/relegation", `{"season":2,"kind":"qualifier"}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Quali-Team") {
		t.Fatalf("no qualifier = %s", rec.Body)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/relegation", `{"season":2,"kind":"div1"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/playoffs/relegation", `{"season":2,"kind":"div1"}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/relegation", `{"season":2,"kind":"other"}`, c...), http.StatusBadRequest, "bad_request")

	// Seeding a running season is allowed; the audit says it is provisional.
	rec = post(t, a, "/api/admin/playoffs/seed", `{"season":2,"division":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d = decode[adminPlayoffsResponse](t, rec.Body.Bytes()).Divisions[0]
	if d.Semi1 == nil || d.Semi1.TeamA.Slug != d.Seeds[0].Slug || d.Semi2.TeamB.Slug != d.Seeds[2].Slug || d.CanSeed || d.CanAdvance {
		t.Fatalf("seeded = %+v", d)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "playoffs.seed" || *e.Target != "Saison 2, Division 1" || !strings.Contains(string(e.Detail), `"provisional":true`) {
		t.Fatalf("audit = %s %v %s", e.Action, e.Target, e.Detail)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":2,"division":1}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":2,"division":3}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":9,"division":1}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/playoffs/advance", `{"season":2,"division":1}`, c...), http.StatusConflict, "conflict")

	// A date in German time; an empty one clears it.
	id := d.Semi1.ID
	rec = post(t, a, fmt.Sprintf("/api/admin/playoffs/%d", id), `{"scheduledAt":"2027-01-10T19:30"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[adminKnockoutJSON](t, rec.Body.Bytes()); m.ScheduledAt == nil || *m.ScheduledAt != "2027-01-10T18:30:00Z" || *m.LocalDate != "2027-01-10T19:30" {
		t.Fatalf("scheduled = %+v", m)
	}
	rec = post(t, a, fmt.Sprintf("/api/admin/playoffs/%d", id), `{"scheduledAt":"10.01.2027"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"scheduledAt"`) {
		t.Fatalf("bad date = %s", rec.Body)
	}
	rec = post(t, a, fmt.Sprintf("/api/admin/playoffs/%d", id), `{"scheduledAt":null}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[adminKnockoutJSON](t, rec.Body.Bytes()); m.ScheduledAt != nil {
		t.Fatalf("cleared = %+v", m)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/1", `{"scheduledAt":null}`, c...), http.StatusNotFound, "not_found")

	// Neu setzen: delete and seed again.
	if rec := post(t, a, fmt.Sprintf("/api/admin/playoffs/%d/delete", id), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if d := adminPlayoffsGet(t, a, c, 2).Divisions[0]; d.Semi1 != nil || d.Semi2 == nil || !d.CanSeed {
		t.Fatalf("after delete = %+v", d)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":2,"division":1}`, c...), http.StatusOK, "")
}

func TestAdminPlayoffsAdvanceAndDeleteBlocked(t *testing.T) {
	a, c := playoffsAdmin(t)
	wantStatus(t, post(t, a, "/api/admin/playoffs/93/delete", `{}`, c...), http.StatusConflict, "conflict")
	exec(t, a.store, "DELETE FROM matches WHERE id IN (93, 94)")
	exec(t, a.store, "UPDATE matches SET published = 0 WHERE id = 92")
	if d := adminPlayoffsGet(t, a, c, 1).Divisions[0]; d.CanAdvance || d.AdvanceBlocked == nil || *d.AdvanceBlocked != "unpublished" {
		t.Fatalf("division 1 with an unpublished semi = %+v", d)
	}
	rec := post(t, a, "/api/admin/playoffs/advance", `{"season":1,"division":1}`, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "veröffentlicht") {
		t.Fatalf("unpublished semi = %s", rec.Body)
	}
	exec(t, a.store, "UPDATE matches SET published = 1 WHERE id = 92")
	resp := adminPlayoffsGet(t, a, c, 1)
	if d := resp.Divisions[0]; !d.CanAdvance || d.CanSeed || d.AdvanceBlocked != nil {
		t.Fatalf("division 1 after deleting the final = %+v", d)
	}
	rec = post(t, a, "/api/admin/playoffs/advance", `{"season":1,"division":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[adminPlayoffsResponse](t, rec.Body.Bytes()).Divisions[0]
	if d.Final == nil || d.Final.TeamA.Slug != "nachtfalter" || d.Final.TeamB.Slug != "mondlicht-mainz" ||
		d.Third.TeamA.Slug != "die-wandelnden-laternen" || d.Third.TeamB.Slug != "funkenflug-hamburg" || d.CanAdvance {
		t.Fatalf("advanced = %+v %+v", d.Final, d.Third)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/advance", `{"season":1,"division":1}`, c...), http.StatusConflict, "conflict")
}

func TestAdminPlayoffsSeasonOutcome(t *testing.T) {
	a, c := playoffsAdmin(t)
	o := adminPlayoffsGet(t, a, c, 1).Relegation.Outcome
	if o == nil || len(o.Open) != 0 || len(o.Div1) != 10 || len(o.Div2) != 9 || len(o.Out) != 2 {
		t.Fatalf("Saison 1 outcome = %+v", o)
	}
	if o2 := adminPlayoffsGet(t, a, c, 2).Relegation.Outcome; o2 == nil || len(o2.Open) == 0 || len(o2.Div1) != 0 {
		t.Errorf("Saison 2 outcome = %+v, want open", o2)
	}
	rec := post(t, a, "/api/admin/playoffs/outcome", `{"season":1,"to":2}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); !strings.Contains(got, `"kept":19`) || !strings.Contains(got, `"conflicts":[]`) {
		t.Errorf("apply into Saison 2: %s", got)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/outcome", `{"season":1,"to":1}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/playoffs/outcome", `{"season":2,"to":1}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/outcome", `{"season":1,"to":9}`, c...), http.StatusNotFound, "not_found")
}

func TestAdminPlayoffsEnterQualifierWinner(t *testing.T) {
	a, c := playoffsAdmin(t)
	if w := adminPlayoffsGet(t, a, c, 2).Relegation.Qualifier.Winner; w != nil {
		t.Fatalf("winner before the tournament finished: %+v", w)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/qualifier", `{"season":2}`, c...), http.StatusConflict, "conflict")
	exec(t, a.store, "UPDATE tournaments SET status = 'complete'")
	w := adminPlayoffsGet(t, a, c, 2).Relegation.Qualifier.Winner
	if w == nil || w.Team.Slug != "wolkenschmiede-wuerzburg" {
		t.Fatalf("winner = %+v", w)
	}
	rec := post(t, a, "/api/admin/playoffs/qualifier", `{"season":2}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	resp := decode[adminPlayoffsResponse](t, rec.Body.Bytes())
	if q := resp.Relegation.Qualifier; len(q.Qualifiers) != 1 || q.Winner != nil {
		t.Errorf("after entering: qualifiers %v, winner %+v", q.Qualifiers, q.Winner)
	}
}
