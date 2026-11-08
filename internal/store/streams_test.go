package store

import (
	"context"
	"testing"
	"time"
)

func TestLocalStreamEditsLeaveTheImport(t *testing.T) {
	ctx := context.Background()
	s := seeded(t)
	if _, err := s.db.Exec("UPDATE streams SET source_id = 'stream:' || match_id"); err != nil {
		t.Fatal(err)
	}
	sourceOf := func(match int64) string {
		var src *string
		if err := s.db.QueryRow("SELECT source_id FROM streams WHERE match_id = ?", match).Scan(&src); err != nil {
			t.Fatal(err)
		}
		if src == nil {
			return "-"
		}
		return *src
	}
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	co := "Neu"
	if err := s.UpdateStream(ctx, 1, 127, "ltd1", &co, false, nil, now); err != nil {
		t.Fatal(err)
	}
	ltd2 := "ltd2"
	if err := s.AssignStream(ctx, 123, ptr(int64(2)), &ltd2, &co, nil, now); err != nil {
		t.Fatal(err)
	}
	stats := StreamStats{StartedAt: "2026-11-03T18:15:00Z", EndedAt: "2026-11-03T21:00:00Z", PeakViewers: 1}
	if err := s.ReportStreamStats(ctx, 1, 122, stats, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := sourceOf(127) + " " + sourceOf(123) + " " + sourceOf(122); got != "- - stream:122" {
		t.Fatalf("source ids = %s", got)
	}
}
