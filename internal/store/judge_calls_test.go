package store

import (
	"context"
	"testing"

	"inkwell/internal/draft"
)

// Judges on call: 20 is neutral, 21 plays for team 1, 22 is staff of team 2.
func callLeague(t *testing.T) (s *Store, neutral, player, staff DuelWho) {
	t.Helper()
	s = duelLeague(t)
	mustExec(t, s, `
		INSERT INTO accounts (id, email, name, password_hash) VALUES
			(20, 'j1@example.org', 'Jo', 'x'), (21, 'j2@example.org', 'Kai', 'x'), (22, 'j3@example.org', '', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (20, 'judge'), (21, 'judge'), (22, 'judge');
		INSERT INTO player_accounts (player_id, account_id, reason, verified_at) VALUES (3, 21, 'Test', '2027-01-01T00:00:00Z');
		INSERT INTO team_staff (season_id, team_id, account_id, role, display_name, designated_at) VALUES (4, 2, 22, 'staff', 'Coach', '2027-02-01T00:00:00Z')`)
	judge := func(id int64) DuelWho { return DuelWho{Account: &id, Judge: true} }
	return s, judge(20), judge(21), judge(22)
}

func judgeCalls(t *testing.T, s *Store, account int64) []JudgeCall {
	t.Helper()
	list, err := s.JudgeCalls(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestJudgeCalls(t *testing.T) {
	s, neutral, player, staff := callLeague(t)
	duelToReview(t, s)
	take := func(seq int64) draft.DuelCommand {
		return draft.DuelCommand{Type: draft.ActTakeEscalation, Escalation: seq}
	}
	closing := func(seq int64) draft.DuelCommand {
		return draft.DuelCommand{Type: draft.ActCloseEscalation, Escalation: seq, Note: "geklärt"}
	}

	// Before a call a judge is a spectator like anyone else.
	if v := duelView(t, s, neutral, duelAfter); v.Viewer.Role != draft.RoleSpectator || v.Escalations != nil {
		t.Fatalf("a judge before any call: %+v", v.Viewer)
	}
	if got := judgeCalls(t, s, 20); len(got) != 0 {
		t.Fatalf("calls %+v", got)
	}

	duelDo(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActEscalate, Table: 2, Note: "Regelfrage"})
	duelDo(t, s, duelMgrB, duelAfter, draft.DuelCommand{Type: draft.ActEscalate, Note: "Kamera"})
	calls := judgeCalls(t, s, 20)
	if len(calls) != 2 {
		t.Fatalf("calls %+v", calls)
	}
	first, second := calls[0], calls[1]
	if first.MatchID != 10 || first.Table != 2 || first.Team == nil || *first.Team != "Soot Crows" || first.Note != "Regelfrage" ||
		first.TeamA.Name != "Soot Crows" || first.TeamB.Slug != "badgers" || first.MatchdayNo == nil || *first.MatchdayNo != 1 ||
		!first.At.Equal(duelAfter) || first.Taken || first.Conflict || second.Table != 0 || second.Seq <= first.Seq {
		t.Fatalf("calls %+v", calls)
	}
	for _, id := range []int64{21, 22} {
		if got := judgeCalls(t, s, id); len(got) != 2 || !got[0].Conflict {
			t.Errorf("account %d of a team: %+v", id, got)
		}
	}

	duelRefused(t, s, player, duelAfter, take(first.Seq), draft.ErrForbidden)
	duelRefused(t, s, staff, duelAfter, take(first.Seq), draft.ErrForbidden)
	duelRefused(t, s, who(20), duelAfter, take(first.Seq), draft.ErrForbidden)

	duelDo(t, s, neutral, duelAfter, take(first.Seq))
	duelRefused(t, s, duelAdmin, duelAfter, take(first.Seq), draft.ErrTaken)
	calls = judgeCalls(t, s, 20)
	if len(calls) != 2 || !calls[0].Taken || calls[0].TakenBy == nil || *calls[0].TakenBy != 20 || *calls[0].TakenByName != "Jo" || calls[1].Taken {
		t.Fatalf("after taking the first: %+v", calls)
	}

	// Another judge may close it, and a call needn't be taken to be closed.
	mustExec(t, s, "UPDATE player_accounts SET revoked_at = '2027-03-01T00:00:00Z' WHERE account_id = 21")
	duelDo(t, s, player, duelAfter, closing(first.Seq))
	duelDo(t, s, neutral, duelAfter, closing(second.Seq))
	if got := judgeCalls(t, s, 20); len(got) != 0 {
		t.Fatalf("closed calls still listed: %+v", got)
	}
}

func TestJudgeCallsEndWithAReset(t *testing.T) {
	s, neutral, _, _ := callLeague(t)
	duelToReview(t, s)
	duelDo(t, s, duelMgrA, duelAfter, draft.DuelCommand{Type: draft.ActEscalate, Note: "Regelfrage"})
	if v := duelView(t, s, neutral, duelAfter); v.Viewer.Role != draft.RoleJudge || len(*v.Escalations) != 1 {
		t.Fatalf("the judge sees %+v", v.Viewer)
	}
	duelDo(t, s, duelAdmin, duelAfter, draft.DuelCommand{Type: draft.ActReset, Note: "Neustart"})
	if got := judgeCalls(t, s, 20); len(got) != 0 {
		t.Errorf("calls after the reset: %+v", got)
	}
	if v := duelView(t, s, neutral, duelAfter); v.Viewer.Role != draft.RoleSpectator {
		t.Errorf("the judge stays %s after the reset", v.Viewer.Role)
	}
}
