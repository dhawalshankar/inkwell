package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestAddPageViewsMergesCounts(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	before, _ := s.DataVersion(ctx)
	for _, batch := range []map[string]map[string]int{
		{"2026-11-01": {"/": 2, "/tabelle": 1}},
		{"2026-11-01": {"/": 3}, "2026-11-02": {"/team/crows": 4}},
	} {
		if err := s.AddPageViews(ctx, batch, 10); err != nil {
			t.Fatal(err)
		}
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("data_version %d → %d: page views must not churn ETags", before, after)
	}
	days, err := s.PageViewsByDay(ctx, "2026-11-01", "2026-11-02")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(days) != "[{2026-11-01 6} {2026-11-02 4}]" {
		t.Fatalf("by day = %v", days)
	}
	top, err := s.PathViews(ctx, "2026-11-01", "2026-11-02")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(top) != "[{/ 5} {/team/crows 4} {/tabelle 1}]" {
		t.Fatalf("top = %v", top)
	}
	if top, _ := s.PathViews(ctx, "2026-11-02", "2026-11-02"); fmt.Sprint(top) != "[{/team/crows 4}]" {
		t.Fatalf("top of one day = %v", top)
	}
}

func TestAddPageViewsCapsPathsPerDay(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	if err := s.AddPageViews(ctx, map[string]map[string]int{"2026-11-01": {"/a": 5, "/b": 1}}, 2); err != nil {
		t.Fatal(err)
	}
	// /a already has a row and keeps counting; /c and /d don't fit any more.
	if err := s.AddPageViews(ctx, map[string]map[string]int{"2026-11-01": {"/a": 1, "/c": 2, "/d": 3}, "2026-11-02": {"/c": 1}}, 2); err != nil {
		t.Fatal(err)
	}
	top, err := s.PathViews(ctx, "2026-11-01", "2026-11-02")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(top) != "[{/a 6} {(andere) 5} {/b 1} {/c 1}]" {
		t.Fatalf("top = %v", top)
	}
}

func TestPrunePageViews(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	if err := s.AddPageViews(ctx, map[string]map[string]int{"2025-10-03": {"/": 1}, "2025-10-04": {"/": 1}}, 10); err != nil {
		t.Fatal(err)
	}
	n, err := s.PrunePageViews(ctx, time.Date(2026, 11, 8, 3, 0, 0, 0, time.Local))
	if err != nil || n != 1 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	days, _ := s.PageViewsByDay(ctx, "2025-01-01", "2026-12-31")
	if fmt.Sprint(days) != "[{2025-10-04 1}]" {
		t.Fatalf("left = %v", days)
	}
}
