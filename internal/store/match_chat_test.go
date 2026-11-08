package store

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestMatchChat(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	manager, _ := signUp(t, s, "m@example.org", "manager")
	admin, _ := signUp(t, s, "admin@example.org", "admin")
	crows := int64(1)
	var ids []int64
	for i, body := range []string{"Hallo", "Passt der 3.?", "Ja"} {
		by, team := manager.ID, &crows
		if i == 1 {
			by, team = admin.ID, nil
		}
		msg, err := s.PostChat(ctx, 20, by, team, body, schedNow.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, msg.ID)
	}
	all, err := s.ChatMessages(ctx, 20, 0)
	if err != nil || len(all) != 3 || all[0].Body != "Hallo" || all[0].Team == nil || all[0].Team.Slug != "crows" ||
		all[1].Team != nil || *all[1].Author != "Kim" || *all[1].AccountID != admin.ID {
		t.Fatalf("all = %+v %v", all, err)
	}
	if later, err := s.ChatMessages(ctx, 20, ids[1]); err != nil || len(later) != 1 || later[0].ID != ids[2] {
		t.Fatalf("after = %+v %v", later, err)
	}
	if other, _ := s.ChatMessages(ctx, 22, 0); len(other) != 0 {
		t.Fatalf("match 22 = %+v", other)
	}

	if err := s.DeleteChat(ctx, 22, ids[0], &admin.ID); !errors.Is(err, ErrNoChatMessage) {
		t.Fatalf("other match: %v", err)
	}
	if err := s.DeleteChat(ctx, 20, ids[0], &admin.ID); err != nil {
		t.Fatal(err)
	}
	var target, detail string
	if err := s.db.QueryRow("SELECT target, detail FROM audit_log WHERE action = 'chat.delete'").Scan(&target, &detail); err != nil ||
		target != "Saison 2, Spieltag 1: Soot Crows – Bramble Badgers" || detail != `{"account":`+strconv.FormatInt(manager.ID, 10)+`}` {
		t.Fatalf("audit = %q %s %v", target, detail, err)
	}
}

func TestChatPageIsTheLatest(t *testing.T) {
	s := scheduleLeague(t)
	mustExec(t, s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 205)
		INSERT INTO match_chat (match_id, body, created_at) SELECT 20, 'm' || i, '2026-11-08T12:00:00Z' FROM n`)
	list, err := s.ChatMessages(context.Background(), 20, 0)
	if err != nil || len(list) != ChatPage || list[0].Body != "m6" || list[ChatPage-1].Body != "m205" {
		t.Fatalf("%d messages, %v", len(list), err)
	}
}

func TestPruneMatchChat(t *testing.T) {
	s := scheduleLeague(t)
	mustExec(t, s, `
		UPDATE matches SET scheduled_at = '2026-01-10T18:00:00Z', has_result = 1 WHERE id = 23;
		UPDATE matches SET has_result = 1 WHERE id = 21;
		INSERT INTO match_chat (match_id, body, created_at) VALUES
			(23, 'alt', '2026-01-01T00:00:00Z'), (22, 'offen', '2026-01-01T00:00:00Z'),
			(21, 'ohne Termin', '2026-01-02T00:00:00Z'), (20, 'neu', '2026-11-01T00:00:00Z');`)
	n, err := s.PruneMatchChat(context.Background(), time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC))
	if err != nil || n != 2 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	var left int
	s.db.QueryRow("SELECT count(*) FROM match_chat").Scan(&left)
	if left != 2 {
		t.Fatalf("%d left", left)
	}
}
