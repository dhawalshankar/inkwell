package store

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestContactMessages(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	before, _ := s.DataVersion(ctx)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	admin := mustInvite(t, s, "admin@example.org")
	first, err := s.AddContactMessage(ctx, ContactMessage{Topic: "team", Name: "Kim", Email: "kim@example.org", Team: "Soot Crows", Message: "Wir wollen mitmachen!"}, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.AddContactMessage(ctx, ContactMessage{Topic: "press", Name: "Lou", Email: "lou@example.org", Message: "Eine Frage zur Presse."}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddContactMessage(ctx, ContactMessage{Topic: "spam", Name: "X", Email: "x@example.org", Message: "0123456789"}, now); err == nil {
		t.Fatal("stored an unknown topic")
	}

	ids := func(status string) []int64 {
		t.Helper()
		list, err := s.ContactMessages(ctx, status)
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, m := range list {
			out = append(out, m.ID)
		}
		return out
	}
	if got := ids(InboxAll); !slices.Equal(got, []int64{second, first}) {
		t.Fatalf("all = %v", got)
	}
	if err := s.SetContactHandled(ctx, first, true, &admin, now); err != nil {
		t.Fatal(err)
	}
	if got := ids(InboxOpen); !slices.Equal(got, []int64{second}) {
		t.Fatalf("open = %v", got)
	}
	handled, _ := s.ContactMessages(ctx, InboxHandled)
	if len(handled) != 1 || handled[0].ID != first || handled[0].HandledAt == nil || handled[0].HandledBy != "Name admin@example.org" || handled[0].Team != "Soot Crows" {
		t.Fatalf("handled = %+v", handled)
	}
	if n, _ := s.OpenContactMessages(ctx); n != 1 {
		t.Fatalf("open count = %d", n)
	}
	if err := s.SetContactHandled(ctx, first, false, &admin, now); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.OpenContactMessages(ctx); n != 2 {
		t.Fatalf("open count after reopening = %d", n)
	}
	if err := s.DeleteContactMessage(ctx, second, &admin); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteContactMessage(ctx, second, &admin); err != ErrNoMessage {
		t.Fatalf("deleting twice: %v", err)
	}
	if err := s.SetContactHandled(ctx, 999, true, &admin, now); err != ErrNoMessage {
		t.Fatalf("handling a missing message: %v", err)
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("data_version %d → %d", before, after)
	}
	log, err := s.AuditLog(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range log {
		actions = append(actions, e.Action)
		if e.Detail != nil && (strings.Contains(*e.Detail, "mitmachen") || strings.Contains(*e.Detail, "Presse")) {
			t.Fatalf("audit entry carries the message: %s", *e.Detail)
		}
	}
	if !slices.Contains(actions, "inbox.handled") || !slices.Contains(actions, "inbox.reopened") || !slices.Contains(actions, "inbox.delete") {
		t.Fatalf("audit = %v", actions)
	}
}

func TestPruneContactMessages(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	ctx := context.Background()
	now := time.Date(2026, 11, 8, 3, 0, 0, 0, time.UTC)
	admin := mustInvite(t, s, "admin@example.org")
	add := func(age time.Duration) int64 {
		t.Helper()
		id, err := s.AddContactMessage(ctx, ContactMessage{Topic: "other", Name: "N", Email: "n@example.org", Message: "Hallo zusammen"}, now.Add(-age))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	day := 24 * time.Hour
	oldOpen := add(731 * day)
	youngOpen := add(700 * day)
	handledLongAgo := add(400 * day)
	handledRecently := add(400 * day)
	if err := s.SetContactHandled(ctx, handledLongAgo, true, &admin, now.Add(-181*day)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetContactHandled(ctx, handledRecently, true, &admin, now.Add(-179*day)); err != nil {
		t.Fatal(err)
	}
	n, err := s.PruneContactMessages(ctx, now)
	if err != nil || n != 2 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	list, _ := s.ContactMessages(ctx, InboxAll)
	var left []int64
	for _, m := range list {
		left = append(left, m.ID)
	}
	slices.Sort(left)
	if !slices.Equal(left, []int64{youngOpen, handledRecently}) {
		t.Fatalf("left = %v (old open %d, handled long ago %d)", left, oldOpen, handledLongAgo)
	}
}

func mustInvite(t *testing.T, s *Store, email string) int64 {
	t.Helper()
	token, err := s.Invite(context.Background(), email, []string{"admin"}, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := s.UseToken(context.Background(), TokenInvite, token, "Name "+email, "hash", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return acc.ID
}
