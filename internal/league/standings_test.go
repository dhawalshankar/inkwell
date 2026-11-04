package league

import "testing"

func TestComputeStandings(t *testing.T) {
	teams := []Team{{"a", "Alpha"}, {"b", "Bravo"}, {"c", "Charlie"}, {"d", "Delta"}}
	results := []MatchResult{
		{"a", "b", 4, 2},
		{"c", "d", 3, 3},
		{"a", "c", 2, 4},
		{"b", "d", 5, 1},
		{"x", "a", 6, 0},
	}
	got := ComputeStandings(teams, results)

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
	teams := []Team{{"b", "Bravo"}, {"a", "Alpha"}, {"c", "Charlie"}}
	got := ComputeStandings(teams, []MatchResult{{"a", "b", 3, 3}})
	if got[0].Team.Slug != "a" || got[1].Team.Slug != "b" {
		t.Fatalf("tied teams not sorted by name: %+v", got)
	}
	if got[0].Rank != 1 || got[1].Rank != 1 || got[2].Rank != 3 {
		t.Errorf("ranks = %d, %d, %d; want 1, 1, 3", got[0].Rank, got[1].Rank, got[2].Rank)
	}
}

func TestComputeStandingsGameWinsBreakTies(t *testing.T) {
	teams := []Team{{"a", "Alpha"}, {"b", "Bravo"}, {"c", "Charlie"}, {"d", "Delta"}}
	got := ComputeStandings(teams, []MatchResult{{"a", "c", 2, 2}, {"b", "d", 3, 3}})
	if got[0].Team.Slug != "b" || got[1].Team.Slug != "d" || got[0].Rank != 1 || got[2].Rank != 3 {
		t.Errorf("order = %s %s %s %s, want b d a c with b/d sharing rank 1",
			got[0].Team.Slug, got[1].Team.Slug, got[2].Team.Slug, got[3].Team.Slug)
	}
}
