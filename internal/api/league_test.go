package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

func seededAPI(t *testing.T) *API {
	t.Helper()
	a, _ := seeded(t)
	return a
}

func seeded(t *testing.T) (*API, *store.Store) {
	t.Helper()
	a, s := newTestAPI(t)
	script, err := os.ReadFile("../../testdata/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(context.Background(), string(script)); err != nil {
		t.Fatal(err)
	}
	return a, s
}

func zoneList(rows []tableRow) string {
	var s []string
	for _, r := range rows {
		cell := string(r.Move)
		if r.Playoffs {
			cell = "P" + cell
		}
		if cell == "" {
			cell = "-"
		}
		s = append(s, cell)
	}
	return strings.Join(s, " ")
}

func TestTableZonesFollowTheSeasonRules(t *testing.T) {
	a := seededAPI(t)
	for _, tc := range []struct{ path, want string }{
		// Saison 2: the Saison 3 relegation model.
		{"/api/table/1", "P P P P - - - relegation down down"},
		{"/api/table/2", "Pup Pup Prelegation P - - - qualifier_relegation out out"},
		// Saison 1: playoffs in both divisions, the old model.
		{"/api/table/1?season=1", "P P P P - - - - relegation down"},
		{"/api/table/2?season=1", "Pup Prelegation P P - - - - qualifier_relegation out"},
	} {
		if got := zoneList(getJSON[tableResponse](t, a, tc.path).Rows); got != tc.want {
			t.Errorf("%s zones:\n got %s\nwant %s", tc.path, got, tc.want)
		}
	}
}

func TestTableSeasonsAndForm(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[tableResponse](t, a, "/api/table/2?season=1")
	if *resp.Season != 1 || *resp.CurrentSeason != 2 || fmt.Sprint(resp.Seasons) != "[2 1]" ||
		resp.SeasonOptions[1].Name != "Saison 1" || !resp.SeasonOptions[0].Current || resp.Division != "Division 2" {
		t.Fatalf("season fields = %+v", resp)
	}
	for _, r := range resp.Rows {
		if r.Played != 9 || len(r.Form) != 5 {
			t.Errorf("%s played %d with form %v, want 9 and the last five", r.Slug, r.Played, r.Form)
		}
		w, d, l := 0, 0, 0
		for _, f := range r.Form {
			switch f {
			case league.Win:
				w++
			case league.Draw:
				d++
			case league.Loss:
				l++
			}
		}
		if w > r.Wins || d > r.Draws || l > r.Losses {
			t.Errorf("%s form %v doesn't fit %d-%d-%d", r.Slug, r.Form, r.Wins, r.Draws, r.Losses)
		}
	}
}

func TestTableRejectsBadParameters(t *testing.T) {
	a := seededAPI(t)
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/api/table/0", http.StatusBadRequest},
		{"/api/table/eins", http.StatusBadRequest},
		{"/api/table/1?season=zwei", http.StatusBadRequest},
		{"/api/table/1?season=99", http.StatusNotFound},
		{"/api/table/3", http.StatusNotFound},
		{"/api/public/postseason?season=99", http.StatusNotFound},
	} {
		if rec := get(t, a, tc.path); rec.Code != tc.code {
			t.Errorf("GET %s = %d, want %d", tc.path, rec.Code, tc.code)
		}
	}
}

func TestPostseasonOfAFinishedSeason(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[postseasonResponse](t, a, "/api/public/postseason?season=1")
	if len(resp.Divisions) != 2 {
		t.Fatalf("divisions = %+v, want both with playoffs", resp.Divisions)
	}
	table := getJSON[tableResponse](t, a, "/api/table/1?season=1").Rows
	d1 := resp.Divisions[0]
	if !d1.HasPlayoffs || d1.Division != "Division 1" || len(d1.Top4) != 4 || d1.Top4[3].Slug != table[3].Slug {
		t.Fatalf("Division 1 = %+v", d1)
	}
	if d1.Semi1.SlugA != table[0].Slug || d1.Semi1.SlugB != table[3].Slug ||
		d1.Semi2.SlugA != table[1].Slug || d1.Semi2.SlugB != table[2].Slug {
		t.Errorf("semis = %+v / %+v, want 1v4 and 2v3", d1.Semi1, d1.Semi2)
	}
	final := d1.Final
	if final.ID != 93 || final.Winner == nil || *final.Winner != final.TeamB || *final.ScoreA != 3 || *final.ScoreB != 4 || final.Deciders != 1 {
		t.Errorf("final = %+v", final)
	}
	semiWinners := map[string]bool{*d1.Semi1.Winner: true, *d1.Semi2.Winner: true}
	if !semiWinners[final.TeamA] || !semiWinners[final.TeamB] || semiWinners[d1.Third.TeamA] || semiWinners[d1.Third.TeamB] {
		t.Errorf("final %s-%s and third %s-%s don't follow the semis %v",
			final.TeamA, final.TeamB, d1.Third.TeamA, d1.Third.TeamB, semiWinners)
	}

	if len(resp.Relegation) != 2 {
		t.Fatalf("relegation = %+v", resp.Relegation)
	}
	for _, m := range resp.Relegation {
		if m.Winner == nil || (*m.Winner != "A" && *m.Winner != "B") || m.WinnerTeam == nil || m.ScheduledAt == nil {
			t.Errorf("relegation match = %+v, want a winner and a timestamp", m)
		}
	}
	if q := resp.Relegation[0]; q.Type != "qualifier_relegation" || q.SlugB != "morgentau-muenster" || *q.ScheduledAt != 1769711400000 {
		t.Errorf("first relegation match = %+v, want the qualifier relegation on 2026-01-29 18:30 UTC", q)
	}
	plan := resp.RelegationPreview.Plan
	if plan.DirectMoves != 1 || plan.RelegationUpper.Slug != resp.RelegationPreview.Div1Ninth.Slug ||
		plan.RelegationLower.Slug != resp.RelegationPreview.Div2Second.Slug || len(plan.Down) != 1 {
		t.Errorf("plan = %+v", plan)
	}
}

func TestPostseasonOfTheRunningSeason(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[postseasonResponse](t, a, "/api/public/postseason")
	if *resp.Season != 2 || len(resp.Divisions) != 2 || len(resp.Relegation) != 0 {
		t.Fatalf("postseason = %+v", resp)
	}
	d1 := resp.Divisions[0]
	if d1.HasPlayoffs || d1.Semi1 != nil || d1.Final != nil || len(d1.Top4) != 4 {
		t.Errorf("Division 1 = %+v, want only the top 4", d1)
	}
	div1 := getJSON[tableResponse](t, a, "/api/table/1").Rows
	div2 := getJSON[tableResponse](t, a, "/api/table/2").Rows
	p := resp.RelegationPreview
	if p.Plan.DirectMoves != 2 || p.Plan.RelegationUpper.Slug != div1[7].Slug || p.Plan.RelegationLower.Slug != div2[2].Slug ||
		p.Plan.QualifierRelegation.Slug != div2[7].Slug || len(p.Plan.Up) != 2 || len(p.Plan.Out) != 2 ||
		p.Div1Eighth.Slug != div1[7].Slug || p.Div2Tenth.Slug != div2[9].Slug {
		t.Errorf("preview = %+v", p)
	}
}
