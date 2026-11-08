package league

import (
	"slices"
	"strings"
	"testing"
)

func teams(slugs ...string) []Team {
	out := make([]Team, 0, len(slugs))
	for _, s := range slugs {
		out = append(out, Team{Slug: s, Name: strings.ToUpper(s[:1]) + s[1:]})
	}
	return out
}

func order(rows []StandingRow) string {
	var s []string
	for _, r := range rows {
		s = append(s, r.Team.Slug)
	}
	return strings.Join(s, " ")
}

func ranks(rows []StandingRow) []int {
	var out []int
	for _, r := range rows {
		out = append(out, r.Rank)
	}
	return out
}

func TestComputeStandings(t *testing.T) {
	results := []MatchResult{
		{"a", "b", 4, 2},
		{"c", "d", 3, 3},
		{"a", "c", 2, 4},
		{"b", "d", 5, 1},
		{"x", "a", 6, 0},
	}
	got := ComputeStandings(teams("a", "b", "c", "d"), results)

	want := []struct {
		slug                  string
		rank, points, w, d, l int
		gameWins, gameLosses  int
	}{
		{"c", 1, 4, 1, 1, 0, 7, 5},
		{"b", 2, 3, 1, 0, 1, 7, 5},
		{"a", 3, 3, 1, 0, 1, 6, 6},
		{"d", 4, 1, 0, 1, 1, 4, 8},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Team.Slug != w.slug || g.Rank != w.rank || g.Points != w.points ||
			g.Wins != w.w || g.Draws != w.d || g.Losses != w.l ||
			g.GameWins != w.gameWins || g.GameLosses != w.gameLosses {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestComputeStandingsSharedRank(t *testing.T) {
	got := ComputeStandings(teams("b", "a", "c"), []MatchResult{{"a", "b", 3, 3}})
	if order(got) != "a b c" {
		t.Fatalf("order = %s, want tied teams by name", order(got))
	}
	if !slices.Equal(ranks(got), []int{1, 1, 3}) {
		t.Errorf("ranks = %v, want 1 1 3", ranks(got))
	}
}

func TestHeadToHeadBeatsGamesWon(t *testing.T) {
	// a and b end on 3 points and +0; b has won more games, but a won their match.
	got := ComputeStandings(teams("a", "b", "c", "d"), []MatchResult{
		{"a", "b", 4, 2},
		{"c", "a", 3, 1},
		{"b", "c", 4, 2},
		{"c", "d", 6, 0},
	})
	if order(got) != "c a b d" || !slices.Equal(ranks(got), []int{1, 2, 3, 4}) {
		t.Errorf("order = %s ranks %v, want c a b d ranked 1 2 3 4", order(got), ranks(got))
	}
	if a, b := got[1], got[2]; a.Points != b.Points || a.GameDiff() != b.GameDiff() || a.GameWins >= b.GameWins {
		t.Fatalf("setup: a = %+v, b = %+v", a, b)
	}
}

func TestHeadToHeadMiniTableForThreeTeams(t *testing.T) {
	// a, b and c all end on 7 points and +4. Among themselves a has 4 points, c 2 and
	// b 1, the reverse of their games won.
	results := []MatchResult{
		{"a", "b", 4, 2}, {"a", "c", 3, 3}, {"b", "c", 3, 3},
		{"a", "d", 4, 2},
		{"b", "d", 4, 2}, {"b", "e", 5, 1},
		{"c", "d", 5, 1}, {"c", "e", 3, 3}, {"c", "f", 3, 3},
	}
	got := ComputeStandings(teams("a", "b", "c", "d", "e", "f"), results)
	for _, r := range got[:3] {
		if r.Points != 7 || r.GameDiff() != 4 {
			t.Fatalf("setup: %s has %d points, %+d", r.Team.Slug, r.Points, r.GameDiff())
		}
	}
	if order(got) != "a c b f e d" || !slices.Equal(ranks(got)[:3], []int{1, 2, 3}) {
		t.Errorf("order = %s ranks %v, want a c b f e d ranked 1 2 3 …", order(got), ranks(got))
	}
}

func TestGamesWonBreakTiesAfterHeadToHead(t *testing.T) {
	// Level on points and difference without having played each other: the original
	// then ranks by games won.
	got := ComputeStandings(teams("a", "b", "c", "d"), []MatchResult{{"a", "c", 2, 2}, {"b", "d", 3, 3}})
	if order(got) != "b d a c" || !slices.Equal(ranks(got), []int{1, 1, 3, 3}) {
		t.Errorf("order = %s ranks %v, want b d a c ranked 1 1 3 3", order(got), ranks(got))
	}
}

func TestFormShowsTheLastFiveInOrder(t *testing.T) {
	var results []MatchResult
	for _, score := range [][2]int{{6, 0}, {0, 6}, {3, 3}, {4, 2}, {4, 2}, {2, 4}} {
		results = append(results, MatchResult{"a", "b", score[0], score[1]})
	}
	got := ComputeStandings(teams("a", "b", "c"), results)
	form := map[string]string{}
	for _, r := range got {
		var s string
		for _, f := range r.Form {
			s += string(f)
		}
		form[r.Team.Slug] = s
		if r.Form == nil {
			t.Errorf("%s form is nil, want an empty list", r.Team.Slug)
		}
	}
	if form["a"] != "LDWWL" || form["b"] != "WDLLW" || form["c"] != "" {
		t.Errorf("form = %v", form)
	}
}

func TestPointDeductionsLowerPointsAndRank(t *testing.T) {
	// a wins both its matches and leads b by three points; four points off put it below b.
	ts := teams("a", "b", "c")
	ts[0].Deduction = 4
	got := ComputeStandings(ts, []MatchResult{{"a", "b", 4, 2}, {"b", "c", 4, 2}, {"a", "c", 4, 2}})
	if order(got) != "b a c" {
		t.Fatalf("order = %s, want b a c", order(got))
	}
	if b, a := got[0], got[1]; b.Points != 3 || b.PointDeduction != 0 || a.Points != 2 || a.PointDeduction != 4 || a.Wins != 2 {
		t.Errorf("b = %+v, a = %+v; want a on 6 - 4 = 2 points", b, a)
	}
}
