package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"inkwell/internal/draft"
	"inkwell/internal/roster"
)

func TestWithdrawAttestation(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	duelDo(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 4))
	duelDo(t, s, duelMgrB, duelEarly, duelLineup(11, 12, 13, 14))

	for name, by := range map[string]*int64{"manager": ptr[int64](2), "stranger": ptr[int64](5)} {
		if err := s.WithdrawAttestation(ctx, 4, 1, 1, "Falsch", by, duelEarly); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("%s withdraws: %v", name, err)
		}
	}
	if err := s.WithdrawAttestation(ctx, 4, 1, 1, "Falsche Person bestätigt", admin, duelEarly); err != nil {
		t.Fatal(err)
	}
	if err := s.WithdrawAttestation(ctx, 4, 1, 1, "Nochmal", admin, duelEarly); !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("withdrawn twice: %v", err)
	}
	var detail string
	if err := s.db.QueryRow("SELECT detail FROM audit_log WHERE action = 'player.attest_withdraw' AND account_id = 1").Scan(&detail); err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal([]byte(detail), &d); err != nil || d["reason"] != "Falsche Person bestätigt" || d["attested_at"] != "2027-01-01T00:00:00Z" {
		t.Fatalf("audit detail %s (%v)", detail, err)
	}

	if err := s.CheckDACHLineup(ctx, 10, 1, []int64{1, 2, 3, 4}, duelEarly); !errors.Is(err, roster.ErrNotAttested) {
		t.Errorf("lineup check: %v", err)
	}
	if err := s.CheckDeckPlayer(ctx, 10, 1, 1, duelEarly); !errors.Is(err, ErrDeckPlayerIneligible) || !errors.Is(err, roster.ErrNotAttested) {
		t.Errorf("deck: %v", err)
	}
	duelRefused(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 5), draft.ErrLineup)

	// The lineup that already names them no longer counts for the roll.
	flagged := func(w DuelWho) bool {
		players := duelView(t, s, w, duelEarly).Lineups.A.Players
		return players != nil && slices.ContainsFunc(*players, func(p draft.LineupPlayerJSON) bool { return p.NotAttested })
	}
	if !flagged(duelMgrA) || !flagged(duelAdmin) || flagged(duelMgrB) {
		t.Errorf("flagged for its manager %v, an admin %v, the opponent %v", flagged(duelMgrA), flagged(duelAdmin), flagged(duelMgrB))
	}
	duelDo(t, s, duelMgrA, duelCheckIn, draft.DuelCommand{Type: draft.ActCheckIn})
	duelDo(t, s, duelMgrB, duelCheckIn, draft.DuelCommand{Type: draft.ActCheckIn})
	roll := draft.DuelCommand{Type: draft.ActRoll, Value: 9}
	duelRefused(t, s, duelMgrA, duelRolling, roll, draft.ErrBlocked)
	for name, c := range map[string]struct {
		who  DuelWho
		want string
	}{"own manager": {duelMgrA, "attestation_a"}, "opponent": {duelMgrB, "lineup_a"}, "spectator": {duelNobody, "lineup_a"}} {
		v := duelView(t, s, c.who, duelRolling)
		if !slices.Equal(v.Blockers, []string{c.want}) {
			t.Errorf("%s sees %v, want %s", name, v.Blockers, c.want)
		}
		if own := c.want == "attestation_a"; v.Lineups.A.Submitted != own || (v.Lineups.A.Players != nil) != own {
			t.Errorf("%s sees the lineup %+v", name, v.Lineups.A)
		}
	}

	// Once the roll has begun the lineup can't change, so it stands.
	if err := s.AttestMinimumAge(ctx, 4, 1, 1, admin, duelRolling); err != nil {
		t.Fatal(err)
	}
	duelDo(t, s, duelMgrA, duelRolling, roll)
	if err := s.WithdrawAttestation(ctx, 4, 1, 1, "Wieder falsch", admin, duelRolling); err != nil {
		t.Fatal(err)
	}
	duelDo(t, s, duelMgrB, duelRolling, draft.DuelCommand{Type: draft.ActRoll, Value: 4})
}

func TestWithdrawnAttestationIsReplacedInTheLineup(t *testing.T) {
	s := duelLeague(t)
	duelDo(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 4))
	if err := s.WithdrawAttestation(context.Background(), 4, 1, 4, "Falsch", ptr[int64](1), duelEarly); err != nil {
		t.Fatal(err)
	}
	duelDo(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 5))
	if got := duelView(t, s, duelMgrA, duelEarly).Blockers; slices.Contains(got, "attestation_a") || slices.Contains(got, "lineup_a") {
		t.Errorf("blockers after the replacement: %v", got)
	}
}

func TestWithdrawnAttestationKeepsPublishedResults(t *testing.T) {
	s := duelLeague(t)
	duelToReview(t, s)
	rev := duelRevision(t, s, duelAfter)
	duelDo(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActConfirm, Revision: rev})
	if done := duelDo(t, s, duelMgrB, duelAfter, draft.DuelCommand{Type: draft.ActConfirm, Revision: rev}); done.Published == nil {
		t.Fatal("the duel isn't published")
	}
	results := func() (n int) {
		if err := s.db.QueryRow(`SELECT count(*) FROM dach_results r JOIN dach_result_tables t ON t.result_id = r.id
			WHERE r.match_id = 10 AND r.superseded_at IS NULL AND 1 IN (t.player_a, t.player_b)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := results()
	if err := s.WithdrawAttestation(context.Background(), 4, 1, 1, "Falsch", ptr[int64](1), duelAfter); err != nil {
		t.Fatal(err)
	}
	v := duelView(t, s, duelMgrA, duelAfter)
	if results() != before || before == 0 || v.Phase != draft.DuelPhasePublished || len(v.Blockers) != 0 || v.Lineups.A.Players == nil {
		t.Errorf("after the withdrawal: %d of %d tables, phase %s, blockers %v", results(), before, v.Phase, v.Blockers)
	}
}
