package store

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"inkwell/internal/league"
)

func TestTablePositions(t *testing.T) {
	s, _ := warningLeague(t)
	ctx := context.Background()
	exec := func(q string) {
		t.Helper()
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	want := func(name string, bySlug map[string]string) {
		t.Helper()
		for slug, w := range bySlug {
			got, err := s.TablePositions(ctx, 1, 1, slug)
			if err != nil || fmt.Sprint(got) != w {
				t.Errorf("%s: %s = %v (%v), want %s", name, slug, got, err, w)
			}
		}
	}
	exec("UPDATE matchdays SET date_from = '2026-10-0' || no, date_to = '2026-10-0' || (no + 1)")
	want("results only", map[string]string{"a": "[{1 1} {2 1}]", "b": "[{1 3} {2 2}]", "c": "[{1 2} {2 3}]"})

	exec("INSERT INTO point_deductions (id, season_id, team_id, points, created_at) VALUES (1, 1, 1, 4, '2026-10-02T21:59:00Z')")
	want("deducted on the last day of matchday 1", map[string]string{"a": "[{1 3} {2 3}]"})
	// Already the 3rd in Germany.
	exec("UPDATE point_deductions SET created_at = '2026-10-02T22:30:00Z'")
	want("deducted during matchday 2", map[string]string{"a": "[{1 1} {2 3}]"})
	exec("UPDATE point_deductions SET created_at = '2026-12-01T08:00:00Z'")
	want("deducted after the season", map[string]string{"a": "[{1 1} {2 3}]"})

	exec("UPDATE matches SET published = 0 WHERE id = 2")
	want("matchday 2 unpublished", map[string]string{"b": "[{1 2}]"})
	exec(`DELETE FROM point_deductions; UPDATE matches SET published = 1;
		INSERT INTO matchdays (id, season_id, no) VALUES (3, 1, 3), (4, 1, 4);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, published, has_result, score_a, score_b, scheduled_at) VALUES
			(3, 1, 4, 3, 1, 1, 1, 6, 0, '2026-10-20T18:00:00Z'), (4, 1, 1, 3, 2, 1, 1, 6, 0, '2026-10-30T18:00:00Z')`)
	want("matchday 3 not played, a match of matchday 1 played last", map[string]string{
		"a": "[{1 2} {2 2} {4 2}]", "b": "[{1 3} {2 3} {4 3}]", "c": "[{1 1} {2 1} {4 1}]"})
	if got, err := s.TablePositions(ctx, 1, 2, "a"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("a division without teams = %v (%v)", got, err)
	}
}

func TestMatchdayProgress(t *testing.T) {
	s, _ := warningLeague(t)
	ctx := context.Background()
	want := func(w string) {
		t.Helper()
		got, err := s.MatchdayProgress(ctx, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if g := fmt.Sprintf("%+v", got); g != w {
			t.Errorf("progress = %s, want %s", g, w)
		}
	}
	if _, err := s.db.Exec(`
		INSERT INTO matchdays (id, season_id, no) VALUES (3, 1, 3);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (3, 1, 2, 1, 3), (4, 1, 3, 1, 2);`); err != nil {
		t.Fatal(err)
	}
	want("&{Matchday:2 Matchdays:3 Played:1 Matches:2}")
	// Neither another division's results, nor the playoffs', nor a running match count.
	if _, err := s.db.Exec(`
		INSERT INTO teams (id, slug, name) VALUES (4, 'd', 'Delta'), (5, 'e', 'Epsilon');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 4, 2), (1, 5, 2);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, published, has_result, score_a, score_b) VALUES (5, 1, 3, 4, 5, 1, 1, 4, 2);
		INSERT INTO matches (id, season_id, stage, team_a, team_b, published, has_result, score_a, score_b) VALUES (6, 1, 'final', 1, 2, 1, 1, 4, 2);
		UPDATE matches SET is_live = 1, published = 1 WHERE id = 4;`); err != nil {
		t.Fatal(err)
	}
	want("&{Matchday:2 Matchdays:3 Played:1 Matches:2}")
	if _, err := s.db.Exec("UPDATE matches SET published = 0 WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	want("&{Matchday:1 Matchdays:3 Played:1 Matches:1}")
	if _, err := s.db.Exec("UPDATE matches SET published = 0"); err != nil {
		t.Fatal(err)
	}
	want("<nil>")
}

func TestTablePositionsOfADachSeason(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 1, 10, crowsBeatBears())); err != nil {
		t.Fatal(err)
	}
	ranks := func() map[string]int {
		t.Helper()
		tables, _, err := s.DachStandings(ctx, 4, league.DefaultDACH2027Policy())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, r := range tables[0].Rows {
			out[r.Team.Slug] = r.Rank
		}
		return out
	}
	want := func(after ...map[string]int) {
		t.Helper()
		for slug := range after[0] {
			var positions []TablePosition
			for i, r := range after {
				positions = append(positions, TablePosition{i + 1, r[slug]})
			}
			if got, err := s.TablePositions(ctx, 4, 1, slug); err != nil || !slices.Equal(got, positions) {
				t.Errorf("%s = %v (%v), want %v", slug, got, err, positions)
			}
		}
	}
	first := ranks()
	want(first)
	bearsWin := []DachTable{bo3(1, 21, 41, "aa", "a"), bo3(2, 22, 42, "aa", "a"), bo3(3, 23, 43, "aa", "a"), bo3(4, 24, 44, "aa", "a")}
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 6, 8, bearsWin)); err != nil {
		t.Fatal(err)
	}
	second := ranks()
	if first["crows"] != 1 || second["bears"] != 1 {
		t.Fatalf("ranks %v, then %v", first, second)
	}
	want(first, second)
}
