package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"inkwell/internal/roster"
)

func voidOf(t *testing.T, s *Store, id int64, by *int64, now time.Time) error {
	t.Helper()
	return s.VoidDACHAddition(context.Background(), id, "Entered by mistake", by, now)
}

func startOf(t *testing.T, s *Store, id int64, slot int, by *int64, now time.Time) error {
	t.Helper()
	return s.CorrectDACHStart(context.Background(), id, slot, "Wrong matchday", by, now)
}

func activeIDs(ro DACHRoster) map[int64]bool {
	out := map[int64]bool{}
	for _, m := range ro.Active {
		out[m.PlayerID] = true
	}
	return out
}

func TestVoidDACHAddition(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 12)...)

	first, err := join(t, s, 1, 31, ptr[int64](12), ptr[int64](2), inMD1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := join(t, s, 1, 32, ptr[int64](11), ptr[int64](2), inMD2)
	if err != nil {
		t.Fatal(err)
	}
	if err := voidOf(t, s, first.MembershipID, ptr[int64](2), inMD2); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("manager voids: %v", err)
	}
	if err := voidOf(t, s, 999, admin, inMD2); !errors.Is(err, ErrNoMembership) {
		t.Fatalf("unknown membership: %v", err)
	}
	ro, _ := s.DACHRoster(ctx, 4, 1)
	for _, m := range ro.Active {
		if m.PlayerID == 1 {
			if err := voidOf(t, s, m.MembershipID, admin, inMD2); !errors.Is(err, ErrInitialMembership) {
				t.Fatalf("initial entry: %v", err)
			}
		}
	}

	if err := voidOf(t, s, first.MembershipID, admin, inMD2.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ro, _ = s.DACHRoster(ctx, 4, 1)
	if on := activeIDs(ro); on[31] || !on[12] || on[11] || !on[32] || len(ro.Active) != 12 || ro.AdditionsUsed != 1 || ro.AdditionsLeft != 1 {
		t.Fatalf("after voiding the first addition: %+v", ro)
	}
	kept := false
	for _, m := range ro.Former {
		kept = kept || m.PlayerID == 31 && m.Voided && m.LeftAt != nil
	}
	if !kept {
		t.Fatalf("the voided entry is gone: %+v", ro.Former)
	}
	if err := voidOf(t, s, first.MembershipID, admin, inMD2); !errors.Is(err, ErrMembershipVoided) {
		t.Fatalf("voided twice: %v", err)
	}
	if err := startOf(t, s, first.MembershipID, 3, admin, inMD2); !errors.Is(err, ErrMembershipVoided) {
		t.Fatalf("start of a voided entry: %v", err)
	}
	var action, reason string
	if err := s.db.QueryRow("SELECT action, detail ->> 'reason' FROM audit_log WHERE account_id = 1 ORDER BY id DESC LIMIT 1").Scan(&action, &reason); err != nil || action != "roster.void" || reason != "Entered by mistake" {
		t.Fatalf("audit: %s %q %v", action, reason, err)
	}

	if r, err := join(t, s, 1, 33, ptr[int64](12), ptr[int64](2), inMD2.Add(2*time.Hour)); err != nil || r.Kind != roster.KindAddition {
		t.Fatalf("the regained addition: %+v %v", r, err)
	}
	if err := voidOf(t, s, second.MembershipID, admin, inMD2.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 1); !activeIDs(ro)[11] || ro.AdditionsUsed != 1 {
		t.Fatalf("after voiding the second addition: %+v", ro)
	}
	// The mistaken entry doesn't make the next one a transfer.
	if r, err := join(t, s, 3, 31, nil, nil, inMD2.Add(4*time.Hour)); err != nil || r.Kind != roster.KindAddition {
		t.Fatalf("player of the voided addition joins another team: %+v %v", r, err)
	}
}

func TestVoidDACHAdditionAfterThePlayerLeft(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	r, err := join(t, s, 1, 31, nil, nil, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveDACHRoster(ctx, 4, 1, 31, nil, inMD2); err != nil {
		t.Fatal(err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 1); ro.AdditionsUsed != 1 {
		t.Fatalf("leaving gave the addition back: %+v", ro)
	}
	if err := voidOf(t, s, r.MembershipID, ptr[int64](1), inMD3); err != nil {
		t.Fatal(err)
	}
	ro, _ := s.DACHRoster(ctx, 4, 1)
	if ro.AdditionsUsed != 0 || len(ro.Former) != 1 || ro.Former[0].LeftAt == nil || *ro.Former[0].LeftAt != stamp(inMD2) {
		t.Fatalf("voided after leaving: %+v", ro)
	}
}

func TestVoidDACHTransfer(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	mustJoin(t, s, 3, preseason, span(19, 24)...)

	r, err := join(t, s, 1, 19, nil, admin, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	back, err := join(t, s, 3, 19, nil, admin, inMD2)
	if err != nil {
		t.Fatal(err)
	}
	if err := voidOf(t, s, r.MembershipID, admin, inMD2.Add(time.Hour)); !errors.Is(err, ErrLaterTransfer) {
		t.Fatalf("voided under a later transfer: %v", err)
	}
	if err := voidOf(t, s, back.MembershipID, admin, inMD2.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 1); !activeIDs(ro)[19] || ro.AdditionsUsed != 1 {
		t.Fatalf("back on the team the voided transfer left: %+v", ro)
	}
	if err := voidOf(t, s, r.MembershipID, admin, inMD2.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	ro, _ := s.DACHRoster(ctx, 4, 3)
	if !activeIDs(ro)[19] || ro.AdditionsUsed != 0 {
		t.Fatalf("back on the first team: %+v", ro)
	}
	for _, m := range ro.Active {
		if m.PlayerID == 19 && (m.Kind != roster.KindInitial || m.JoinedAt != stamp(preseason)) {
			t.Fatalf("the original stint goes on: %+v", m)
		}
	}
	if got, err := s.DACHTransferCandidates(ctx, 4, "Player"); err != nil || len(got) == 0 {
		t.Fatalf("candidates: %+v %v", got, err)
	} else {
		for _, c := range got {
			if c.ID == 19 && (c.Team.ID != 3 || !c.Active) {
				t.Fatalf("candidate 19: %+v", c)
			}
		}
	}
}

// Whoever has moved on, or whose place is taken, stays where they are.
func TestVoidDACHAdditionRestoresOnlyWhoCanReturn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		since func(t *testing.T, s *Store)
	}{
		{"on another roster", func(t *testing.T, s *Store) {
			if _, err := join(t, s, 3, 12, nil, ptr[int64](1), inMD1.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}},
		{"roster is full", func(t *testing.T, s *Store) {
			if err := s.LeaveDACHRoster(context.Background(), 4, 1, 31, nil, inMD1.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			mustJoin(t, s, 1, inMD1.Add(2*time.Hour), 32)
		}},
		{"came back and left again", func(t *testing.T, s *Store) {
			if _, err := join(t, s, 1, 12, ptr[int64](11), nil, inMD1.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if err := s.LeaveDACHRoster(context.Background(), 4, 1, 12, nil, inMD1.Add(2*time.Hour)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := dachLeague(t)
			mustJoin(t, s, 1, preseason, span(1, 12)...)
			mustJoin(t, s, 3, preseason, span(19, 24)...)
			r, err := join(t, s, 1, 31, ptr[int64](12), nil, inMD1)
			if err != nil {
				t.Fatal(err)
			}
			tc.since(t, s)
			if err := voidOf(t, s, r.MembershipID, ptr[int64](1), inMD2); err != nil {
				t.Fatal(err)
			}
			if ro, _ := s.DACHRoster(context.Background(), 4, 1); activeIDs(ro)[12] || activeIDs(ro)[31] {
				t.Fatalf("roster: %+v", ro)
			}
		})
	}
}

func TestCorrectDACHStart(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	r, err := join(t, s, 1, 31, nil, nil, inMD1)
	if err != nil || *r.Effective != 2 {
		t.Fatalf("addition: %+v %v", r, err)
	}

	var early *SlotTooEarlyError
	// Match 10 belongs to matchday 1 but is played during matchday 2.
	if err := startOf(t, s, r.MembershipID, 1, admin, inMD1); !errors.As(err, &early) || early.Earliest != 2 {
		t.Fatalf("start in the running matchday: %v", err)
	}
	for _, slot := range []int{-1, 5} {
		if err := startOf(t, s, r.MembershipID, slot, admin, inMD1); !errors.Is(err, ErrBadSlot) {
			t.Fatalf("slot %d: %v", slot, err)
		}
	}
	if err := startOf(t, s, r.MembershipID, 2, admin, inMD1); !errors.Is(err, ErrSlotUnchanged) {
		t.Fatalf("same slot: %v", err)
	}
	if err := startOf(t, s, r.MembershipID, 3, ptr[int64](2), inMD1); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("manager corrects: %v", err)
	}
	if err := startOf(t, s, r.MembershipID, 3, admin, inMD1); err != nil {
		t.Fatal(err)
	}
	lineup := []int64{1, 2, 3, 31}
	if err := s.CheckDACHLineup(ctx, 11, 1, lineup, inMD2); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("matchday 2 after the later start: %v", err)
	}
	// Corrected back well after matchday 2 began: what counts is the day they were registered.
	if err := startOf(t, s, r.MembershipID, 2, admin, inMD2); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckDACHLineup(ctx, 11, 1, lineup, inMD2); err != nil {
		t.Fatalf("matchday 2: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 10, 1, lineup, inMD2); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("postponed duel of matchday 1: %v", err)
	}
	var from, to int
	if err := s.db.QueryRow("SELECT detail ->> 'from', detail ->> 'to' FROM audit_log WHERE action = 'roster.correct' ORDER BY id DESC LIMIT 1").Scan(&from, &to); err != nil || from != 3 || to != 2 {
		t.Fatalf("audit: %d to %d, %v", from, to, err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 1); ro.AdditionsUsed != 1 {
		t.Fatalf("a corrected start changed the additions: %+v", ro)
	}
}

// A wrong ruling can be corrected too, within the last window's limits.
func TestCorrectDACHRuling(t *testing.T) {
	s := dachLeague(t)
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	r, err := join(t, s, 1, 31, nil, nil, inMD3)
	if err != nil || r.Effective != nil {
		t.Fatalf("addition in the last window: %+v %v", r, err)
	}
	if err := s.RuleDACHEffective(context.Background(), r.MembershipID, 3, "from now", admin, inMD3); err != nil {
		t.Fatal(err)
	}
	if err := startOf(t, s, r.MembershipID, 4, admin, inMD3); err != nil {
		t.Fatal(err)
	}
	var early *SlotTooEarlyError
	if err := startOf(t, s, r.MembershipID, 2, admin, inMD3); !errors.As(err, &early) || early.Earliest != 3 {
		t.Fatalf("before the last window: %v", err)
	}
}

func TestCorrectionsRespectLineupsAndResults(t *testing.T) {
	s := dachLeague(t)
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	r, err := join(t, s, 1, 31, nil, nil, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	refused := func(name string, played bool, err error) {
		t.Helper()
		var used *StintInUseError
		if !errors.As(err, &used) || used.MatchID != 11 || used.Slot != 2 || used.Played != played {
			t.Fatalf("%s: %v", name, err)
		}
	}
	lineup := func(seq int, player int64) {
		t.Helper()
		mustExec(t, s, `INSERT INTO room_events (match_id, seq, type, team_id, payload, created_at)
			VALUES (11, ?, 'lineup', 1, json_object('entries', json_array(json_object('player', ?, 'deck', 1))), ?)`, seq, player, stamp(inMD2))
	}
	lineup(1, 31)
	refused("void with a lineup", false, voidOf(t, s, r.MembershipID, admin, inMD2.Add(time.Hour)))
	refused("later start with a lineup", false, startOf(t, s, r.MembershipID, 3, admin, inMD2.Add(time.Hour)))

	mustExec(t, s, `INSERT INTO dach_results (id, match_id, revision, source, source_revision, digest, tables_a, tables_b, tables_drawn,
		games_a, games_b, points_a, points_b, winner, decided_by, published_at) VALUES (1, 11, 1, 'admin', 0, 'x', 4, 0, 0, 8, 0, 3, 0, 'a', 'tables', ?)`, stamp(inMD2.Add(time.Hour)))
	mustExec(t, s, `INSERT INTO dach_result_tables (result_id, table_no, kind, status, player_a, player_b, games_a, games_b, outcome)
		VALUES (1, 1, 'table', 'completed', 31, 13, 2, 0, 'a')`)
	refused("void after playing", true, voidOf(t, s, r.MembershipID, admin, inMD2.Add(2*time.Hour)))
	refused("later start after playing", true, startOf(t, s, r.MembershipID, 3, admin, inMD2.Add(2*time.Hour)))

	mustExec(t, s, "DELETE FROM dach_result_tables")
	mustExec(t, s, "DELETE FROM dach_results")
	lineup(2, 5)
	if err := voidOf(t, s, r.MembershipID, admin, inMD2.Add(3*time.Hour)); err != nil {
		t.Fatalf("void once the lineup names someone else: %v", err)
	}
}

func TestVoidedAdditionAndWithdrawnAttestation(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 12)...)
	r, err := join(t, s, 1, 31, ptr[int64](12), nil, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	withdraw := func(player int64) {
		t.Helper()
		if err := s.WithdrawAttestation(ctx, 4, 1, player, "Wrong person", admin, inMD1); err != nil {
			t.Fatal(err)
		}
	}
	withdraw(12)
	if err := voidOf(t, s, r.MembershipID, admin, inMD1.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ro, _ := s.DACHRoster(ctx, 4, 1)
	if !activeIDs(ro)[12] {
		t.Fatalf("the departed player didn't return: %+v", ro)
	}
	if err := s.CheckDACHLineup(ctx, 11, 1, []int64{1, 2, 3, 12}, inMD2); !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("returned without an attestation: %v", err)
	}

	// Still found for their attestation, but not as someone to transfer.
	c, err := s.DACHLatestStint(ctx, 4, 31)
	if err != nil || !c.Voided || c.Active || c.Team.ID != 1 {
		t.Fatalf("latest stint of the voided player: %+v %v", c, err)
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 3, PlayerID: 31, Transfer: true}, admin, inMD2); !errors.Is(err, ErrNoTransfer) {
		t.Fatalf("transfers from a voided entry: %v", err)
	}
	withdraw(31)
	if _, err := join(t, s, 3, 31, nil, nil, inMD2); !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("joins without an attestation: %v", err)
	}
	if err := s.AttestMinimumAge(ctx, 4, 1, 31, admin, inMD2); err != nil {
		t.Fatal(err)
	}
	if r, err := join(t, s, 3, 31, nil, nil, inMD2); err != nil || r.Kind != roster.KindAddition {
		t.Fatalf("joins once attested again: %+v %v", r, err)
	}
	if c, err := s.DACHLatestStint(ctx, 4, 31); err != nil || c.Voided || c.Team.ID != 3 {
		t.Fatalf("latest stint after joining: %+v %v", c, err)
	}
}

func TestVoidRestoresOnlyItsOwnReplacement(t *testing.T) {
	s := dachLeague(t)
	mustJoin(t, s, 1, preseason, span(1, 12)...)
	first, err := join(t, s, 1, 31, ptr[int64](11), nil, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, s, 1, 32, ptr[int64](12), nil, inMD1); err != nil {
		t.Fatal(err)
	}
	if err := voidOf(t, s, first.MembershipID, ptr[int64](1), inMD2); err != nil {
		t.Fatal(err)
	}
	ro, _ := s.DACHRoster(context.Background(), 4, 1)
	if on := activeIDs(ro); !on[11] || on[12] || !on[32] || len(ro.Active) != 12 {
		t.Fatalf("two replacements in the same second: %+v", ro)
	}
}
