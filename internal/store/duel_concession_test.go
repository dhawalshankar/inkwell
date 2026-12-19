package store

import (
	"testing"

	"inkwell/internal/draft"
)

// A concession in the room publishes as a forfeited table with the games
// actually played, so ratings can leave it out.
func TestDuelRoomConcessionPublishesForfeit(t *testing.T) {
	s := duelLeague(t)
	duelToReview(t, s)
	duelDo(t, s, duelAdmin, duelAfter, draft.DuelCommand{Type: draft.ActVoid, Table: 4, Game: 2})

	concede := draft.DuelCommand{Type: draft.ActConcede, Table: 4, Revision: duelRevision(t, s, duelAfter)}
	duelRefused(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActConcede, Table: 4, Team: draft.SideB,
		Revision: concede.Revision}, draft.ErrForbidden)
	duelRefused(t, s, duelMgrB, duelAfter, draft.DuelCommand{Type: draft.ActConcede, Table: 4, Revision: concede.Revision - 1},
		draft.ErrRevision)
	duelDo(t, s, duelMgrB, duelAfter, concede)

	rev := duelRevision(t, s, duelAfter)
	confirm := draft.DuelCommand{Type: draft.ActConfirm, Revision: rev}
	duelDo(t, s, duelMgrA, duelAfter, confirm)
	if done := duelDo(t, s, duelMgrB, duelAfter, confirm); done.Published == nil || done.Published.Winner != draft.SideA {
		t.Fatalf("publication: %+v", done.Published)
	}
	var status, forfeit, outcome string
	var gamesA, gamesB int
	if err := s.db.QueryRow(`SELECT t.status, t.forfeit, t.outcome, t.games_a, t.games_b FROM dach_result_tables t
		JOIN dach_results r ON r.id = t.result_id WHERE r.match_id = 10 AND r.superseded_at IS NULL AND t.table_no = 4`).
		Scan(&status, &forfeit, &outcome, &gamesA, &gamesB); err != nil {
		t.Fatal(err)
	}
	if status != "forfeit" || forfeit != draft.SideB || outcome != draft.SideA || gamesA != 1 || gamesB != 0 {
		t.Errorf("table 4 stored as %s/%s/%s at %d–%d", status, forfeit, outcome, gamesA, gamesB)
	}
	var audited int
	if err := s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action = 'duel.concede'").Scan(&audited); err != nil || audited != 1 {
		t.Errorf("concessions audited %d, %v", audited, err)
	}
}
