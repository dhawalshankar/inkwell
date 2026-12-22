package league

import (
	"fmt"
	"strings"
	"testing"
)

func zones(r Rules, division, lowest, n int) string {
	var s []string
	for pos := 1; pos <= n; pos++ {
		z := r.Zone(division, lowest, pos, n)
		cell := string(z.Move)
		if z.Playoffs {
			cell = "P" + cell
		}
		if cell == "" {
			cell = "-"
		}
		s = append(s, cell)
	}
	return strings.Join(s, " ")
}

func TestZones(t *testing.T) {
	for _, tc := range []struct {
		rules            Rules
		division, lowest int
		want             string
	}{
		// Old model (§2.4 (3)): #10 down, #9 relegation; Div 2 #1 up, #2 relegation, #9 qualifier relegation, #10 out.
		{Rules{2, 1, false}, 1, 2, "P P P P - - - - relegation down"},
		{Rules{2, 1, false}, 2, 2, "Pup Prelegation P P - - - - qualifier_relegation out"},
		// Saison 3 model (§2.4 (4)-(5)), playoffs only in Division 1.
		{Rules{1, 2, false}, 1, 2, "P P P P - - - relegation down down"},
		{Rules{1, 2, false}, 2, 2, "up up relegation - - - - qualifier_relegation out out"},
		{Rules{1, 2, false}, 1, 1, "P P P P - - - qualifier_relegation out out"},
		// Into Saison 4 (season-4.md §2): only #10 plays relegation, nobody goes down directly.
		{Rules{1, 2, true}, 1, 2, "P P P P - - - - - relegation"},
		{Rules{1, 2, true}, 2, 2, "up up relegation - - - - - - qualifier_relegation"},
	} {
		if got := zones(tc.rules, tc.division, tc.lowest, 10); got != tc.want {
			t.Errorf("%+v division %d of %d:\n got %s\nwant %s", tc.rules, tc.division, tc.lowest, got, tc.want)
		}
	}
}

func rows(prefix string, n int) []StandingRow {
	out := make([]StandingRow, n)
	for i := range out {
		out[i] = StandingRow{Rank: i + 1, Team: Team{Slug: fmt.Sprintf("%s%d", prefix, i+1)}}
	}
	return out
}

func slugs(rows []StandingRow) string {
	var s []string
	for _, r := range rows {
		s = append(s, r.Team.Slug)
	}
	return strings.Join(s, " ")
}

func TestPlanRelegation(t *testing.T) {
	old := Rules{DirectMoves: 1}.PlanRelegation(rows("a", 10), rows("b", 10))
	if slugs(old.Down) != "a10" || slugs(old.Up) != "b1" || slugs(old.Out) != "b10" ||
		old.RelegationUpper.Team.Slug != "a9" || old.RelegationLower.Team.Slug != "b2" ||
		old.QualifierRelegation.Team.Slug != "b9" {
		t.Errorf("old model = %+v", old)
	}
	s3 := Rules{DirectMoves: 2}.PlanRelegation(rows("a", 10), rows("b", 10))
	if slugs(s3.Down) != "a9 a10" || slugs(s3.Up) != "b1 b2" || slugs(s3.Out) != "b9 b10" ||
		s3.RelegationUpper.Team.Slug != "a8" || s3.RelegationLower.Team.Slug != "b3" ||
		s3.QualifierRelegation.Team.Slug != "b8" {
		t.Errorf("Saison 3 model = %+v", s3)
	}
	s4 := Rules{DirectMoves: 2, Expansion: true}.PlanRelegation(rows("a", 10), rows("b", 10))
	if len(s4.Down)+len(s4.Out) != 0 || slugs(s4.Up) != "b1 b2" || s4.RelegationUpper.Team.Slug != "a10" ||
		s4.RelegationLower.Team.Slug != "b3" || s4.QualifierRelegation.Team.Slug != "b10" {
		t.Errorf("expansion = %+v", s4)
	}
	short := Rules{DirectMoves: 2}.PlanRelegation(rows("a", 2), rows("b", 1))
	if slugs(short.Down) != "a1 a2" || short.RelegationUpper != nil || short.RelegationLower != nil || short.QualifierRelegation != nil {
		t.Errorf("short tables = %+v", short)
	}
}

func TestKnockoutWinner(t *testing.T) {
	for _, tc := range []struct {
		a, b int
		want string
	}{{4, 3, "a"}, {3, 4, "b"}, {3, 3, ""}, {0, 6, "b"}} {
		if got := KnockoutWinner(tc.a, tc.b); got != tc.want {
			t.Errorf("KnockoutWinner(%d, %d) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}
