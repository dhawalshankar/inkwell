package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"inkwell/internal/league"
)

// dachTransitionFixture is a dach2027 Saison 4 of two 12-team divisions with
// every regular duel published, the lower number winning 3–1 so team cN
// finishes N in Liga 1 and dN in Liga 2, an empty dach2027 Saison 5, and
// qualifier teams r1–r5 that play neither.
func dachTransitionFixture(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 'dach2027')")
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (5, 'Saison 5', '2028-02-15', 'dach2027')")
	mustExec(t, s, "INSERT INTO matchdays (id, season_id, no) VALUES (1, 4, 1)")
	mustExec(t, s, "INSERT INTO players (id, slug, name) VALUES (1, 'pa', 'PA'), (2, 'pb', 'PB')")
	id := 0
	for _, prefix := range []string{"c", "d", "r"} {
		n := 12
		if prefix == "r" {
			n = 5
		}
		for i := 1; i <= n; i++ {
			id++
			mustExec(t, s, "INSERT INTO teams (id, slug, name) VALUES (?, ?, ?)", id, fmt.Sprintf("%s%d", prefix, i), fmt.Sprintf("Team %s%d", prefix, i))
			if prefix != "r" {
				division := 1
				if prefix == "d" {
					division = 2
				}
				mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (4, ?, ?)", id, division)
			}
		}
	}
	for base := 0; base <= 12; base += 12 {
		for i := 1; i <= 12; i++ {
			for j := i + 1; j <= 12; j++ {
				dachDuelResult(t, s, base+i, base+j, "aaab")
			}
		}
	}
	return s
}

// dachDuelResult publishes a's regular duel against b, one table per letter,
// "a" or "b" winning it 2–0.
func dachDuelResult(t *testing.T, s *Store, a, b int, tables string) {
	t.Helper()
	var match int64
	if err := s.db.QueryRow(`INSERT INTO matches (season_id, matchday_id, stage, team_a, team_b) VALUES (4, 1, 'regular', ?, ?)
		RETURNING id`, a, b).Scan(&match); err != nil {
		t.Fatal(err)
	}
	var result int64
	if err := s.db.QueryRow(`INSERT INTO dach_results (match_id, revision, source, source_revision, digest,
		tables_a, tables_b, tables_drawn, games_a, games_b, points_a, points_b, winner, decided_by, published_at)
		VALUES (?, 1, 'admin', 0, 'x', 0, 0, 0, 0, 0, 0, 0, NULL, 'draw', '2027-06-01T00:00:00Z') RETURNING id`, match).Scan(&result); err != nil {
		t.Fatal(err)
	}
	for i, c := range tables {
		ga, gb := 2, 0
		if c == 'b' {
			ga, gb = 0, 2
		}
		mustExec(t, s, `INSERT INTO dach_result_tables (result_id, table_no, kind, status, player_a, player_b, games_a, games_b, outcome)
			VALUES (?, ?, 'table', 'completed', 1, 2, ?, ?, ?)`, result, i+1, ga, gb, string(c))
	}
}

func TestRegularTransitionFromACompleteDachSeason(t *testing.T) {
	s := dachTransitionFixture(t)
	ctx := context.Background()
	c := func(n int) int64 { return teamID(t, s, fmt.Sprintf("c%d", n)) }

	mustExec(t, s, "UPDATE dach_results SET superseded_at = '2027-06-02T00:00:00Z' WHERE match_id = 1")
	if _, err := s.CreateTransition(ctx, 4, 5, nil); !errors.Is(err, ErrSourceIncomplete) {
		t.Fatalf("duel without a current result: %v", err)
	}
	mustExec(t, s, "UPDATE dach_results SET superseded_at = NULL WHERE match_id = 1")

	mustExec(t, s, "INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b) VALUES (999, 4, 1, 'regular', ?, ?)", c(1), c(2))
	if _, err := s.CreateTransition(ctx, 4, 5, nil); !errors.Is(err, ErrSourceIncomplete) {
		t.Fatalf("second, unplayed duel: %v", err)
	}
	mustExec(t, s, "DELETE FROM matches WHERE id = 999")
	// A forfeited table counts as 2–0 here, so freezing still succeeds.
	mustExec(t, s, "UPDATE dach_result_tables SET status = 'forfeit', forfeit = 'b', games_a = 0, games_b = 0 WHERE result_id = 1 AND table_no = 1")
	id, err := s.CreateTransition(ctx, 4, 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A correction after freezing changes nothing in the frozen tables.
	mustExec(t, s, "UPDATE dach_result_tables SET status = 'completed', forfeit = NULL, outcome = 'b', games_a = 0, games_b = 2 WHERE result_id = 1 AND table_no = 1")
	tr, err := s.Transition(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != league.TransitionRegular || tr.Needed != 3 || len(tr.Division1) != 12 || len(tr.Division2) != 12 {
		t.Fatalf("frozen = %s, %d qualifiers, %d/%d teams", tr.Kind, tr.Needed, len(tr.Division1), len(tr.Division2))
	}
	if r := tr.Division1[0]; r.Team.Slug != "c1" || r.Rank != 1 || r.Points != 33 || r.Played != 11 || r.GameWins != 66 || r.GameLosses != 22 {
		t.Errorf("Liga 1 leader = %+v", r)
	}
	if tr.Division2[11].Team.Slug != "d12" || tr.Division2[11].Rank != 12 {
		t.Errorf("Liga 2 last = %+v", tr.Division2[11])
	}
	if got := rows(t, s, "SELECT json_extract(standings, '$.division1[0].tableWins') FROM league_transitions"); got != "33" {
		t.Errorf("frozen table wins = %s", got)
	}

	if err := s.SetTransitionQualifier(ctx, id, []string{"r1", "r2"}, true, nil); !errors.Is(err, ErrQualifierShort) {
		t.Fatalf("two qualifier places: %v", err)
	}
	if err := s.SetTransitionQualifier(ctx, id, []string{"r1", "r2", "r3"}, true, nil); err != nil {
		t.Fatal(err)
	}
	tr, _ = s.Transition(ctx, id)
	p := tr.Preview
	if p == nil {
		t.Fatalf("no preview: %v", tr.Blockers)
	}
	placements := func(entries []league.Placement) string {
		var parts []string
		for _, e := range entries {
			parts = append(parts, fmt.Sprintf("%s#%d:%s", e.Level, e.Position, e.Team))
		}
		return strings.Join(parts, " ")
	}
	for _, check := range []struct{ name, got, want string }{
		{"Liga 1", placements(p.Division1), "division1#1:c1 division1#2:c2 division1#3:c3 division1#4:c4 division1#5:c5 division1#6:c6 division1#7:c7 division1#8:c8 division1#9:c9 division2#1:d1 division2#2:d2"},
		{"Liga 2", placements(p.Division2), "division1#11:c11 division1#12:c12 division2#4:d4 division2#5:d5 division2#6:d6 division2#7:d7 division2#8:d8 division2#9:d9 qualifier#1:r1 qualifier#2:r2"},
		{"out", placements(p.Out), "division2#11:d11 division2#12:d12"},
		{"tie 1", placements([]league.Placement{p.Ties[0].Upper, p.Ties[0].Lower}), "division1#10:c10 division2#3:d3"},
		{"tie 2", placements([]league.Placement{p.Ties[1].Upper, p.Ties[1].Lower}), "division2#10:d10 qualifier#3:r3"},
	} {
		if check.got != check.want {
			t.Errorf("%s = %s, want %s", check.name, check.got, check.want)
		}
	}

	if err := s.RecordTransitionTie(ctx, id, league.TieDivision1Division2, league.TieScore{TablesUpper: 1, TablesLower: 3, GamesUpper: 2, GamesLower: 6}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTiesOpen) {
		t.Fatalf("one tie open: %v", err)
	}
	if err := s.RecordTransitionTie(ctx, id, league.TieDivision2Qualifier, league.TieScore{TablesUpper: 0, TablesLower: 4, GamesUpper: 0, GamesLower: 8}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishTransition(ctx, id, nil); !errors.Is(err, ErrTransitionStale) {
		t.Fatalf("changed source standings: %v", err)
	}
	mustExec(t, s, "UPDATE dach_result_tables SET status = 'forfeit', forfeit = 'b', outcome = 'a', games_b = 0 WHERE result_id = 1 AND table_no = 1")
	pub, err := s.PublishTransition(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Entered != 24 || pub.Kept != 0 {
		t.Errorf("published = %+v", pub)
	}
	d1 := rows(t, s, "SELECT group_concat(slug, ' ') FROM (SELECT t.slug FROM season_teams st JOIN teams t ON t.id = st.team_id WHERE st.season_id = 5 AND st.division = 1 ORDER BY t.slug)")
	d2 := rows(t, s, "SELECT group_concat(slug, ' ') FROM (SELECT t.slug FROM season_teams st JOIN teams t ON t.id = st.team_id WHERE st.season_id = 5 AND st.division = 2 ORDER BY t.slug)")
	if d1 != "c1 c2 c3 c4 c5 c6 c7 c8 c9 d1 d2 d3" {
		t.Errorf("Liga 1 = %s", d1)
	}
	if d2 != "c10 c11 c12 d4 d5 d6 d7 d8 d9 r1 r2 r3" {
		t.Errorf("Liga 2 = %s", d2)
	}
	if tr, _ := s.Transition(ctx, id); tr.Result == nil || strings.Join(tr.Result.Out, " ") != "d11 d12 d10" {
		t.Errorf("result = %+v", tr.Result)
	}
}

func TestRegularTransitionRefusesAnUnresolvedCut(t *testing.T) {
	s := dachTransitionFixture(t)
	ctx := context.Background()
	// d2 and d3 draw their duel: level on points, match and game differential,
	// with a drawn head to head, so #2 (up) and #3 (relegation) share a rank.
	d2, d3 := teamID(t, s, "d2"), teamID(t, s, "d3")
	mustExec(t, s, `UPDATE dach_result_tables SET outcome = CASE table_no WHEN 1 THEN 'a' WHEN 2 THEN 'a' ELSE 'b' END,
		games_a = CASE WHEN table_no <= 2 THEN 2 ELSE 0 END, games_b = CASE WHEN table_no <= 2 THEN 0 ELSE 2 END
		WHERE result_id = (SELECT r.id FROM dach_results r JOIN matches m ON m.id = r.match_id WHERE m.team_a = ? AND m.team_b = ?)`, d2, d3)
	tables, _, err := s.DachStandings(ctx, 4, league.DefaultDACH2027Policy())
	if err != nil {
		t.Fatal(err)
	}
	if r := tables[1].Rows; r[1].Rank != r[2].Rank || !r[1].Unresolved {
		t.Fatalf("fixture doesn't tie d2 and d3: %+v %+v", r[1], r[2])
	}
	if _, err := s.CreateTransition(ctx, 4, 5, nil); !errors.Is(err, league.ErrAmbiguousPosition) {
		t.Errorf("unresolved #2/#3: %v", err)
	}
	if got := rows(t, s, "SELECT count(*) FROM league_transitions"); got != "0" {
		t.Errorf("%s transitions frozen", got)
	}
}

func TestRegularTransitionNeedsTwelveTeamsAndTheExpansionNeverRecurs(t *testing.T) {
	s := dachTransitionFixture(t)
	ctx := context.Background()

	mustExec(t, s, "UPDATE season_teams SET is_qualifier = 1 WHERE season_id = 4 AND team_id = ?", teamID(t, s, "d12"))
	if _, err := s.CreateTransition(ctx, 4, 5, nil); !errors.Is(err, league.ErrInvalidTransition) {
		t.Fatalf("Liga 2 of 11: %v", err)
	}
	mustExec(t, s, "UPDATE season_teams SET is_qualifier = 0 WHERE season_id = 4 AND team_id = ?", teamID(t, s, "d12"))
	if _, err := s.CreateTransition(ctx, 4, 5, nil); err != nil {
		t.Fatal(err)
	}

	// A legacy season leading into another DACH 2027 season would be another
	// 10 → 12 expansion: it happens once, before any other transition.
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on) VALUES (6, 'Legacy', '2028-09-01')")
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (7, 'Saison 7', '2029-02-15', 'dach2027')")
	if _, err := s.CreateTransition(ctx, 6, 7, nil); !errors.Is(err, ErrExpansionDone) {
		t.Errorf("second expansion: %v", err)
	}
	if _, err := s.CreateTransition(ctx, 5, 6, nil); !errors.Is(err, league.ErrNoTransition) {
		t.Errorf("DACH 2027 → legacy: %v", err)
	}
}
