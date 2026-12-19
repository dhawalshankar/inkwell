package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestLegacyResultWritesRefuseDachMatches(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 1, 10, crowsBeatBears())); err != nil {
		t.Fatal(err)
	}
	before := matchScore(t, s, 1)
	writes := map[string]func(id int64) error{
		"save":      func(id int64) error { return s.SaveResult(ctx, id, Result{}, i64(102)) },
		"reset":     func(id int64) error { return s.ResetResult(ctx, id, i64(102)) },
		"unpublish": func(id int64) error { return s.SetResultPublished(ctx, id, false, i64(102)) },
		"live":      func(id int64) error { return s.SetResultLive(ctx, id, false, i64(102)) },
	}
	for name, write := range writes {
		if err := write(1); !errors.Is(err, ErrDachResultInRoom) {
			t.Errorf("%s on a dach2027 match: %v", name, err)
		}
		if err := write(2); !errors.Is(err, ErrDachResultInRoom) {
			t.Errorf("%s on a dach2027 match without result: %v", name, err)
		}
	}
	if got := matchScore(t, s, 1); got != before {
		t.Errorf("refused writes changed the match: %s, was %s", got, before)
	}
	if err := s.SetResultLive(ctx, 9, true, i64(102)); err != nil {
		t.Errorf("legacy match: %v", err)
	}
}

func TestReopenDachResultNeedsAnEnabledAdmin(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 1, 10, crowsBeatBears())); err != nil {
		t.Fatal(err)
	}
	before := matchScore(t, s, 1)
	if err := s.ReopenDachResult(ctx, 1, 1, "Einspruch", i64(100)); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("manager reopens: %v", err)
	}
	if err := s.ReopenDachResult(ctx, 1, 1, "Einspruch", i64(999)); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("unknown account reopens: %v", err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE accounts SET disabled_at = '2027-02-16T20:00:00Z' WHERE id = 102")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReopenDachResult(ctx, 1, 1, "Einspruch", i64(102)); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("disabled admin reopens: %v", err)
	}
	if got := matchScore(t, s, 1); got != before {
		t.Errorf("refused reopen changed the match: %s, was %s", got, before)
	}
	if _, err := s.DachResultOutcome(ctx, 1); err != nil {
		t.Errorf("result after refused reopens: %v", err)
	}
}
