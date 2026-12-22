package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBillingDefaultsDueDateAndOverdue(t *testing.T) {
	s := surveyLeague(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
		(1, 2, 1, '2026-11-09', '2026-11-22'), (2, 2, 2, '2026-11-23', '2026-12-06')`)
	before := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	due, rows, err := s.SeasonBilling(ctx, 2, before)
	if err != nil || due == nil || *due != "2026-11-09" || len(rows) != 2 {
		t.Fatalf("billing = %v %+v %v", due, rows, err)
	}
	if rows[0].Team.Slug != "crows" || rows[0].AmountCents != 20000 || rows[0].Status != "open" || rows[0].Overdue ||
		rows[1].AmountCents != 6000 || rows[1].DefaultAmount != 6000 {
		t.Fatalf("defaults = %+v", rows)
	}
	_, rows, _ = s.SeasonBilling(ctx, 2, time.Date(2026, 11, 9, 8, 0, 0, 0, time.UTC))
	if !rows[0].Overdue {
		t.Fatal("open fee on the first matchday's day isn't overdue")
	}
	after := time.Date(2026, 11, 9, 23, 30, 0, 0, time.UTC)
	_, rows, _ = s.SeasonBilling(ctx, 2, after)
	if !rows[0].Overdue {
		t.Fatal("open fee after the first matchday isn't overdue")
	}

	cents, note := 15000, "Rabatt"
	paid := "2026-11-10"
	b, err := s.SetBilling(ctx, 2, 1, BillingSettings{Status: "paid", AmountCents: &cents, PaidOn: &paid, Note: &note}, nil, after)
	if err != nil || b.Overdue || b.AmountCents != 15000 || b.DefaultAmount != 20000 || *b.PaidOn != paid {
		t.Fatalf("paid = %+v %v", b, err)
	}
	if b, err = s.SetBilling(ctx, 2, 2, BillingSettings{Status: "invoiced"}, nil, after); err != nil || !b.Overdue {
		t.Fatalf("invoiced = %+v %v", b, err)
	}
	if b, _ = s.SetBilling(ctx, 2, 2, BillingSettings{Status: "waived"}, nil, after); b.Overdue {
		t.Fatalf("waived = %+v", b)
	}
	var n int
	mustQuery(t, s, "SELECT count(*) FROM audit_log WHERE action = 'billing.update'", &n)
	if n != 3 {
		t.Fatalf("%d audit entries", n)
	}
	if _, err := s.SetBilling(ctx, 2, 3, BillingSettings{Status: "paid"}, nil, after); !errors.Is(err, ErrNoEntry) {
		t.Fatalf("qualifier entry: %v", err)
	}
	if _, err := s.SetBilling(ctx, 2, 4, BillingSettings{Status: "paid"}, nil, after); !errors.Is(err, ErrNoEntry) {
		t.Fatalf("team not entered: %v", err)
	}
	if _, _, err := s.TeamBillingFor(ctx, 2, 4, after); !errors.Is(err, ErrNoEntry) {
		t.Fatal(err)
	}

	if b, err := s.SetBilling(ctx, 2, 2, BillingSettings{Status: "open"}, nil, after); err != nil || !b.Overdue {
		t.Fatalf("open = %+v %v", b, err)
	}
	mustExec(t, s, "UPDATE seasons SET competition_format = 'dach2027' WHERE id = 2")
	if due, rows, err := s.SeasonBilling(ctx, 2, after); err != nil || due != nil || rows[1].Overdue {
		t.Errorf("a dach2027 season has no due date: %v %+v %v", due, rows, err)
	}
}
