package elo

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestReplayByHand(t *testing.T) {
	cfg := Config{Start: 1200, K: 32}
	r := Replay(cfg, []Game{
		{A: 1, B: 2, Score: 1},   // equal ratings: 1 gains 16
		{A: 1, B: 3, Score: 0.5}, // 1216 vs 1200 draw: E = 1/(1+10^(-16/400))
		{A: 2, B: 3, Score: 0},
	})
	e := 1 / (1 + math.Pow(10, -16.0/400))
	want1 := 1216 + 32*(0.5-e)
	want3 := 1200 - 32*(0.5-e)
	e23 := 1 / (1 + math.Pow(10, (want3-1184)/400))
	if got := r[1]; !near(got.Rating, want1) || !near(got.Peak, 1216) || got.Games != 2 || got.Wins != 1 || got.Draws != 1 {
		t.Errorf("player 1 = %+v, want rating %v, peak 1216", *got, want1)
	}
	if got := r[2]; !near(got.Rating, 1184-32*e23) || got.Peak != 1200 || got.Losses != 2 {
		t.Errorf("player 2 = %+v", *got)
	}
	if got := r[3]; !near(got.Rating, want3+32*e23) || got.Wins != 1 || got.Draws != 1 || got.Games != 2 {
		t.Errorf("player 3 = %+v", *got)
	}
}

func TestReplayIsZeroSum(t *testing.T) {
	games := []Game{{1, 2, 1}, {2, 3, 0.5}, {3, 1, 1}, {1, 2, 0}, {4, 1, 1}}
	sum := 0.0
	for _, r := range Replay(Config{Start: 1000, K: 24}, games) {
		sum += r.Rating
	}
	if !near(sum, 4000) {
		t.Fatalf("ratings sum to %v, want 4000", sum)
	}
}

func TestReplayOrderMatters(t *testing.T) {
	cfg := Config{Start: 1200, K: 32}
	ab := Replay(cfg, []Game{{1, 2, 1}, {1, 3, 1}})
	ba := Replay(cfg, []Game{{1, 3, 1}, {1, 2, 1}})
	if near(ab[2].Rating, ba[2].Rating) {
		t.Fatal("the order of games should change the ratings")
	}
}
