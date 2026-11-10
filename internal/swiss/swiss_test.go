package swiss

import (
	"fmt"
	"math"
	"testing"
)

func teams(n int) []Team {
	out := make([]Team, n)
	for i := range out {
		out[i] = Team{ID: int64(i + 1), Seed: i + 1}
	}
	return out
}

func done(round int, a, b int64, ga, gb int) Match {
	return Match{Round: round, A: a, B: b, GamesA: ga, GamesB: gb, Done: true}
}

func bye(round int, a int64) Match { return Match{Round: round, A: a, Done: true} }

func near(a, b float64) bool { return math.Abs(a-b) < eps }

func byID(st []Standing) map[int64]Standing {
	m := map[int64]Standing{}
	for _, s := range st {
		m[s.ID] = s
	}
	return m
}

func order(st []Standing) string {
	ids := make([]int64, len(st))
	for i, s := range st {
		ids[i] = s.ID
	}
	return fmt.Sprint(ids)
}

// Four teams, two rounds; every number below is worked out by hand:
//
//	R1: 1–2 4:2, 3–4 3:3   R2: 1–3 2:4, 2–4 6:0
//	points 1: 3, 2: 3, 3: 4, 4: 1
//	MW%  1: 3/6, 2: 3/6, 3: 4/6, 4: 1/6 → 1/3 (floor)
//	GW%  1: 6/12, 2: 8/12, 3: 7/12, 4: 3/12 → 1/3 (floor)
func TestStandingsTiebreakers(t *testing.T) {
	st := Standings(teams(4), []Match{
		done(1, 1, 2, 4, 2), done(1, 3, 4, 3, 3),
		done(2, 1, 3, 2, 4), done(2, 2, 4, 6, 0),
	})
	if got := order(st); got != "[3 1 2 4]" {
		t.Fatalf("order = %s, want [3 1 2 4]", got)
	}
	want := map[int64]struct {
		rank, mp, w, d, l int
		omw, gw, ogw      float64
	}{
		3: {1, 4, 1, 1, 0, (1.0/3 + 0.5) / 2, 7.0 / 12, (1.0/3 + 0.5) / 2},
		1: {2, 3, 1, 0, 1, (0.5 + 4.0/6) / 2, 0.5, (8.0/12 + 7.0/12) / 2},
		2: {3, 3, 1, 0, 1, (0.5 + 1.0/3) / 2, 8.0 / 12, (0.5 + 1.0/3) / 2},
		4: {4, 1, 0, 1, 1, (4.0/6 + 0.5) / 2, 1.0 / 3, (7.0/12 + 8.0/12) / 2},
	}
	for id, s := range byID(st) {
		w := want[id]
		if s.Rank != w.rank || s.MatchPoints != w.mp || s.Wins != w.w || s.Draws != w.d || s.Losses != w.l || s.Played != 2 {
			t.Errorf("team %d = %+v, want %+v", id, s, w)
		}
		if !near(s.OMW, w.omw) || !near(s.GW, w.gw) || !near(s.OGW, w.ogw) {
			t.Errorf("team %d: OMW %.6f GW %.6f OGW %.6f, want %.6f %.6f %.6f", id, s.OMW, s.GW, s.OGW, w.omw, w.gw, w.ogw)
		}
	}
}

// A bye is a won match worth 3 points, but neither the team's own nor its
// opponents' percentages count it.
func TestStandingsByeCountsAsWinButNotInPercentages(t *testing.T) {
	st := Standings(teams(3), []Match{done(1, 1, 2, 4, 2), bye(1, 3)})
	if got := order(st); got != "[1 3 2]" {
		t.Fatalf("order = %s, want [1 3 2]", got)
	}
	s := byID(st)
	if c := s[3]; c.MatchPoints != 3 || c.Wins != 1 || c.Byes != 1 || c.Played != 1 || c.OMW != 0 || !near(c.GW, 1.0/3) || c.OGW != 0 {
		t.Errorf("bye team = %+v", c)
	}
	if a := s[1]; !near(a.OMW, 1.0/3) || !near(a.GW, 4.0/6) || !near(a.OGW, 1.0/3) {
		t.Errorf("winner = %+v", a)
	}
	if b := s[2]; !near(b.OMW, 1) || !near(b.GW, 1.0/3) || !near(b.OGW, 4.0/6) {
		t.Errorf("loser = %+v", b)
	}
}

func TestStandingsIntentionalDrawAndPendingMatches(t *testing.T) {
	st := byID(Standings(teams(2), []Match{
		done(1, 1, 2, 0, 0),
		{Round: 2, A: 1, B: 2, GamesA: 6},
	}))
	if len(st) != 2 {
		t.Fatalf("standings = %+v", st)
	}
	for id, s := range st {
		if s.MatchPoints != 1 || s.Draws != 1 || s.Played != 1 || s.GamesPlayed != 0 || !near(s.GW, 1.0/3) || !near(s.OMW, 1.0/3) {
			t.Errorf("team %d = %+v, want one drawn match without games", id, s)
		}
	}
}

func TestStandingsKeepDroppedTeams(t *testing.T) {
	ts := teams(3)
	ts[0].Dropped = true
	st := byID(Standings(ts, []Match{done(1, 1, 2, 6, 0), bye(1, 3)}))
	if s := st[1]; !s.Dropped || s.MatchPoints != 3 || s.Rank != 1 {
		t.Errorf("dropped team = %+v, want it ranked with its points", s)
	}
}

func pairs(ps []Pairing) string { return fmt.Sprint(ps) }

func TestPairFirstRoundBySeedWithByeToTheLowest(t *testing.T) {
	ps, err := Pair(teams(5), nil)
	if err != nil || pairs(ps) != "[{1 2} {3 4} {5 0}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

func TestPairAvoidsRematches(t *testing.T) {
	ps, err := Pair(teams(4), []Match{done(1, 1, 2, 3, 3), done(1, 3, 4, 3, 3)})
	if err != nil || pairs(ps) != "[{1 3} {2 4}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

// With everything drawn the order stays by seed. Pairing 1–4 and then 2–3
// leaves 5–6, a rematch, so the pairing has to back up and take 2–6.
func TestPairBacktracks(t *testing.T) {
	ps, err := Pair(teams(6), []Match{
		done(1, 1, 2, 3, 3), done(1, 3, 4, 3, 3), done(1, 5, 6, 3, 3),
		done(2, 1, 3, 3, 3), done(2, 2, 5, 3, 3), done(2, 4, 6, 3, 3),
	})
	if err != nil || pairs(ps) != "[{1 4} {2 6} {3 5}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

func TestPairFloatsDown(t *testing.T) {
	// 1 and 3 won, 2 and 4 lost: the winners meet, the losers meet.
	ps, err := Pair(teams(4), []Match{done(1, 1, 2, 4, 2), done(1, 3, 4, 4, 2)})
	if err != nil || pairs(ps) != "[{1 3} {2 4}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
	// Three teams on 3 points: the lowest of them floats down to the 0-point team.
	ps, err = Pair(teams(6), []Match{done(1, 1, 2, 4, 2), done(1, 3, 4, 4, 2), done(1, 5, 6, 2, 4)})
	if err != nil || len(ps) != 3 || ps[0] != (Pairing{1, 3}) {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

// Worked out by hand: after two rounds the order is 1, 2, 3, 5, 4. 4 and 5
// had their byes, so 3 gets this one; 1–2 is a rematch, so 1 meets 5.
func TestPairByeSkipsTeamsThatHadOne(t *testing.T) {
	history := []Match{
		done(1, 1, 2, 4, 2), done(1, 3, 4, 4, 2), bye(1, 5),
		done(2, 1, 3, 4, 2), done(2, 5, 2, 0, 6), bye(2, 4),
	}
	if got := order(Standings(teams(5), history)); got != "[1 2 3 5 4]" {
		t.Fatalf("standings = %s", got)
	}
	ps, err := Pair(teams(5), history)
	if err != nil || pairs(ps) != "[{1 5} {2 4} {3 0}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

func TestPairLeavesOutDroppedTeams(t *testing.T) {
	ts := teams(4)
	ts[1].Dropped = true
	ps, err := Pair(ts, nil)
	if err != nil || pairs(ps) != "[{1 3} {4 0}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

func TestPairRematchesOnlyWhenThereIsNoOtherWay(t *testing.T) {
	ps, err := Pair(teams(2), []Match{done(1, 1, 2, 4, 2)})
	if err != nil || pairs(ps) != "[{1 2}]" {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}

func TestPairNobody(t *testing.T) {
	if ps, err := Pair(nil, nil); err != ErrNoTeams || ps != nil {
		t.Fatalf("Pair = %v, %v", ps, err)
	}
}
