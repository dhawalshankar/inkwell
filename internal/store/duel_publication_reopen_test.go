package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"inkwell/internal/draft"
)

func duelMatchFlags(t *testing.T, s *Store) (hasResult, live, published bool) {
	t.Helper()
	if err := s.db.QueryRow("SELECT has_result, is_live, published FROM matches WHERE id = 10").Scan(&hasResult, &live, &published); err != nil {
		t.Fatal(err)
	}
	return hasResult, live, published
}

func currentDachSource(t *testing.T, s *Store) (source string, revision int) {
	t.Helper()
	if err := s.db.QueryRow("SELECT source, revision FROM dach_results WHERE match_id = 10 AND superseded_at IS NULL").
		Scan(&source, &revision); err != nil {
		t.Fatal(err)
	}
	return source, revision
}

// An admin's correction over the room's published result stays the official
// result: the room is locked, a game edit and the room's own retries are
// refused, until an admin reopens the correction. Then the room confirms a
// new revision without a reset.
func TestDuelCorrectionOverRoomResultHoldsUntilReopened(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	duelToReview(t, s)
	roomRev := duelRevision(t, s, duelAfter)
	if d := duelConfirmBoth(t, s); d.Published == nil || d.Published.Revision != 1 {
		t.Fatalf("room publication: %+v", d.Published)
	}

	corrected := dachSeats(1, 11, "aa", "aa", "aa", "bb")
	if _, err := s.PublishDachResult(ctx, DachPublication{MatchID: 10, Source: DachFromAdmin, SourceRevision: 1,
		Tables: corrected, Reason: "Tisch 4 falsch gemeldet", By: duelPtr(int64(1))}); err != nil {
		t.Fatal(err)
	}
	if src, rev := currentDachSource(t, s); src != "admin" || rev != 2 {
		t.Fatalf("current result %s revision %d", src, rev)
	}
	v := duelView(t, s, duelMgrA, duelAfter)
	if v.Phase != draft.DuelPhasePublished || v.Result == nil || v.Result.Correction == nil || *v.Result.Correction != 2 {
		t.Fatalf("room after the correction: phase %s, result %+v", v.Phase, v.Result)
	}
	if p := duelView(t, s, duelNobody, duelAfter).Lineups.A.Players; p != nil && len(*p) > 0 && (*p)[0].List != nil {
		t.Errorf("the room shows lists the correction didn't publish")
	}

	// Nothing in the room replaces the correction.
	duelRefused(t, s, duelAdmin, duelAfter, draft.DuelCommand{Type: draft.ActGame, Table: 4, Game: 2, Winner: draft.SideB}, draft.ErrCorrected)
	duelRefused(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActConfirm, Revision: roomRev}, draft.ErrCorrected)
	duelRefused(t, s, duelAdmin, duelAfter, draft.DuelCommand{Type: draft.ActReset}, ErrDuelPublished)
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 10, roomRev, dachSeats(1, 11, "aa", "aa", "aa", "aa"))); !staleOrClash(err) {
		t.Errorf("room retry of the corrected revision: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 10, roomRev+50, dachSeats(1, 11, "aa", "aa", "aa", "aa"))); !errors.Is(err, ErrDachCorrected) {
		t.Errorf("newer room revision over the correction: %v", err)
	}
	if src, rev := currentDachSource(t, s); src != "admin" || rev != 2 {
		t.Fatalf("current result after the retries: %s revision %d", src, rev)
	}
	if r := division1(t, s)["badgers"]; r.Played != 1 || r.Losses != 1 {
		t.Errorf("badgers under the correction: %+v", r)
	}

	if err := s.ReopenDachResult(ctx, 10, 2, "Einspruch Team B", duelPtr(int64(1))); err != nil {
		t.Fatal(err)
	}
	v = duelView(t, s, duelMgrA, duelAfter)
	if v.Phase != draft.DuelPhaseReview || v.Result == nil || v.Result.Correction != nil || v.Result.Final {
		t.Fatalf("room after reopening the correction: phase %s, result %+v", v.Phase, v.Result)
	}
	if hasResult, live, published := duelMatchFlags(t, s); hasResult || !live || !published {
		t.Errorf("match after reopening: result %v live %v published %v", hasResult, live, published)
	}
	// The old room revision stays stale, also once the correction is gone.
	duelRefused(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActConfirm, Revision: roomRev}, draft.ErrRevision)

	d := duelConfirmBoth(t, s)
	if d.Published == nil || !d.Published.Changed || d.Published.Revision != 3 || d.Published.TablesA != 4 {
		t.Fatalf("republication after the reopen: %+v", d.Published)
	}
	if src, _ := currentDachSource(t, s); src != "room" {
		t.Errorf("current source %s", src)
	}
	if hasResult, live, published := duelMatchFlags(t, s); !hasResult || live || !published {
		t.Errorf("match after republication: result %v live %v published %v", hasResult, live, published)
	}
	if n := count(t, s, "SELECT count(*) FROM room_events WHERE match_id = 10 AND type = ?", draft.EvReset); n != 0 {
		t.Errorf("%d resets", n)
	}
}

// An admin reopening the room's own result starts a new room revision: the
// room and the result agree that nothing is published, stale confirmations
// and publications stay refused, and fresh confirmations publish again.
func TestDuelAdminReopenAndRepublish(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	duelToReview(t, s)
	oldRev := duelRevision(t, s, duelAfter)
	duelConfirmBoth(t, s)
	before := roomEventCount(t, s, 10)

	if err := s.ReopenDachResult(ctx, 10, 1, "Protest: Tisch 2 vertauscht", duelPtr(int64(1))); err != nil {
		t.Fatal(err)
	}
	if n := roomEventCount(t, s, 10); n != before+1 {
		t.Fatalf("reopen appended %d room events", n-before)
	}
	// Reopening it again changes nothing.
	if err := s.ReopenDachResult(ctx, 10, 1, "nochmal", duelPtr(int64(1))); err != nil {
		t.Fatal(err)
	}
	if n := roomEventCount(t, s, 10); n != before+1 {
		t.Fatalf("a repeated reopen appended %d room events", n-before-1)
	}
	assertNoCurrent(t, s)
	newRev := duelRevision(t, s, duelAfter)
	if newRev <= oldRev {
		t.Fatalf("revision %d after the reopen, was %d", newRev, oldRev)
	}
	v := duelView(t, s, duelMgrB, duelAfter)
	if v.Phase != draft.DuelPhaseReview || v.Result.Final || v.Result.Confirmed.A != nil || v.Result.Confirmed.B != nil {
		t.Fatalf("room after the reopen: phase %s, result %+v", v.Phase, v.Result)
	}
	if hasResult, live, published := duelMatchFlags(t, s); hasResult || !live || !published {
		t.Errorf("match after the reopen: result %v live %v published %v", hasResult, live, published)
	}

	// Stale retries: the old confirmation and the old room publication.
	duelRefused(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActConfirm, Revision: oldRev}, draft.ErrRevision)
	if _, err := s.PublishDachResult(ctx, fromRoom(t, s, 10, oldRev, dachSeats(1, 11, "aa", "aa", "aa", "aa"))); !staleOrClash(err) {
		t.Errorf("republishing the reopened room revision: %v", err)
	}
	assertNoCurrent(t, s)

	// One team confirming doesn't publish.
	confirm := draft.DuelCommand{Type: draft.ActConfirm, Revision: newRev}
	if d := duelDo(t, s, duelMgrA, duelAfter, confirm); d.Published != nil {
		t.Fatalf("published on one confirmation: %+v", d.Published)
	}
	d := duelDo(t, s, duelMgrB, duelAfter, confirm)
	if d.Published == nil || !d.Published.Changed || d.Published.Revision != 2 || d.Published.TablesA != 4 {
		t.Fatalf("republication: %+v", d.Published)
	}
	var sourceRev int64
	if err := s.db.QueryRow("SELECT source_revision FROM dach_results WHERE match_id = 10 AND revision = 2").Scan(&sourceRev); err != nil || sourceRev != newRev {
		t.Errorf("republished room revision %d, want %d (%v)", sourceRev, newRev, err)
	}
	if v := duelView(t, s, duelNobody, duelAfter); v.Phase != draft.DuelPhasePublished || !v.Result.Final {
		t.Errorf("spectator after republication: %s %+v", v.Phase, v.Result)
	}
	// The republished revision is the current one: a retry is a no-op.
	if got, err := s.PublishDachResult(ctx, fromRoom(t, s, 10, newRev, dachSeats(1, 11, "aa", "aa", "aa", "aa"))); err != nil && !errors.Is(err, ErrDachRevisionClash) {
		t.Errorf("retry of the republished revision: %v", err)
	} else if err == nil && got.Changed {
		t.Errorf("retry republished: %+v", got)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_reopen'"); n != 1 {
		t.Errorf("%d reopen audits", n)
	}
}

// A reopened no-show isn't published again by the room's next command; the
// teams can't confirm it either: an admin voids or corrects it.
func TestDuelReopenedNoShowWaitsForAnAdmin(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	rev := duelRevision(t, s, duelEarly)
	duelDo(t, s, duelAdmin, duelEarly, draft.DuelCommand{Type: draft.ActNoShow, Team: draft.SideB, Revision: rev})
	if err := s.ReopenDachResult(ctx, 10, 1, "Team B hatte Verbindungsprobleme", duelPtr(int64(1))); err != nil {
		t.Fatal(err)
	}
	if hasResult, live, published := duelMatchFlags(t, s); hasResult || live || published {
		t.Errorf("match after reopening the no-show: result %v live %v published %v", hasResult, live, published)
	}
	reopened := duelRevision(t, s, duelEarly)
	duelRefused(t, s, duelMgrA, duelEarly, draft.DuelCommand{Type: draft.ActConfirm, Revision: reopened}, draft.ErrPhase)
	duelDo(t, s, duelAdmin, duelEarly, draft.DuelCommand{Type: draft.ActEscalate, Note: "Prüfen"})
	assertNoCurrent(t, s)

	duelDo(t, s, duelAdmin, duelEarly, draft.DuelCommand{Type: draft.ActVoidNoShow, Note: "gespielt wird", Revision: reopened})
	assertNoCurrent(t, s)
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_withdrawn'"); n != 0 {
		t.Errorf("voiding a reopened no-show withdrew %d results", n)
	}
}

// Free-text notes stay with the room's participants and the event's own
// audit entry: neither the result's history, the withdrawal's audit nor the
// room log a spectator reads carries them, nor an admin's reopen reason.
func TestDuelWithdrawalKeepsNotesPrivate(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	const voidNote = "Kapitän B krank, Attest liegt vor"
	rev := duelRevision(t, s, duelEarly)
	duelDo(t, s, duelAdmin, duelEarly, draft.DuelCommand{Type: draft.ActNoShow, Team: draft.SideB, Revision: rev})
	duelDo(t, s, duelAdmin, duelEarly, draft.DuelCommand{Type: draft.ActVoidNoShow, Note: voidNote, Revision: duelRevision(t, s, duelEarly)})

	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE instr(coalesce(reopen_reason, ''), ?) > 0", voidNote); n != 0 {
		t.Errorf("the void note is in the result's history")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_withdrawn' AND instr(detail, ?) > 0", voidNote); n != 0 {
		t.Errorf("the void note is in the withdrawal's audit")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_withdrawn' AND json_extract(detail, '$.eventSeq') > 0"); n != 1 {
		t.Errorf("the withdrawal's audit doesn't name the event")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = ? AND instr(detail, ?) > 0", "duel."+draft.EvNoShowVoid, voidNote); n != 1 {
		t.Errorf("the void's own audit lost its note")
	}

	duelToReview(t, s)
	duelConfirmBoth(t, s)
	const reason = "Schiedsrichterbericht: Beleidigung an Tisch 3"
	if err := s.ReopenDachResult(ctx, 10, 2, reason, duelPtr(int64(1))); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM room_events WHERE match_id = 10 AND instr(payload, ?) > 0", "Beleidigung"); n != 0 {
		t.Errorf("the reopen reason is in the room's events")
	}
	for _, w := range []DuelWho{duelNobody, duelMgrB} {
		v := duelView(t, s, w, duelAfter)
		for _, e := range v.Log {
			for _, val := range e.Data {
				if str, ok := val.(string); ok && (strings.Contains(str, "Attest") || strings.Contains(str, "Beleidigung")) {
					if w == duelNobody || strings.Contains(str, "Beleidigung") {
						t.Errorf("%d sees %q in the %s entry", *w.Account, str, e.Type)
					}
				}
			}
		}
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_reopen' AND json_extract(detail, '$.reason') = ?", reason); n != 1 {
		t.Errorf("the reopen's audit lost its reason")
	}
}

// staleOrClash: an old room revision is refused whether or not its content
// matches what the room published under it.
func staleOrClash(err error) bool {
	return errors.Is(err, ErrDachStaleRevision) || errors.Is(err, ErrDachRevisionClash)
}

func assertNoCurrent(t *testing.T, s *Store) {
	t.Helper()
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10 AND superseded_at IS NULL"); n != 0 {
		t.Fatalf("%d current results", n)
	}
	if _, err := s.DachResultOutcome(context.Background(), 10); !errors.Is(err, ErrNoDachResult) {
		t.Fatalf("outcome: %v", err)
	}
}
