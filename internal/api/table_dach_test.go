package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// A dach2027 table counts a single-team no-show as 3 points, 4–0 matches and
// 8–0 games for the present team, without any table, player result or ELO.
func TestTableDACH2027NoShowAndTies(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, `
		INSERT INTO accounts (id, email) VALUES (100, 'a@x.test');
		INSERT INTO account_roles (account_id, role) VALUES (100, 'admin');
		INSERT INTO seasons (id, name, starts_on, is_current, start_elo, k_factor, competition_format)
			VALUES (4, 'Saison 4', '2027-02-15', 1, 1000, 20, 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'bears', 'Bears'), (3, 'ducks', 'Ducks'),
			(4, 'foxes', 'Foxes'), (5, 'owls', 'Owls'), (6, 'wolves', 'Wolves');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 1), (4, 4, 1), (4, 5, 2), (4, 6, 2);
		INSERT INTO players (id, slug, name) VALUES (11, 'p11', 'P11'), (12, 'p12', 'P12'), (13, 'p13', 'P13'), (14, 'p14', 'P14'),
			(21, 'p21', 'P21'), (22, 'p22', 'P22'), (23, 'p23', 'P23'), (24, 'p24', 'P24'), (31, 'p31', 'P31'), (41, 'p41', 'P41'), (42, 'p42', 'P42'), (43, 'p43', 'P43'), (44, 'p44', 'P44');
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (4, 11, 1), (4, 12, 1), (4, 13, 1), (4, 14, 1),
			(4, 21, 2), (4, 22, 2), (4, 23, 2), (4, 24, 2), (4, 31, 3), (4, 41, 4), (4, 42, 4), (4, 43, 4), (4, 44, 4);
		INSERT INTO matchdays (id, season_id, no) VALUES (41, 4, 1);
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(1, 4, 41, 'regular', 1, 2, '2027-02-16T19:00:00Z'),
			(2, 4, 41, 'regular', 3, 4, '2027-02-16T19:00:00Z'),
			(3, 4, 41, 'regular', 2, 4, '2027-02-17T19:00:00Z');`)
	ctx := context.Background()
	for _, p := range []store.DachPublication{
		{MatchID: 1, Source: store.DachFromAdmin, Reason: "Test", By: ptrTo(int64(100)),
			Tables: []store.DachTable{dachBo3(1, 11, 21, "aa", "a"), dachBo3(2, 12, 22, "aa", "a"), dachBo3(3, 13, 23, "aa", "a"),
				dachBo3(4, 14, 24, "bb", "b")}},
		{MatchID: 2, Source: store.DachFromAdmin, Reason: "Test", By: ptrTo(int64(100)), NoShow: "b"},
		{MatchID: 3, Source: store.DachFromAdmin, Reason: "Test", By: ptrTo(int64(100)),
			Tables: []store.DachTable{dachBo3(1, 21, 41, "aa", "a"), dachBo3(2, 22, 42, "aa", "a"), dachBo3(3, 23, 43, "aa", "a"),
				{No: 4, PlayerA: ptrTo(int64(24)), PlayerB: ptrTo(int64(44)), Outcome: "a", Forfeit: "b"}}},
	} {
		if _, err := s.PublishDachResult(ctx, p); err != nil {
			t.Fatalf("match %d: %v", p.MatchID, err)
		}
	}

	resp := getJSON[tableResponse](t, a, "/api/table/1")
	if resp.Format != "dach2027" || fmt.Sprint(resp.Divisions) != "[1 2]" {
		t.Fatalf("format %q divisions %v", resp.Format, resp.Divisions)
	}
	// The table foxes conceded at 0–0 counts 2–0 for the bears: nothing is held.
	if len(resp.Held) != 0 {
		t.Errorf("held %+v", resp.Held)
	}
	var got []string
	for _, r := range resp.Rows {
		if r.DachColumns == nil {
			t.Fatalf("%s without dach columns", r.Slug)
		}
		got = append(got, fmt.Sprintf("%d %s %dP %d-%d-%d m%d:%d/%d %+d g%d:%d %+d ns%d %v", r.Rank, r.Slug, r.Points, r.Wins, r.Draws, r.Losses,
			r.MatchWins, r.MatchLosses, r.MatchDraws, r.MatchDiff, r.GameWins, r.GameLosses, r.GameDiff, r.NoShows, r.Unresolved))
	}
	want := []string{
		"1 ducks 3P 1-0-0 m4:0/0 +4 g8:0 +8 ns0 false",
		"2 crows 3P 1-0-0 m3:1/0 +2 g6:2 +4 ns0 false",
		"3 bears 3P 1-0-1 m5:3/0 +2 g10:6 +4 ns0 false",
		"4 foxes 0P 0-0-2 m0:8/0 -8 g0:16 -16 ns1 false",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	div2 := getJSON[tableResponse](t, a, "/api/table/2").Rows
	if len(div2) != 2 || div2[0].Rank != 1 || div2[1].Rank != 1 || div2[0].Unresolved || div2[1].Unresolved {
		t.Errorf("teams that have not played share the rank without a case for the league: %+v", div2)
	}
	if p := resp.Policy; p == nil || p.NoShow == nil || *p.NoShow != (noShowPolicy{Matches: 4, Games: 8, Provisional: true}) {
		t.Errorf("policy %+v", p)
	}

	elo := getJSON[eloResponse](t, a, "/api/public/elo")
	for _, d := range elo.Divisions {
		for _, p := range d.Players {
			if (p.TeamSlug == "ducks" && p.Games > 0) || (p.TeamSlug == "foxes" && p.Games > 1) {
				t.Errorf("the no-show rated a player: %+v", p)
			}
		}
	}
}

func TestTableLegacyKeepsItsShape(t *testing.T) {
	a := seededAPI(t)
	rec := get(t, a, "/api/table/1")
	body := rec.Body.String()
	for _, field := range []string{"matchDiff", "gameDiff", "unresolved", "noShows", "held"} {
		if strings.Contains(body, `"`+field+`"`) {
			t.Errorf("legacy table has %q", field)
		}
	}
	if resp := getJSON[tableResponse](t, a, "/api/table/1"); resp.Format != "legacy" || len(resp.Rows) == 0 {
		t.Errorf("format %q, %d rows", resp.Format, len(resp.Rows))
	}
}

// Drawn tables count as match draws, and an unresolved tie across a zone
// boundary shows no zone for any of its teams.
func TestTableDACH2027DrawnTablesAndBoundaryTie(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, `
		INSERT INTO accounts (id, email) VALUES (100, 'a@x.test');
		INSERT INTO account_roles (account_id, role) VALUES (100, 'admin');
		INSERT INTO seasons (id, name, starts_on, is_current, start_elo, k_factor, competition_format)
			VALUES (4, 'Saison 4', '2027-02-15', 1, 1000, 20, 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'bears', 'Bears'), (3, 'ducks', 'Ducks'), (4, 'foxes', 'Foxes');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 1), (4, 4, 1);
		INSERT INTO players (id, slug, name) VALUES (11, 'p11', 'P11'), (12, 'p12', 'P12'), (13, 'p13', 'P13'), (14, 'p14', 'P14'),
			(21, 'p21', 'P21'), (22, 'p22', 'P22'), (23, 'p23', 'P23'), (24, 'p24', 'P24'),
			(31, 'p31', 'P31'), (32, 'p32', 'P32'), (33, 'p33', 'P33'), (34, 'p34', 'P34'),
			(41, 'p41', 'P41'), (42, 'p42', 'P42'), (43, 'p43', 'P43'), (44, 'p44', 'P44');
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (4, 11, 1), (4, 12, 1), (4, 13, 1), (4, 14, 1),
			(4, 21, 2), (4, 22, 2), (4, 23, 2), (4, 24, 2), (4, 31, 3), (4, 32, 3), (4, 33, 3), (4, 34, 3),
			(4, 41, 4), (4, 42, 4), (4, 43, 4), (4, 44, 4);
		INSERT INTO matchdays (id, season_id, no) VALUES (41, 4, 1);
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(1, 4, 41, 'regular', 1, 2, '2027-02-16T19:00:00Z'),
			(2, 4, 41, 'regular', 3, 4, '2027-02-16T19:00:00Z');`)
	ctx := context.Background()
	for _, p := range []store.DachPublication{
		{MatchID: 1, Source: store.DachFromAdmin, Reason: "Test", By: ptrTo(int64(100)),
			Tables: []store.DachTable{dachBo3(1, 11, 21, "aa", "a"), dachBo3(2, 12, 22, "aa", "a"), dachBo3(3, 13, 23, "bb", "b"),
				dachBo3(4, 14, 24, "ab", "draw")}},
		{MatchID: 2, Source: store.DachFromAdmin, Reason: "Test", By: ptrTo(int64(100)),
			Tables: []store.DachTable{dachBo3(1, 31, 41, "ab", "draw"), dachBo3(2, 32, 42, "ab", "draw"), dachBo3(3, 33, 43, "ab", "draw"),
				dachBo3(4, 34, 44, "ab", "draw")}},
	} {
		if _, err := s.PublishDachResult(ctx, p); err != nil {
			t.Fatalf("match %d: %v", p.MatchID, err)
		}
	}

	var got []string
	for _, r := range getJSON[tableResponse](t, a, "/api/table/1").Rows {
		got = append(got, fmt.Sprintf("%d %s %dP %d-%d-%d m%d-%d-%d %v %v %q", r.Rank, r.Slug, r.Points, r.Wins, r.Draws, r.Losses,
			r.MatchWins, r.MatchDraws, r.MatchLosses, r.Unresolved, r.Playoffs, r.Move))
	}
	want := []string{
		`1 crows 3P 1-0-0 m2-1-1 false true ""`,
		`2 ducks 1P 0-1-0 m0-4-0 true false ""`,
		`2 foxes 1P 0-1-0 m0-4-0 true false ""`,
		`4 bears 0P 0-0-1 m1-1-2 false true "out"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDachZonesTieGroups(t *testing.T) {
	rows := func(ranks []int, unresolved func(i int) bool) []league.DuelRow {
		out := make([]league.DuelRow, len(ranks))
		for i, rank := range ranks {
			out[i].Rank, out[i].Unresolved = rank, unresolved(i)
		}
		return out
	}
	describe := func(zones []league.Zone) string {
		var parts []string
		for _, z := range zones {
			s := string(z.Move)
			if z.Playoffs {
				s = "P" + s
			}
			if s == "" {
				s = "-"
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, " ")
	}
	twelve := func(set map[int]int) []int {
		ranks := make([]int, 12)
		for i := range ranks {
			ranks[i] = i + 1
			if r, ok := set[i]; ok {
				ranks[i] = r
			}
		}
		return ranks
	}
	for _, tc := range []struct {
		name       string
		ranks      []int
		unresolved func(i int) bool
		want       string
	}{
		{"open tie on 4 and 5", twelve(map[int]int{4: 4}), func(i int) bool { return i == 3 || i == 4 },
			"P P P - - - - - - relegation down down"},
		{"open tie on 3 to 5", twelve(map[int]int{3: 3, 4: 3}), func(i int) bool { return i >= 2 && i <= 4 },
			"P P - - - - - - - relegation down down"},
		{"open tie inside the playoffs", twelve(map[int]int{1: 1}), func(i int) bool { return i <= 1 },
			"P P P P - - - - - relegation down down"},
		{"head to head settled 4 and 5", twelve(nil), func(int) bool { return false },
			"P P P P - - - - - relegation down down"},
		{"open tie on 10 and 11", twelve(map[int]int{10: 10}), func(i int) bool { return i == 9 || i == 10 },
			"P P P P - - - - - - - down"},
		{"nobody has played", make12(1), func(int) bool { return true },
			"- - - - - - - - - - - -"},
	} {
		got := describe(dachZones(rows(tc.ranks, tc.unresolved), 1, 2))
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func make12(rank int) []int {
	ranks := make([]int, 12)
	for i := range ranks {
		ranks[i] = rank
	}
	return ranks
}
