package store

import (
	"context"
	"fmt"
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

	exec("INSERT INTO point_deductions (id, season_id, team_id, points, created_at) VALUES (1, 1, 1, 4, '2026-10-02T23:00:00Z')")
	want("deducted on the last day of matchday 1", map[string]string{"a": "[{1 3} {2 3}]"})
	exec("UPDATE point_deductions SET created_at = '2026-10-03T08:00:00Z'")
	want("deducted during matchday 2", map[string]string{"a": "[{1 1} {2 3}]"})
	exec("UPDATE point_deductions SET created_at = '2026-12-01T08:00:00Z'")
	want("deducted after the season", map[string]string{"a": "[{1 1} {2 3}]"})

	exec("UPDATE matches SET published = 0 WHERE id = 2")
	want("matchday 2 unpublished", map[string]string{"b": "[{1 2}]"})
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
	tables, _, err := s.DachStandings(ctx, 4, league.DefaultDACH2027Policy())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range tables[0].Rows {
		got, err := s.TablePositions(ctx, 4, 1, r.Team.Slug)
		if err != nil || len(got) != 1 || got[0].Rank != r.Rank {
			t.Errorf("%s = %v (%v), table rank %d", r.Team.Slug, got, err, r.Rank)
		}
	}
}
