package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkwell/internal/cards"
	"inkwell/internal/roster"
	"inkwell/internal/store"
)

// dachDeckAPI is dachRosterAPI with the fixture cards, players 1–6 on the
// crows from the start and 7 added during matchday 1, match 50 of matchday 1
// (set 12) postponed into matchday 2's window and match 51 of matchday 2
// (set 13). It is now inside matchday 2.
func dachDeckAPI(t *testing.T) dachRosterFixture {
	t.Helper()
	f := dachRosterAPI(t)
	ctx := context.Background()
	if _, err := cards.Sync(ctx, f.s, cards.DirSource("../../testdata/lorcast")); err != nil {
		t.Fatal(err)
	}
	exec(t, f.s, `
		UPDATE matchdays SET set_no = 12 WHERE id = 41;
		UPDATE matchdays SET set_no = 13 WHERE id = 42;
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(50, 4, 41, 'regular', 1, 2, '2027-03-25T18:00:00Z'),
			(51, 4, 42, 'regular', 1, 2, '2027-03-30T18:00:00Z');`)
	for p := int64(1); p <= 6; p++ {
		if _, err := f.s.JoinDACHRoster(ctx, store.DACHJoin{SeasonID: 4, TeamID: 1, PlayerID: p}, nil, dachRosterNow); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.JoinDACHRoster(ctx, store.DACHJoin{SeasonID: 4, TeamID: 1, PlayerID: 7}, nil, time.Date(2027, 2, 20, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	at(f.a, time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC))
	exec(t, f.s, "UPDATE sessions SET last_seen_at = '2027-03-20T11:00:00Z', expires_at = '2027-05-01T00:00:00Z'")
	return f
}

func TestManagerDACHDecks(t *testing.T) {
	f := dachDeckAPI(t)
	const postponed, next = "/api/manager/team/crows/matches/50/decks", "/api/manager/team/crows/matches/51/decks"

	rec := get(t, f.a, postponed, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[managerDecksJSON](t, rec.Body.Bytes())
	if got.Slots != 4 || !got.CanEdit || got.Format.SetNo == nil || *got.Format.SetNo != 12 || len(got.Roster) != 6 {
		t.Fatalf("postponed matchday 1 fixture: %+v", got)
	}
	for _, p := range got.Roster {
		if p.ID == 7 {
			t.Fatalf("addition from matchday 2 listed for a matchday 1 fixture: %+v", got.Roster)
		}
	}

	rec = post(t, f.a, postponed+"/1", deckBody(7, legalDeck), f.manager...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"player"`) || !strings.Contains(rec.Body.String(), "ursprünglichen Spieltag") {
		t.Fatalf("addition on the postponed fixture: %s", rec.Body)
	}
	rec = post(t, f.a, postponed+"/1", deckBody(1, legalDeck), f.manager...)
	wantStatus(t, rec, http.StatusBadRequest, "invalid_deck")
	if !strings.Contains(rec.Body.String(), `{"code":"not_released","card":"Isabela Madrigal - Kind Cultivator"}`) {
		t.Fatalf("set 13 card on a set 12 matchday: %s", rec.Body)
	}

	rec = get(t, f.a, next, f.manager...)
	if got := decode[managerDecksJSON](t, rec.Body.Bytes()); *got.Format.SetNo != 13 || len(got.Roster) != 7 {
		t.Fatalf("matchday 2: %+v", got)
	}
	rec = post(t, f.a, next+"/4", deckBody(7, legalDeck), f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[managerDecksJSON](t, rec.Body.Bytes())
	if len(got.Own) != 1 || got.Own[0].Slot != 4 || !got.Own[0].Valid || !got.Own[0].Eligible {
		t.Fatalf("fourth deck: %+v", got.Own)
	}
	rec = post(t, f.a, next+"/5", deckBody(2, legalDeck), f.manager...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"slot"`) || !strings.Contains(rec.Body.String(), "vier") {
		t.Fatalf("fifth slot: %s", rec.Body)
	}
	rec = post(t, f.a, next+"/check", `{"list":`+jsonString(legalDeck)+`}`, f.manager...)
	if c := decode[deckCheckJSON](t, rec.Body.Bytes()); !c.Valid {
		t.Fatalf("check on matchday 2: %+v", c)
	}

	wantStatus(t, get(t, f.a, next, f.rival...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, next+"/1", deckBody(1, legalDeck), f.admin...), http.StatusOK, "")

	// A player who leaves keeps their deck, marked as no longer eligible.
	if err := f.s.LeaveDACHRoster(context.Background(), 4, 1, 7, nil, f.a.now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	rec = get(t, f.a, next, f.manager...)
	for _, d := range decode[managerDecksJSON](t, rec.Body.Bytes()).Own {
		if d.Eligible != (d.Player.ID != 7) {
			t.Fatalf("eligibility of %d: %+v", d.Player.ID, d)
		}
	}

	rec = get(t, f.a, "/api/manager/team/crows/decks", f.manager...)
	list := decode[managerDeckMatchesJSON](t, rec.Body.Bytes())
	if list.Slots != 4 || len(list.Matches) != 2 || list.Matches[0].Slots != 4 || list.Matches[1].Slots != 4 {
		t.Fatalf("deck matches: %+v", list)
	}
}

// A deputy with the lineup right reaches the deck routes of their own team's
// dach2027 matches, and nothing else: no other right, team, legacy match or
// manager privilege lets them in, and a revoked grant locks them out at once.
func TestManagerDACHDeputyDecks(t *testing.T) {
	f := dachDeckAPI(t)
	ctx := context.Background()
	exec(t, f.s, `
		INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 1, 1), (3, 2, 1);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (31, 3, 1, '2026-02-15', '2026-03-07');
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES (60, 3, 31, 'regular', 1, 2, '2026-03-01T18:00:00Z');`)
	dep, depSession := loggedInAt(t, f.s, dachRosterNow, "d@example.org")
	exec(t, f.s, "UPDATE sessions SET last_seen_at = '2027-03-20T11:00:00Z', expires_at = '2027-05-01T00:00:00Z'")
	deputy := []string{"Cookie", cookie + "=" + depSession}
	if _, err := f.s.VerifyPlayerAccount(ctx, dep.ID, 1, "Discord-Abgleich", nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	const (
		grants = "/api/manager/team/crows/dach-deputies"
		list   = "/api/manager/team/crows/decks"
		match  = "/api/manager/team/crows/matches/51/decks"
	)
	wantStatus(t, get(t, f.a, list, deputy...), http.StatusForbidden, "forbidden")

	wantStatus(t, post(t, f.a, grants, `{"player":1,"permissions":["roster","result"]}`, f.manager...), http.StatusOK, "")
	wantStatus(t, get(t, f.a, list, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, match, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, match+"/1", deckBody(1, legalDeck), deputy...), http.StatusForbidden, "forbidden")

	wantStatus(t, post(t, f.a, grants, `{"player":1,"permissions":["lineup"]}`, f.manager...), http.StatusOK, "")
	teams := decode[[]deputyTeamJSON](t, get(t, f.a, "/api/deputy/teams", deputy...).Body.Bytes())
	if len(teams) != 1 || teams[0].Slug != "crows" || len(teams[0].Permissions) != 1 || teams[0].Permissions[0] != "lineup" {
		t.Fatalf("deputy teams = %+v", teams)
	}
	ms := decode[managerDeckMatchesJSON](t, get(t, f.a, list, deputy...).Body.Bytes())
	if ms.Slots != 4 || len(ms.Matches) != 2 {
		t.Fatalf("deputy's deck matches = %+v", ms)
	}
	got := decode[managerDecksJSON](t, get(t, f.a, match, deputy...).Body.Bytes())
	if !got.CanEdit || got.CanForce || got.Slots != 4 {
		t.Fatalf("deputy's match decks = %+v", got)
	}
	rec := post(t, f.a, match+"/1", deckBody(1, "1 Nobody - Real Card", `"force":true`), deputy...)
	wantStatus(t, rec, http.StatusBadRequest, "invalid_deck")
	rec = post(t, f.a, match+"/1", deckBody(1, legalDeck), deputy...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[managerDecksJSON](t, rec.Body.Bytes()); len(got.Own) != 1 || got.Own[0].Player.ID != 1 {
		t.Fatalf("deputy's deck = %+v", got.Own)
	}
	wantStatus(t, post(t, f.a, match+"/check", `{"list":`+jsonString(legalDeck)+`}`, deputy...), http.StatusOK, "")
	wantStatus(t, get(t, f.a, match+"/1/pdf", deputy...), http.StatusOK, "")
	wantStatus(t, post(t, f.a, match+"/2", deckBody(9, legalDeck), deputy...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, match+"/2", deckBody(2, legalDeck), append([]string{"Sec-Fetch-Site", "cross-site"}, deputy...)...),
		http.StatusForbidden, "forbidden")

	// Forged paths: the opponent's side of the same match, another team's
	// match, a legacy match of the team, a match that doesn't exist.
	wantStatus(t, get(t, f.a, "/api/manager/team/badgers/decks", deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/manager/team/badgers/matches/51/decks", deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, "/api/manager/team/badgers/matches/51/decks/1", deckBody(9, legalDeck), deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/matches/60/decks", deputy...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/matches/60/decks/1", deckBody(1, legalDeck), deputy...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/matches/999/decks", deputy...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/matches/60/decks", f.manager...), http.StatusOK, "")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows", deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/schedule", deputy...), http.StatusForbidden, "forbidden")

	wantStatus(t, post(t, f.a, match+"/1/delete", `{}`, deputy...), http.StatusOK, "")

	// A current grant does not cover an earlier DACH season.
	exec(t, f.s, `UPDATE seasons SET competition_format='dach2027' WHERE id=3;
 UPDATE matches SET competition_format='dach2027' WHERE id=60;`)
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/matches/60/decks", deputy...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/matches/60/decks", f.manager...), http.StatusOK, "")

	rec = post(t, f.a, grants+"/"+strconv.FormatInt(dep.ID, 10)+"/revoke", `{}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	wantStatus(t, get(t, f.a, list, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, match, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, match+"/1", deckBody(1, legalDeck), deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, match+"/check", `{"list":`+jsonString(legalDeck)+`}`, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, match+"/1/delete", `{}`, deputy...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, match+"/1/pdf", deputy...), http.StatusForbidden, "forbidden")
}

// A grant made for the store's write path is checked again inside the write,
// so a deputy whose right is withdrawn between the read and the save can't
// slip a deck in.
func TestDACHDeckWriteRechecksGrant(t *testing.T) {
	f := dachDeckAPI(t)
	ctx := context.Background()
	dep, _ := loggedInAt(t, f.s, dachRosterNow, "d@example.org")
	if _, err := f.s.VerifyPlayerAccount(ctx, dep.ID, 1, "Discord-Abgleich", nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/dach-deputies", `{"player":1,"permissions":["lineup"]}`, f.manager...), http.StatusOK, "")
	if err := f.s.RevokeDeputy(ctx, 4, 1, dep.ID, &f.managerID, f.a.now()); err != nil {
		t.Fatal(err)
	}
	_, err := f.s.SaveDeck(ctx, store.DeckWrite{MatchID: 51, TeamID: 1, Slot: 1, PlayerID: 1, Inks: "amber", List: legalDeck, At: f.a.now(), Open: true}, &dep.ID)
	if !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("save after revocation: %v", err)
	}
}

// A final takes its set from the finals weekend's opening day, not its
// kickoff, and without that event no deck for it is valid.
func TestManagerDACHFinalDeckCutoff(t *testing.T) {
	f := dachDeckAPI(t)
	const final = "/api/manager/team/crows/matches/52/decks"
	exec(t, f.s, `
		INSERT INTO sets (code, lorcast_id, name, released_at) VALUES ('14', 'set_14', 'Fourteen', '2027-11-28');
		INSERT INTO matches (id, season_id, stage, team_a, team_b, scheduled_at) VALUES (52, 4, 'final', 1, 2, '2027-11-28T17:00:00Z');`)
	check := `{"list":` + jsonString(legalDeck) + `}`

	rec := get(t, f.a, final, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[managerDecksJSON](t, rec.Body.Bytes())
	if !got.Format.NoCutoff || got.Format.SetNo != nil || got.Format.Cutoff != "finals" || got.Format.CutoffDay != "" {
		t.Fatalf("final without a finals event: %+v", got.Format)
	}
	rec = post(t, f.a, final+"/check", check, f.manager...)
	if c := decode[deckCheckJSON](t, rec.Body.Bytes()); c.Valid || !strings.Contains(rec.Body.String(), `{"code":"no_cutoff"}`) {
		t.Fatalf("check without a finals event: %s", rec.Body)
	}

	exec(t, f.s, "INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES (4, 'finals', 'Finalwochenende', '2027-11-27', '2027-11-28')")
	rec = get(t, f.a, final, f.manager...)
	got = decode[managerDecksJSON](t, rec.Body.Bytes())
	if got.Format.NoCutoff || got.Format.SetNo == nil || *got.Format.SetNo != 13 || got.Format.CutoffDay != "2027-11-27" {
		t.Fatalf("final with a finals event: %+v", got.Format)
	}
	rec = post(t, f.a, final+"/check", check, f.manager...)
	if c := decode[deckCheckJSON](t, rec.Body.Bytes()); !c.Valid {
		t.Fatalf("check with a finals event: %s", rec.Body)
	}
}
