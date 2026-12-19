package store

import (
	"context"
	"errors"
	"testing"

	"inkwell/internal/draft"
)

func TestDachPublicationNeedsDistinctAuthorizedConfirmers(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO accounts (id, email, name, disabled_at) VALUES (105, 'off@x.test', 'Off', '2027-01-01T00:00:00Z');
		INSERT INTO account_roles (account_id, role) VALUES (105, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (2, 105, '2027-01-01T00:00:00Z')`)
	confirmedBy := func(a, b int64) DachPublication {
		p := fromRoom(t, s, 1, 10, crowsBeatBears())
		p.ConfirmedA, p.ConfirmedB = i64(a), i64(b)
		return p
	}
	for name, p := range map[string]DachPublication{
		"one account for both teams":   confirmedBy(100, 100),
		"unknown account":              confirmedBy(100, 999),
		"disabled manager":             confirmedBy(100, 105),
		"the other team's manager":     confirmedBy(101, 100),
		"manager of a team not in it":  confirmedBy(100, 103),
		"admin without room exception": confirmedBy(100, 102),
	} {
		if _, err := s.PublishDachResult(ctx, p); !errors.Is(err, ErrDachUnconfirmed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results"); n != 0 {
		t.Fatalf("%d results stored", n)
	}

	if _, err := s.PublishDachResult(ctx, confirmedBy(100, 101)); err != nil {
		t.Fatal(err)
	}
	// A room resending the revision it published is still recognized after its
	// confirmer lost the right to confirm.
	mustExec(t, s, "DELETE FROM team_managers WHERE account_id = 101")
	if got, err := s.PublishDachResult(ctx, confirmedBy(100, 101)); err != nil || got.Changed {
		t.Errorf("replay: %+v %v", got, err)
	}
	next := confirmedBy(100, 101)
	next.SourceRevision = 11
	if _, err := s.PublishDachResult(ctx, next); !errors.Is(err, ErrDachUnconfirmed) {
		t.Errorf("new revision confirmed by a former manager: %v", err)
	}
}

func TestDachAdminActionsNeedAnEnabledAdmin(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO accounts (id, email, name, disabled_at) VALUES (106, 'old@x.test', 'Old admin', '2027-01-01T00:00:00Z');
		INSERT INTO account_roles (account_id, role) VALUES (106, 'admin')`)
	noShow := func(by *int64) DachPublication {
		return DachPublication{MatchID: 5, Source: DachFromRoom, SourceRevision: 2, NoShow: "b", By: by}
	}
	for name, by := range map[string]*int64{"no account": nil, "manager": i64(100), "disabled admin": i64(106), "unknown": i64(999)} {
		if _, err := s.PublishDachResult(ctx, noShow(by)); !errors.Is(err, ErrNotAdmin) {
			t.Errorf("no-show by %s: %v", name, err)
		}
	}
	if got, err := s.PublishDachResult(ctx, noShow(i64(102))); err != nil || got.DecidedBy != DachByNoShow {
		t.Fatalf("admin's no-show: %+v %v", got, err)
	}

	correction := func(by int64) DachPublication {
		return DachPublication{MatchID: 1, Source: DachFromAdmin, Tables: crowsBeatBears(), Reason: "Nachtrag", By: i64(by)}
	}
	for name, by := range map[string]int64{"manager": 100, "disabled admin": 106} {
		if _, err := s.PublishDachResult(ctx, correction(by)); !errors.Is(err, ErrNotAdmin) {
			t.Errorf("correction by %s: %v", name, err)
		}
	}

	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 4, 3, levelDuel(10, 30))); err != nil {
		t.Fatal(err)
	}
	ruled := DachPublication{MatchID: 4, Source: DachFromAdmin, SourceRevision: 1, Tables: levelDuel(10, 30),
		Ruling: &DachRuling{"a", "Beschluss", 100}, Reason: "Entscheid", By: i64(102)}
	if _, err := s.PublishDachResult(ctx, ruled); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("correction ruled by a manager: %v", err)
	}
	for name, by := range map[string]int64{"manager": 100, "disabled admin": 106, "unknown": 999} {
		if _, err := s.RecordDachRuling(ctx, 4, 1, DachRuling{"b", "Beschluss", by}); !errors.Is(err, ErrNotAdmin) {
			t.Errorf("ruling by %s: %v", name, err)
		}
	}
	if o, err := s.DachResultOutcome(ctx, 4); err != nil || o.DecidedBy != DachPendingRuling {
		t.Fatalf("after refused rulings: %+v %v", o, err)
	}
	ruling := DachRuling{"b", "Beschluss", 102}
	if _, err := s.RecordDachRuling(ctx, 4, 1, ruling); err != nil {
		t.Fatal(err)
	}
	// Recording the same ruling again stays a no-op once its official left.
	mustExec(t, s, "UPDATE accounts SET disabled_at = '2027-03-01T00:00:00Z' WHERE id = 102")
	if o, err := s.RecordDachRuling(ctx, 4, 1, ruling); err != nil || o.Winner != "b" {
		t.Errorf("repeated ruling: %+v %v", o, err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_ruling'"); n != 1 {
		t.Errorf("%d ruling audits", n)
	}
}

// The room's confirm events back its publication: a deputy who confirmed
// still counts after losing the grant, as the room checked their rights when
// they confirmed.
func TestDuelRoomPublishesWhatItsConfirmEventsBack(t *testing.T) {
	s := duelLeague(t)
	duelToReview(t, s)
	confirm := draft.DuelCommand{Type: draft.ActConfirm, Revision: duelRevision(t, s, duelAfter)}
	duelDo(t, s, duelDeputyA, duelAfter, confirm)
	mustExec(t, s, "UPDATE team_deputies SET revoked_at = '2027-03-25T19:30:00Z' WHERE account_id = 4")
	done := duelDo(t, s, duelMgrB, duelAfter, confirm)
	if done.Published == nil || !done.Published.Changed {
		t.Fatalf("publication: %+v", done.Published)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10 AND confirmed_a = 4 AND confirmed_b = 3 AND published_by = 3"); n != 1 {
		t.Errorf("stored confirmers: %d rows", n)
	}
}

func TestDuelRoomRefusesAPublicationByADisabledConfirmer(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	duelToReview(t, s)
	confirm := draft.DuelCommand{Type: draft.ActConfirm, Revision: duelRevision(t, s, duelAfter)}
	duelDo(t, s, duelMgrA, duelAfter, confirm)
	mustExec(t, s, "UPDATE accounts SET disabled_at = '2027-03-25T19:30:00Z' WHERE id = 2")
	if _, err := s.DuelCommand(ctx, 10, confirm, duelMgrB, duelAfter); !errors.Is(err, ErrDachUnconfirmed) {
		t.Fatalf("confirmation completing a disabled account's: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results"); n != 0 {
		t.Fatalf("%d results stored", n)
	}
	if v := duelView(t, s, duelMgrB, duelAfter); v.Result.Confirmed.B != nil {
		t.Errorf("team B's refused confirmation stuck: %v", v.Result.Confirmed.B)
	}
}

func TestDuelRoomNoShowNeedsAnEnabledAdminAccount(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	noShow := draft.DuelCommand{Type: draft.ActNoShow, Team: draft.SideB, Revision: duelRevision(t, s, duelEarly)}
	// A caller claiming admin for an account without the role publishes nothing.
	if _, err := s.DuelCommand(ctx, 10, noShow, DuelWho{Account: duelPtr(int64(5)), Admin: true}, duelEarly); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("no-show by a non-admin: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM room_events WHERE match_id = 10 AND type = ?", draft.EvNoShow); n != 0 {
		t.Fatalf("%d no-show events kept", n)
	}
	d := duelDo(t, s, duelAdmin, duelEarly, noShow)
	if d.Published == nil || d.Published.NoShow != draft.SideB {
		t.Fatalf("no-show publication: %+v", d.Published)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10 AND published_by = 1 AND no_show = 'b'"); n != 1 {
		t.Errorf("no-show stored without its admin: %d rows", n)
	}
}
