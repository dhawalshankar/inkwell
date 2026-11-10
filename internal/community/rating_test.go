package community

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestReplayByPlacement(t *testing.T) {
	ratings, deltas := Replay([]Event{
		{ID: 1, At: "2026-10-01T17:00:00Z", Category: "locals", Counted: true, Results: []Result{{Player: 1, Place: 1}, {Player: 2, Place: 2}}},
		{ID: 2, At: "2026-10-08T17:00:00Z", Category: "setchamps", Counted: true, Results: []Result{
			{Player: 1, Place: 2}, {Player: 2, Place: 1}, {Player: 3, Place: 2},
		}},
		{ID: 3, At: "2026-10-09T17:00:00Z", Category: "locals", Counted: false, Results: []Result{{Player: 1, Place: 1}, {Player: 3, Place: 2}}},
		{ID: 4, At: "2026-10-10T17:00:00Z", Category: "locals", Counted: true, Results: []Result{{Player: 3, Place: 1}}},
	})
	// Event 1: equal ratings, the winner takes K/2 from the other.
	if d := deltas[1]; !near(d[1], 16) || !near(d[2], -16) {
		t.Fatalf("event 1 deltas = %v", d)
	}
	// Event 2 counts 1.5×; each player meets the two others, averaged.
	e := func(a, b float64) float64 { return 1 / (1 + math.Pow(10, (b-a)/400)) }
	k := 32 * 1.5
	d1 := k * ((0 - e(1016, 984)) + (0.5 - e(1016, 1000))) / 2
	d2 := k * ((1 - e(984, 1016)) + (1 - e(984, 1000))) / 2
	d3 := k * ((0 - e(1000, 984)) + (0.5 - e(1000, 1016))) / 2
	if d := deltas[2]; !near(d[1], d1) || !near(d[2], d2) || !near(d[3], d3) {
		t.Fatalf("event 2 deltas = %v, want %v %v %v", d, d1, d2, d3)
	}
	if _, ok := deltas[3]; ok {
		t.Fatal("an uncounted event changed ratings")
	}
	if _, ok := deltas[4]; ok {
		t.Fatal("an event with one player changed ratings")
	}
	r1 := ratings[1]
	if !near(r1.Elo, 1016+d1) || !near(r1.Peak, 1016) || r1.PeakAt != "2026-10-01T17:00:00Z" || r1.Events != 2 {
		t.Fatalf("player 1 = %+v", *r1)
	}
	if r3 := ratings[3]; r3.Events != 2 || !near(r3.Elo, 1000+d3) || r3.Last != "2026-10-10T17:00:00Z" {
		t.Fatalf("player 3 = %+v", *r3)
	}
}

func TestTiers(t *testing.T) {
	for _, tc := range []struct {
		elo  float64
		want string
	}{{1250, "master"}, {1200, "master"}, {1199.9, "diamond"}, {1100, "platinum"}, {1050, "gold"}, {1000, "silver"}, {999, "bronze"}} {
		if got := TierFor(tc.elo).Key; got != tc.want {
			t.Errorf("TierFor(%v) = %s, want %s", tc.elo, got, tc.want)
		}
	}
	if Factor("worlds") != 4 || Factor("nope") != 1 {
		t.Fatal("factors")
	}
}
