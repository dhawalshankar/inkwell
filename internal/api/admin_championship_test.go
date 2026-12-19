package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

// A dach2027 Liga 1 of five teams in which the lower id wins every duel, the
// makeup week over, and a legacy season 3 next to it.
func championshipAPI(t *testing.T) (*API, *store.Store, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	var players, matches []string
	for team := 1; team <= 5; team++ {
		for i := 1; i <= 4; i++ {
			players = append(players, fmt.Sprintf("(%d, 'p%[1]d', 'P%[1]d')", team*10+i))
		}
		for other := team + 1; other <= 5; other++ {
			matches = append(matches, fmt.Sprintf("(%d, 4, 41, 'regular', %d, %d)", 100+10*team+other, team, other))
		}
	}
	exec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (3, 'Saison 3', '2026-09-01', 0);
		INSERT INTO teams (id, slug, name) VALUES (1, 'one', 'One'), (2, 'two', 'Two'), (3, 'three', 'Three'), (4, 'four', 'Four'), (5, 'five', 'Five');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 1), (4, 4, 1), (4, 5, 1);
		INSERT INTO matchdays (id, season_id, no) VALUES (41, 4, 1);
		INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES
			(4, 'makeup', 'Nachholwoche', '2027-11-15', '2027-11-21'), (4, 'finals', 'Finalwochenende', '2027-11-27', '2027-11-28');
		INSERT INTO players (id, slug, name) VALUES `+strings.Join(players, ", ")+`;
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b) VALUES `+strings.Join(matches, ", ")+`;`)
	now := time.Date(2027, 11, 22, 10, 0, 0, 0, time.UTC)
	admin, session := loggedInAt(t, s, now, "championship@example.org", "admin")
	for team := int64(1); team <= 5; team++ {
		for other := team + 1; other <= 5; other++ {
			adminResult(t, s, admin.ID, 100+10*team+other, 0, team, other, "a")
		}
	}
	a.now = func() time.Time { return now }
	return a, s, []string{"Cookie", cookie + "=" + session}
}

// adminResult publishes a 4–0 for side as an admin correction of revision base.
func adminResult(t *testing.T, s *store.Store, admin, match int64, base int64, a, b int64, side string) {
	t.Helper()
	games := strings.Repeat(side, 2)
	tables := make([]store.DachTable, 4)
	for i := range tables {
		tables[i] = dachBo3(i+1, a*10+int64(i)+1, b*10+int64(i)+1, games, side)
	}
	p := store.DachPublication{MatchID: match, Source: store.DachFromAdmin, SourceRevision: base, Tables: tables, Reason: "Test", By: &admin}
	if _, err := s.PublishDachResult(context.Background(), p); err != nil {
		t.Fatalf("match %d: %v", match, err)
	}
}

func TestAdminChampionshipDACH2027(t *testing.T) {
	a, s, c := championshipAPI(t)

	if legacy := adminPlayoffsGet(t, a, c, 3); legacy.Championship != nil {
		t.Errorf("legacy season with a championship: %+v", legacy.Championship)
	}
	resp := adminPlayoffsGet(t, a, c, 4)
	ch := resp.Championship
	if ch == nil || len(resp.Divisions) != 0 || resp.Relegation.Available {
		t.Fatalf("dach2027 season: %+v", resp)
	}
	if !ch.CanSeed || ch.Seeded || len(ch.Table) != 5 || len(ch.Proposal) != 2 || ch.Proposal[0].Home.Slug != "one" ||
		ch.Proposal[0].Away.Slug != "four" || ch.Proposal[1].Home.Slug != "two" || ch.Proposal[1].Away.Slug != "three" ||
		*ch.SemisOn != "2027-11-27" || *ch.FinalOn != "2027-11-28" || ch.CanAdvance {
		t.Fatalf("ready to seed: %+v", ch)
	}

	wantStatus(t, post(t, a, "/api/admin/playoffs/seed", `{"season":4,"division":1}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/seed",
		`{"season":4,"pairings":[{"home":"one","away":"three"},{"home":"two","away":"four"}]}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/seed", `{"season":3,"pairings":[{"home":"a","away":"b"},{"home":"c","away":"d"}]}`, c...),
		http.StatusBadRequest, "")
	seed := `{"season":4,"pairings":[{"home":"one","away":"four"},{"home":"two","away":"three"}]}`
	rec := post(t, a, "/api/admin/playoffs/championship/seed", seed, c...)
	wantStatus(t, rec, http.StatusOK, "")
	ch = decode[adminPlayoffsResponse](t, rec.Body.Bytes()).Championship
	if !ch.Seeded || ch.CanSeed || !ch.CanDiscard || ch.Semi1 == nil || ch.Semi2 == nil || ch.Final != nil ||
		ch.Semi1.TeamA.Slug != "one" || ch.Semi2.TeamB.Slug != "three" || ch.AdvanceBlock == nil || *ch.AdvanceBlock != store.AdvanceBlockOpen {
		t.Fatalf("seeded: %+v", ch)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/seed", seed, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/playoffs/%d/delete", ch.Semi1.ID), `{}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, fmt.Sprintf("/api/admin/playoffs/%d", ch.Semi1.ID), `{"scheduledAt":"2027-11-28T15:00"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "")
	if !strings.Contains(rec.Body.String(), "scheduledAt") {
		t.Errorf("wrong day not on the field: %s", rec.Body)
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/playoffs/%d", ch.Semi1.ID), `{"scheduledAt":"2027-11-27T15:00"}`, c...), http.StatusOK, "")

	admin, err := s.AccountByEmail(context.Background(), "championship@example.org")
	if err != nil {
		t.Fatal(err)
	}
	adminResult(t, s, admin.ID, ch.Semi1.ID, 0, 1, 4, "b")
	adminResult(t, s, admin.ID, ch.Semi2.ID, 0, 2, 3, "a")
	ch = adminPlayoffsGet(t, a, c, 4).Championship
	if !ch.CanAdvance || ch.CanDiscard || ch.Semi1.Winner == nil || *ch.Semi1.Winner != "b" || ch.Semi1.Revision != 1 || !ch.Semi1.Started ||
		ch.Semi1.Blocked == nil || *ch.Semi1.Blocked != "result" {
		t.Fatalf("semis played: %+v %+v", ch, ch.Semi1)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/discard", `{"season":4}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/advance", `{"season":4,"semi1Revision":1,"semi2Revision":2}`, c...),
		http.StatusConflict, "conflict")
	rec = post(t, a, "/api/admin/playoffs/championship/advance", `{"season":4,"semi1Revision":1,"semi2Revision":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	ch = decode[adminPlayoffsResponse](t, rec.Body.Bytes()).Championship
	if ch.Final == nil || ch.Final.TeamA.Slug != "four" || ch.Final.TeamB.Slug != "two" || ch.CanAdvance || ch.Champion != nil {
		t.Fatalf("final: %+v", ch)
	}
	wantStatus(t, post(t, a, "/api/admin/playoffs/championship/advance", `{"season":4,"semi1Revision":1,"semi2Revision":1}`, c...),
		http.StatusConflict, "conflict")

	adminResult(t, s, admin.ID, ch.Final.ID, 0, 4, 2, "b")
	if champ := adminPlayoffsGet(t, a, c, 4).Championship.Champion; champ == nil || champ.Slug != "two" {
		t.Errorf("champion: %+v", champ)
	}
}
