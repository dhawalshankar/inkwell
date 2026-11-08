package draft

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func viewJSON(t *testing.T, r *Room, v Viewer, now time.Time) string {
	t.Helper()
	s, err := Replay(*r, now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(Project(*r, s, v, now))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func view(t *testing.T, r *Room, v Viewer, now time.Time) View {
	t.Helper()
	var out View
	if err := json.Unmarshal([]byte(viewJSON(t, r, v, now)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func noneOf(t *testing.T, who, body string, hidden ...string) {
	t.Helper()
	for _, h := range hidden {
		if strings.Contains(body, h) {
			t.Errorf("%s sees %q:\n%s", who, h, body)
		}
	}
}

func allOf(t *testing.T, who, body string, shown ...string) {
	t.Helper()
	for _, s := range shown {
		if !strings.Contains(body, s) {
			t.Errorf("%s doesn't see %q:\n%s", who, s, body)
		}
	}
}

var (
	listsA   = []string{"SECRET-A1", "SECRET-A2", "SECRET-A3"}
	listsB   = []string{"SECRET-B1", "SECRET-B2", "SECRET-B3"}
	deckIDsA = []string{"7101", "7102", "7103"}
	deckIDsB = []string{"7201", "7202", "7203"}
)

const reasonA = "REASON-ONLY-FOR-A"

func TestNothingHiddenLeaks(t *testing.T) {
	r := room("regular")
	must(t, r, judge, before(50*time.Minute), Command{Type: ActReject, Deck: 7101, Reason: reasonA})
	must(t, r, judge, before(50*time.Minute), Command{Type: ActWarn, Team: SideA, Warning: 1, CategoryName: "WARNCAT"})

	early := before(2 * time.Hour)
	noneOf(t, "the judge before the lists are due", viewJSON(t, r, judge.Viewer, early), append(listsA, listsB...)...)

	check := before(50 * time.Minute)
	spec := viewJSON(t, r, spectator.Viewer, check)
	noneOf(t, "a spectator in the check", spec, append(append(append(listsA, listsB...), deckIDsA...), reasonA, "WARNCAT", "amber", "Spieler")...)
	b := viewJSON(t, r, teamB.Viewer, check)
	noneOf(t, "team b in the check", b, append(append(listsA, deckIDsA...), reasonA, "Spieler A1", "amber_steel")...)
	allOf(t, "team b in the check", b, listsB[0], "WARNCAT")
	a := viewJSON(t, r, teamA.Viewer, check)
	allOf(t, "team a in the check", a, reasonA, listsA[0])
	noneOf(t, "team a in the check", a, append(listsB, deckIDsB...)...)
	allOf(t, "the judge in the check", viewJSON(t, r, judge.Viewer, check), append(append(listsA, listsB...), reasonA)...)

	prep := before(20 * time.Minute)
	b = viewJSON(t, r, teamB.Viewer, prep)
	allOf(t, "team b in preparation", b, "Spieler A1", "amber_steel")
	noneOf(t, "team b in preparation", b, append(append(listsA, deckIDsA...), reasonA)...)
	noneOf(t, "a spectator in preparation", viewJSON(t, r, spectator.Viewer, prep), "amber", "Spieler")

	approveAll(t, r)
	must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 20})
	must(t, r, teamB, seeding, Command{Type: ActRoll, Value: 1})
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7102})

	b = viewJSON(t, r, teamB.Viewer, seeding)
	noneOf(t, "team b while a's start pick is hidden", b, append(listsA, deckIDsA...)...)
	vb := view(t, r, teamB.Viewer, seeding)
	if !vb.Picks.A.Picked || vb.Picks.A.Deck != nil || vb.Picks.A.Slot != nil || vb.Picks.B.Picked {
		t.Errorf("team b's picks: %+v", vb.Picks)
	}
	va := view(t, r, teamA.Viewer, seeding)
	if va.Picks.A.Deck == nil || *va.Picks.A.Deck != 7102 || *va.Picks.A.Slot != 2 {
		t.Errorf("team a doesn't see its own pick: %+v", va.Picks)
	}
	noneOf(t, "a spectator during the picks", viewJSON(t, r, spectator.Viewer, seeding), append(deckIDsA, deckIDsB...)...)
	allOf(t, "the judge during the picks", viewJSON(t, r, judge.Viewer, seeding), `"deck":7102`)

	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201})
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7101})
	b = viewJSON(t, r, teamB.Viewer, seeding)
	noneOf(t, "team b while a's counter pick is hidden", b, append(listsA, deckIDsA...)...)
	vb = view(t, r, teamB.Viewer, seeding)
	if rev := vb.Picks.Revealed; rev == nil || *rev.A.Slot != 2 || rev.A.Deck != nil || *rev.B.Slot != 1 || *rev.B.Deck != 7201 {
		t.Errorf("team b's revealed start decks: %+v", vb.Picks.Revealed)
	}
	if view(t, r, spectator.Viewer, seeding).Picks.Revealed != nil {
		t.Error("a spectator sees the start decks before the tables are seated")
	}

	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7203})
	spec = viewJSON(t, r, spectator.Viewer, kickoff)
	allOf(t, "a spectator once seated", spec, "Spieler A1", "Spieler B3", "amber_steel")
	noneOf(t, "a spectator once seated", spec, append(append(append(listsA, listsB...), deckIDsA...), deckIDsB...)...)
	noneOf(t, "a spectator once seated", spec, reasonA, "WARNCAT")
	noneOf(t, "team b once seated", viewJSON(t, r, teamB.Viewer, kickoff), append(listsA, reasonA)...)
}

func TestViewShape(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(1, 1, "a"), game(3, 1, "draw", true))
	v := view(t, r, teamA.Viewer, kickoff)
	if v.MatchID != 1 || v.Seq != int64(len(r.Events)) || v.Phase != PhasePlaying || v.Viewer.Role != RoleTeam ||
		v.Viewer.Side == nil || *v.Viewer.Side != SideA || v.ServerNow != "2026-11-16T18:30:00Z" {
		t.Errorf("view head: %+v", v)
	}
	if v.Gates.Lists == nil || *v.Gates.Lists != "2026-11-16T17:30:00Z" || *v.Gates.Seeding != "2026-11-16T18:20:00Z" {
		t.Errorf("gates: %+v", v.Gates)
	}
	if v.Teams.A.Slug != "a-team" || len(v.Decks.A) != 3 || v.Decks.A[0].Status != StatusApproved {
		t.Errorf("teams %+v, decks %+v", v.Teams, v.Decks.A)
	}
	if v.Roll.Winner == nil || *v.Roll.Winner != SideA || len(v.Roll.Rounds) != 1 || *v.Roll.Rounds[0].A != 15 {
		t.Errorf("roll: %+v", v.Roll)
	}
	if v.Picks.Round != nil {
		t.Errorf("picks while playing: %+v", v.Picks)
	}
	if len(v.Tables) != 3 || v.Tables[0].Games[0].OnPlay != SideA || v.Tables[0].A.Deck == nil || v.Tables[0].B.Deck != nil ||
		v.Tables[2].Games[0].Winner != "draw" || !v.Tables[2].Games[0].Overtime || v.Tables[0].Done {
		t.Errorf("tables: %+v", v.Tables)
	}
	for i, want := range []string{SideB, SideB, SideB} {
		got := v.Tables[i].NextOnPlay
		if (got == nil) != (want == "") || (got != nil && *got != want) {
			t.Errorf("table %d nextOnPlay %v, want %q", i+1, got, want)
		}
	}
	if v.Score != (ScoreJSON{1, 0}) {
		t.Errorf("score %+v", v.Score)
	}
	if len(v.Log) != len(r.Events) || v.Log[0].Type != EvDeckApprove {
		t.Errorf("log %+v", v.Log)
	}
	if v.Warnings == nil {
		t.Error("a team gets no warnings list")
	}
	if s := view(t, r, spectator.Viewer, kickoff); s.Warnings != nil || s.Viewer.Side != nil || len(s.Viewer.Can) != 0 {
		t.Errorf("spectator: warnings %v, viewer %+v", s.Warnings, s.Viewer)
	}
}

func TestLateDecks(t *testing.T) {
	r := room("regular")
	late := before(40 * time.Minute)
	r.Decks[1].SubmittedAt = &late
	v := view(t, r, spectator.Viewer, before(30*time.Minute))
	if v.Decks.A[0].Late || !v.Decks.B[0].Late {
		t.Errorf("late flags: a %+v, b %+v", v.Decks.A[0], v.Decks.B[0])
	}
	r.Decks = r.Decks[2:]
	if v := view(t, r, spectator.Viewer, before(30*time.Minute)); v.Decks.A[0].Status != StatusMissing {
		t.Errorf("empty slot: %+v", v.Decks.A[0])
	}
}

func TestUnpublishedResultsStayWithTheParticipants(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(1, 1, "a"))
	r.Match.IsLive, r.Match.Published = false, false
	spec := view(t, r, spectator.Viewer, kickoff)
	if len(spec.Tables) != 0 || spec.Score != (ScoreJSON{}) || !spec.Stopped {
		t.Errorf("spectator of an unpublished room: tables %d, score %+v, stopped %v", len(spec.Tables), spec.Score, spec.Stopped)
	}
	for _, e := range spec.Log {
		if e.Type == EvGame || e.Type == EvSeated {
			t.Errorf("spectator log has %s", e.Type)
		}
	}
	noneOf(t, "a spectator of an unpublished room", viewJSON(t, r, spectator.Viewer, kickoff), "Spieler", "amber_steel")
	if a := view(t, r, teamA.Viewer, kickoff); len(a.Tables) != 3 || a.Score.A != 1 {
		t.Errorf("team a of an unpublished room: %d tables, %+v", len(a.Tables), a.Score)
	}
}

func TestViewRuleFlags(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(1, 1, "a"), game(1, 2, "b"), game(3, 1, "draw", true))
	v := view(t, r, judge.Viewer, kickoff)
	t1, t3 := v.Tables[0], v.Tables[2]
	if t1.Games[0].Voidable || !t1.Games[1].Voidable || t1.CanEnd || !t3.CanEnd || !t3.Games[0].Voidable || v.Tables[1].CanEnd {
		t.Errorf("table 1 %+v, table 3 %+v", t1, t3)
	}
}
