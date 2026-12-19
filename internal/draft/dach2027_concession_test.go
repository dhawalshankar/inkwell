package draft

import (
	"encoding/json"
	"testing"

	"inkwell/internal/league"
)

func concede(table int, rev int64) DuelCommand {
	return DuelCommand{Type: ActConcede, Table: table, Revision: rev}
}

func voidConcession(table int, rev int64, note string) DuelCommand {
	return DuelCommand{Type: ActVoidConcession, Table: table, Revision: rev, Note: note}
}

func TestDuelConcession(t *testing.T) {
	r := duelRoom("regular")
	toDuelPlaying(t, r)
	bo3(t, r, round2, 1, SideA)
	rev := duelState(t, r, round2).Revision

	duelIs(t, duelDo(r, mgrA, round2, concede(1, rev-1)), ErrRevision)
	duelIs(t, duelDo(r, memberA, round2, concede(1, rev)), ErrForbidden)
	forA := concede(1, rev)
	forA.Team = SideA
	duelIs(t, duelDo(r, mgrB, round2, forA), ErrForbidden)
	duelIs(t, duelDo(r, duelAdmin, round2, concede(1, rev)), ErrTeam)
	duelIs(t, duelDo(r, mgrA, round2, concede(DeciderTable, rev)), ErrTable)

	// a's player leads 1–0 and concedes: b wins the table 2–1.
	duelMust(t, r, mgrA, round2, concede(1, rev))
	s := duelState(t, r, round2)
	t1 := *s.table(1)
	if a, b := t1.Wins(); !t1.Done() || t1.Outcome() != SideB || a != 1 || b != 0 {
		t.Fatalf("conceded table %+v", t1)
	}
	if a, b := t1.ScoredWins(); a != 1 || b != 2 {
		t.Fatalf("scored %d–%d, want 1–2", a, b)
	}
	if s.Revision == rev {
		t.Fatal("a concession is a new result revision")
	}
	rev = s.Revision
	duelIs(t, duelDo(r, mgrA, round2, concede(1, rev)), ErrUnchanged)
	duelIs(t, duelDo(r, mgrA, round2, duelGame(1, 1, SideB)), ErrConceded)
	duelIs(t, duelDo(r, mgrA, round2, DuelCommand{Type: ActVoid, Table: 1, Game: 1}), ErrConceded)
	duelIs(t, duelDo(r, mgrA, round2, voidConcession(2, rev, "falsch")), ErrNotConceded)
	duelIs(t, duelDo(r, mgrB, round2, voidConcession(1, rev, "falsch")), ErrForbidden)
	duelIs(t, duelDo(r, mgrA, round2, voidConcession(1, rev, "")), ErrReason)

	// Taken back: the game stays, the table plays on.
	duelMust(t, r, mgrA, round2, voidConcession(1, rev, "versehentlich"))
	s = duelState(t, r, round2)
	if t1 := *s.table(1); t1.Done() || t1.Conceded != "" || len(t1.Games) != 1 {
		t.Fatalf("voided concession %+v", t1)
	}
	duelMust(t, r, mgrA, round2, concede(1, s.Revision))

	// b's player at table 3 concedes before the round starts.
	duelMust(t, r, mgrB, round2, concede(3, duelState(t, r, round2).Revision))
	bo3(t, r, round2, 2, SideA, SideA)
	duelIs(t, duelDo(r, mgrA, round2, DuelCommand{Type: ActStart, Table: 3}), ErrConceded)
	duelMust(t, r, mgrA, round2, DuelCommand{Type: ActStart, Table: 4})
	duelIs(t, duelDo(r, mgrA, round2, concede(4, 0)), ErrRevision)
	bo3(t, r, after, 4, SideB, SideB)

	s = duelState(t, r, after)
	if s.Phase != DuelPhaseReview {
		t.Fatalf("phase %s", s.Phase)
	}
	res := s.Result()
	if res.MatchesA != 2 || res.MatchesB != 2 || res.GamesA != 5 || res.GamesB != 4 || res.Winner != SideA || res.PointsA != 3 {
		t.Fatalf("result %+v", res)
	}
	sc, err := league.ScoreDuel(s.LeagueDuel())
	if err != nil || sc.Winner != league.SideA || sc.GamesA != 5 || sc.GamesB != 4 {
		t.Fatalf("league score %+v, %v", sc, err)
	}

	// A correction in review lapses a confirmation given before it.
	duelMust(t, r, mgrB, after, DuelCommand{Type: ActConfirm, Revision: s.Revision})
	duelMust(t, r, mgrB, after, voidConcession(3, s.Revision, "Spieler war doch da"))
	duelIs(t, duelDo(r, mgrB, after, concede(4, duelState(t, r, after).Revision)), ErrConcession)
	duelMust(t, r, mgrB, after, concede(3, duelState(t, r, after).Revision))
	s = duelState(t, r, after)
	if s.Confirmed[SideB] == s.Revision {
		t.Fatal("confirmation survived a correction")
	}
	duelMust(t, r, mgrA, after, DuelCommand{Type: ActConfirm, Revision: s.Revision})
	duelMust(t, r, mgrB, after, DuelCommand{Type: ActConfirm, Revision: s.Revision})
	s = duelState(t, r, after)
	last := r.Events[len(r.Events)-1]
	var p publishP
	if s.Phase != DuelPhasePublished || last.Type != EvPublish {
		t.Fatalf("not published: %s %s", s.Phase, last.Type)
	}
	if err := json.Unmarshal(last.Payload, &p); err != nil || p.Result.GamesA != 5 || p.Result.GamesB != 4 {
		t.Fatalf("publish payload %s", last.Payload)
	}
	duelIs(t, duelDo(r, mgrA, after, voidConcession(1, s.Revision, "x")), ErrPhase)
}

func TestDuelConcessionByAdminAfterPublication(t *testing.T) {
	r := duelRoom("regular")
	toDuelPlaying(t, r)
	playAll(t, r, []string{"a", "a"}, []string{"b", "b"}, []string{"a", "b", "a"}, []string{"b", "a", "b"})
	s := duelState(t, r, after)
	duelMust(t, r, mgrA, after, DuelCommand{Type: ActConfirm, Revision: s.Revision})
	duelMust(t, r, mgrB, after, DuelCommand{Type: ActConfirm, Revision: s.Revision})
	if s = duelState(t, r, after); s.Phase != DuelPhasePublished {
		t.Fatalf("phase %s", s.Phase)
	}

	// Table 2 was really conceded by a's player after b won game one.
	duelMust(t, r, duelAdmin, after, DuelCommand{Type: ActVoid, Table: 2, Game: 2})
	c := concede(2, duelState(t, r, after).Revision)
	c.Team = SideA
	duelMust(t, r, duelAdmin, after, c)
	s = duelState(t, r, after)
	t2 := *s.table(2)
	if a, b := t2.Wins(); t2.Conceded != SideA || a != 0 || b != 1 {
		t.Fatalf("table 2 %+v", t2)
	}
	if s.Phase != DuelPhaseReview || s.PublishedRevision == s.Revision {
		t.Fatalf("a correction after publication needs new confirmations: %s", s.Phase)
	}
	if res := s.Result(); res.GamesA != 5 || res.GamesB != 5 || res.MatchesB != 2 {
		t.Fatalf("result %+v", res)
	}
}

func TestDuelConcessionProjection(t *testing.T) {
	r := duelRoom("regular")
	toDuelPlaying(t, r)
	bo3(t, r, round2, 1, SideB)
	c := concede(1, duelState(t, r, round2).Revision)
	c.Note = "Spieler muss weg"
	duelMust(t, r, mgrB, round2, c)
	s := duelState(t, r, round2)

	for _, tc := range []struct {
		name string
		a    DuelActor
		note bool
	}{{"team", mgrA, true}, {"spectator", viewer, false}} {
		v := ProjectDuel(*r, s, tc.a, round2)
		if len(v.Tables) == 0 {
			t.Fatalf("%s: no tables", tc.name)
		}
		tj := v.Tables[0]
		if tj.Conceded == nil || *tj.Conceded != SideB || !tj.Done || tj.Outcome == nil || *tj.Outcome != SideA ||
			tj.Score != (ScoreJSON{2, 1}) || len(tj.Games) != 1 {
			t.Fatalf("%s: table %+v", tc.name, tj)
		}
		if tc.a.Role == RoleTeam && !hasAct(v.Viewer.Can, ActConcede) {
			t.Errorf("%s may not concede: %v", tc.name, v.Viewer.Can)
		}
		found := false
		for _, e := range v.Log {
			if e.Type != EvConcede {
				continue
			}
			found = true
			if _, ok := e.Data["note"]; ok != tc.note {
				t.Errorf("%s: note shown %v", tc.name, ok)
			}
		}
		if !found {
			t.Errorf("%s: no concede in log", tc.name)
		}
	}
}

func hasAct(can []string, act string) bool {
	for _, c := range can {
		if c == act {
			return true
		}
	}
	return false
}
