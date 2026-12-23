package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

const adminDACHBase = "/api/admin/dach-rosters"

var (
	inMatchday1 = time.Date(2027, 2, 20, 12, 0, 0, 0, time.UTC)
	inMatchday2 = time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
)

// at moves the clock past the fixture's sessions and logs an official and a
// manager in anew.
func (f *dachRosterFixture) at(t *testing.T, now time.Time) {
	t.Helper()
	f.a.now = func() time.Time { return now }
	_, admin := loggedInAt(t, f.s, now, "official@example.org", "admin")
	_, manager := loggedInAt(t, f.s, now, "late@example.org", "manager")
	f.admin = []string{"Cookie", cookie + "=" + admin}
	f.manager = []string{"Cookie", cookie + "=" + manager}
}

func (f dachRosterFixture) seat(t *testing.T, team int64, players ...int64) {
	t.Helper()
	for _, p := range players {
		if _, err := f.s.JoinDACHRoster(context.Background(), store.DACHJoin{SeasonID: 4, TeamID: team, PlayerID: p}, nil, dachRosterNow); err != nil {
			t.Fatalf("seat %d on %d: %v", p, team, err)
		}
	}
}

func (f dachRosterFixture) overview(t *testing.T) adminDACHRostersResponse {
	t.Helper()
	rec := get(t, f.a, adminDACHBase, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[adminDACHRostersResponse](t, rec.Body.Bytes())
}

func reviewTeam(t *testing.T, got adminDACHRostersResponse, slug string) adminDACHTeamJSON {
	t.Helper()
	for _, tm := range got.Teams {
		if tm.Slug == slug {
			return tm
		}
	}
	t.Fatalf("no team %q in %+v", slug, got.Teams)
	return adminDACHTeamJSON{}
}

func TestAdminDACHRostersAuthorization(t *testing.T) {
	f := dachRosterAPI(t)
	f.at(t, inMatchday1)
	wantStatus(t, get(t, f.a, adminDACHBase), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, f.a, adminDACHBase, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, adminDACHBase+"/candidates?q=person", f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"ducks"}`, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, adminDACHBase+"/memberships/1/ruling", `{"season":4,"slot":3,"ruling":"x"}`, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, adminDACHBase+"/memberships/1/start", `{"season":4,"slot":3,"reason":"x"}`, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, adminDACHBase+"/memberships/1/void", `{"season":4,"reason":"x"}`, f.manager...), http.StatusForbidden, "forbidden")
	if got := f.overview(t); len(got.Changes) != 0 {
		t.Fatalf("a refused transfer went through: %+v", got.Changes)
	}
}

func TestAdminDACHRostersOverview(t *testing.T) {
	f := dachRosterAPI(t)
	got := f.overview(t)
	if got.Season == nil || *got.Season != 4 || len(got.Seasons) != 1 || got.Seasons[0].ID != 4 {
		t.Fatalf("seasons = %+v, picked %v; want only Saison 4", got.Seasons, got.Season)
	}
	if !slices.Equal(got.Provisional, []string{"transfer_authority", "departure_below_six"}) {
		t.Fatalf("provisional = %v", got.Provisional)
	}
	if got.Min != 6 || got.Max != 12 || got.MaxAdditions != 2 || got.MinEligible != 4 || got.NextSlot != 1 || got.LastMatchday != 2 {
		t.Fatalf("rules = %+v", got)
	}
	if len(got.Teams) != 3 || got.Teams[0].Division != 1 || got.Teams[2].Slug != "ducks" {
		t.Fatalf("teams = %+v", got.Teams)
	}
	if b := reviewTeam(t, got, "badgers"); b.Active != 1 || b.Eligible != 1 || b.Review || !slices.Contains(b.Issues, "below_minimum") {
		t.Fatalf("badgers before the season = %+v", b)
	}

	wantStatus(t, get(t, f.a, adminDACHBase+"?season=3", f.admin...), http.StatusConflict, "conflict")
	wantStatus(t, get(t, f.a, adminDACHBase+"?season=x", f.admin...), http.StatusBadRequest, "bad_request")
}

// A team that registered six and loses one in the season is flagged for
// review; it keeps its eligible players, so nothing blocks its lineup.
func TestAdminDACHRostersBelowSixIsReviewedNotBlocked(t *testing.T) {
	f := dachRosterAPI(t)
	f.seat(t, 1, 1, 2, 3, 4, 5, 6)
	f.at(t, inMatchday1)
	if c := reviewTeam(t, f.overview(t), "crows"); c.Review || len(c.Issues) != 0 || c.Active != 6 {
		t.Fatalf("full crows = %+v", c)
	}
	if err := f.s.LeaveDACHRoster(context.Background(), 4, 1, 6, &f.managerID, inMatchday1); err != nil {
		t.Fatal(err)
	}
	got := f.overview(t)
	c := reviewTeam(t, got, "crows")
	if !c.Review || c.Active != 5 || c.Eligible != 5 || c.LastDeparture == nil {
		t.Fatalf("crows after a departure = %+v", c)
	}
	if c.Eligible < got.MinEligible {
		t.Fatalf("crows can't field %d players: %+v", got.MinEligible, c)
	}
}

func TestAdminDACHTransfer(t *testing.T) {
	f := dachRosterAPI(t)
	f.at(t, inMatchday1)
	ctx := context.Background()

	rec := get(t, f.a, adminDACHBase+"/candidates?q=person%209", f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	cands := decode[[]adminDACHCandidateJSON](t, rec.Body.Bytes())
	if len(cands) != 1 || cands[0].ID != 9 || cands[0].Team.Slug != "badgers" || !cands[0].Active || cands[0].Division != 1 {
		t.Fatalf("candidates = %+v", cands)
	}

	// The manager can't take a player another team lists; the official moves them.
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"crows"}`, f.admin...), http.StatusConflict, "conflict")
	rec = post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"ducks"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if len(got.Changes) != 1 {
		t.Fatalf("transfers = %+v", got.Changes)
	}
	tr := got.Changes[0]
	if tr.Player.Slug != "p9" || tr.From == nil || tr.From.Slug != "badgers" || tr.To.Slug != "ducks" || tr.Effective == nil || *tr.Effective != 2 ||
		tr.By == nil || *tr.By != "Name official@example.org" {
		t.Fatalf("transfer = %+v", tr)
	}
	if d := reviewTeam(t, got, "ducks"); d.Active != 1 || d.Eligible != 0 || d.AdditionsUsed != 1 {
		t.Fatalf("ducks after the transfer = %+v", d)
	}
	ro, err := f.s.DACHRoster(ctx, 4, 2)
	if err != nil || len(ro.Active) != 0 || len(ro.Former) != 1 {
		t.Fatalf("badgers keep the former stint: %+v %v", ro, err)
	}

	// Back to the team they just left is a re-registration, not a transfer.
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"ducks"}`, f.admin...), http.StatusConflict, "conflict")
	if err := f.s.LeaveDACHRoster(ctx, 4, 3, 9, nil, inMatchday1); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"ducks"}`, f.admin...), http.StatusConflict, "conflict")

	// Someone on no roster of the season isn't a transfer at all.
	rec = post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":1,"team":"ducks"}`, f.admin...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	for _, body := range []string{`{"player":9,"team":"ducks"}`, `{"season":4,"team":"ducks"}`, `{"season":4,"player":9}`} {
		wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", body, f.admin...), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"nobody"}`, f.admin...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":3,"player":9,"team":"ducks"}`, f.admin...), http.StatusConflict, "conflict")
}

// A transfer released earlier still goes through the officials, and one in
// the last window waits for their ruling on the first playable slot.
func TestAdminDACHTransferRuling(t *testing.T) {
	f := dachRosterAPI(t)
	f.at(t, inMatchday2)
	if err := f.s.LeaveDACHRoster(context.Background(), 4, 2, 9, nil, inMatchday1); err != nil {
		t.Fatal(err)
	}
	rec := post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":9,"team":"ducks"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if len(got.Changes) != 1 || got.Changes[0].Effective != nil || len(got.Pending) != 1 || got.Pending[0].Team.Slug != "ducks" || got.NextSlot != 2 {
		t.Fatalf("pending transfer = %+v", got)
	}
	id := got.Pending[0].Member.MembershipID
	path := adminDACHBase + "/memberships/" + strconv.FormatInt(id, 10) + "/ruling"

	wantStatus(t, post(t, f.a, path, `{"season":4,"slot":3,"ruling":"  "}`, f.admin...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, path, `{"season":4,"slot":9,"ruling":"Finals"}`, f.admin...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, adminDACHBase+"/memberships/999/ruling", `{"season":4,"slot":3,"ruling":"Finals"}`, f.admin...), http.StatusNotFound, "not_found")
	rec = post(t, f.a, path, `{"season":4,"slot":3,"ruling":"Spielberechtigt ab den Finals"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if len(got.Pending) != 0 || got.Changes[0].Effective == nil || *got.Changes[0].Effective != 3 || deref(got.Changes[0].Ruling) != "Spielberechtigt ab den Finals" {
		t.Fatalf("after the ruling = %+v", got)
	}
	wantStatus(t, post(t, f.a, path, `{"season":4,"slot":3,"ruling":"Nochmal"}`, f.admin...), http.StatusConflict, "conflict")
}

func TestAdminDACHCorrections(t *testing.T) {
	f := dachRosterAPI(t)
	f.at(t, inMatchday1)
	r, err := f.s.JoinDACHRoster(context.Background(), store.DACHJoin{SeasonID: 4, TeamID: 1, PlayerID: 1}, &f.managerID, inMatchday1)
	if err != nil {
		t.Fatal(err)
	}
	got := f.overview(t)
	if len(got.Changes) != 1 || got.Changes[0].Kind != "addition" || got.Changes[0].From != nil || got.Changes[0].Earliest != 2 || reviewTeam(t, got, "crows").AdditionsUsed != 1 {
		t.Fatalf("addition = %+v", got.Changes)
	}
	base := adminDACHBase + "/memberships/" + strconv.FormatInt(r.MembershipID, 10)

	for _, body := range []string{`{"season":4,"slot":3,"reason":" "}`, `{"season":4,"reason":"x"}`, `{"slot":3,"reason":"x"}`, `{"season":4,"slot":4,"reason":"x"}`} {
		wantStatus(t, post(t, f.a, base+"/start", body, f.admin...), http.StatusBadRequest, "bad_request")
	}
	for _, body := range []string{`{"season":4,"reason":" "}`, `{"reason":"x"}`} {
		wantStatus(t, post(t, f.a, base+"/void", body, f.admin...), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, post(t, f.a, adminDACHBase+"/memberships/999/void", `{"season":4,"reason":"x"}`, f.admin...), http.StatusNotFound, "not_found")
	rec := post(t, f.a, base+"/start", `{"season":4,"slot":1,"reason":"x"}`, f.admin...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "der früheste Beginn: Spieltag 2") {
		t.Fatalf("too early: %s", rec.Body)
	}

	rec = post(t, f.a, base+"/start", `{"season":4,"slot":3,"reason":"Erst zur Finalrunde gemeldet"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if c := got.Changes[0]; c.Effective == nil || *c.Effective != 3 || deref(c.Ruling) != "Erst zur Finalrunde gemeldet" {
		t.Fatalf("after the correction = %+v", c)
	}

	rec = post(t, f.a, base+"/void", `{"season":4,"reason":"Falsche Person"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if c := got.Changes[0]; c.VoidedAt == nil || deref(c.VoidReason) != "Falsche Person" || reviewTeam(t, got, "crows").AdditionsUsed != 0 {
		t.Fatalf("after voiding = %+v", got)
	}
	wantStatus(t, post(t, f.a, base+"/void", `{"season":4,"reason":"x"}`, f.admin...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, adminDACHBase+"/transfers", `{"season":4,"player":1,"team":"ducks"}`, f.admin...), http.StatusConflict, "conflict")
	rec = get(t, f.a, "/api/manager/team/crows/dach-roster", f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if strings.Contains(rec.Body.String(), "Falsche Person") {
		t.Fatalf("the team's page says why it was voided: %s", rec.Body)
	}
}

func TestAdminDACHAttestation(t *testing.T) {
	f := dachRosterAPI(t)
	f.at(t, inMatchday1)
	path := adminDACHBase + "/players/9/attest"
	attested := func(got adminDACHRostersResponse) bool {
		for _, p := range reviewTeam(t, got, "badgers").Players {
			if p.ID == 9 {
				return p.Attested
			}
		}
		t.Fatal("player 9 isn't on the roster")
		return false
	}
	before := reviewTeam(t, f.overview(t), "badgers").Eligible

	wantStatus(t, post(t, f.a, path+"/withdraw", `{"season":4,"reason":"Falsch"}`, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, path+"/withdraw", `{"season":4,"reason":" "}`, f.admin...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, adminDACHBase+"/players/999/attest/withdraw", `{"season":4,"reason":"Falsch"}`, f.admin...), http.StatusNotFound, "not_found")

	rec := post(t, f.a, path+"/withdraw", `{"season":4,"reason":"Falsch bestätigt"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminDACHRostersResponse](t, rec.Body.Bytes())
	if attested(got) || reviewTeam(t, got, "badgers").Eligible != before-1 {
		t.Fatalf("after the withdrawal: %+v, %d eligible before", reviewTeam(t, got, "badgers"), before)
	}
	wantStatus(t, post(t, f.a, path+"/withdraw", `{"season":4,"reason":"Nochmal"}`, f.admin...), http.StatusConflict, "conflict")

	if err := f.s.LeaveDACHRoster(context.Background(), 4, 2, 9, nil, inMatchday1); err != nil {
		t.Fatal(err)
	}
	rec = get(t, f.a, "/api/manager/team/badgers/dach-roster", f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if ro := decode[dachRosterResponse](t, rec.Body.Bytes()); len(ro.Former) != 1 || ro.Former[0].Attested != nil {
		t.Fatalf("a former team still sees the attestation: %+v", ro.Former)
	}
	if _, err := f.s.JoinDACHRoster(context.Background(), store.DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 9}, nil, inMatchday1); err == nil {
		t.Fatal("rejoined without an attestation")
	}

	wantStatus(t, post(t, f.a, path, `{"season":4}`, f.manager...), http.StatusForbidden, "forbidden")
	rec = post(t, f.a, path, `{"season":4}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if _, err := f.s.JoinDACHRoster(context.Background(), store.DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 9}, nil, inMatchday1); err != nil {
		t.Fatalf("rejoins once attested again: %v", err)
	}
	if !attested(f.overview(t)) {
		t.Fatal("the new attestation doesn't show")
	}
}
