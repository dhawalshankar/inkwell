package jobs

import (
	"context"
	"testing"
	"time"

	"inkwell/internal/store"
)

func TestPrune(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 8, 3, 0, 0, 0, time.Local)
	if err := s.AddPageViews(ctx, map[string]map[string]int{"2025-01-01": {"/": 1}, "2026-11-07": {"/": 1}}, 10); err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Time{now.AddDate(-3, 0, 0), now.AddDate(0, 0, -1)} {
		if _, err := s.AddContactMessage(ctx, store.ContactMessage{Topic: "other", Name: "N", Email: "n@example.org", Message: "Hallo zusammen"}, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prune(ctx, s, now); err != nil {
		t.Fatal(err)
	}
	days, _ := s.PageViewsByDay(ctx, "2000-01-01", "2100-01-01")
	messages, _ := s.ContactMessages(ctx, store.InboxAll)
	if len(days) != 1 || len(messages) != 1 {
		t.Fatalf("left %v and %d messages", days, len(messages))
	}
}
