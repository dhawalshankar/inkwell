package draft

import (
	"errors"
	"testing"
	"time"
)

var kickoff = time.Date(2026, 11, 16, 18, 30, 0, 0, time.UTC)

func before(d time.Duration) time.Time { return kickoff.Add(-d) }

var (
	teamA     = Actor{1001, Viewer{RoleTeam, SideA}}
	teamB     = Actor{1002, Viewer{RoleTeam, SideB}}
	judge     = Actor{5, Viewer{RoleJudge, ""}}
	admin     = Actor{1, Viewer{RoleAdmin, ""}}
	spectator = Actor{0, Viewer{RoleSpectator, ""}}
)

// room is a match of teams 10 (a) and 20 (b) at kickoff with three decks
// each: 7101-7103 for a, 7201-7203 for b.
func room(stage string) *Room {
	start := kickoff
	r := &Room{
		Match: Match{ID: 1, SeasonID: 1, TeamA: 10, TeamB: 20, Stage: stage, ScheduledAt: &start, JudgeID: ptr(int64(5))},
		TeamA: Team{10, "a-team", "A-Team"}, TeamB: Team{20, "b-team", "B-Team"},
	}
	submitted := before(2 * time.Hour)
	inksB := []string{"amethyst", "ruby_steel", "emerald_sapphire"}
	for i, ink := range []string{"amber_steel", "ruby_sapphire", "emerald"} {
		r.Decks = append(r.Decks,
			Deck{ID: int64(7101 + i), TeamID: 10, PlayerID: int64(1 + i), Slot: i + 1, Inks: ink, Player: "Spieler A" + string(rune('1'+i)),
				PlayerSlug: "spieler-a" + string(rune('1'+i)), List: "4 SECRET-A" + string(rune('1'+i)), SubmittedAt: &submitted},
			Deck{ID: int64(7201 + i), TeamID: 20, PlayerID: int64(4 + i), Slot: i + 1, Inks: inksB[i], Player: "Spieler B" + string(rune('1'+i)),
				PlayerSlug: "spieler-b" + string(rune('1'+i)), List: "4 SECRET-B" + string(rune('1'+i)), SubmittedAt: &submitted})
	}
	return r
}

func do(r *Room, a Actor, now time.Time, cmd Command) error {
	s, err := Replay(*r, now)
	if err != nil {
		return err
	}
	evs, err := Validate(s, cmd, a, now)
	if err != nil {
		return err
	}
	r.Events = append(r.Events, evs...)
	// What the store writes along with these events.
	for _, e := range evs {
		switch e.Type {
		case EvSeated:
			r.Match.IsLive, r.Match.Published = true, true
		case EvFinish:
			r.Match.IsLive = false
		}
	}
	return nil
}

func must(t *testing.T, r *Room, a Actor, now time.Time, cmds ...Command) {
	t.Helper()
	for _, c := range cmds {
		if err := do(r, a, now, c); err != nil {
			t.Fatalf("%+v by %s: %v", c, a.Role, err)
		}
	}
}

func phase(t *testing.T, r *Room, now time.Time) string {
	t.Helper()
	s, err := Replay(*r, now)
	if err != nil {
		t.Fatal(err)
	}
	return s.Phase
}

var seeding = before(5 * time.Minute)

func approveAll(t *testing.T, r *Room) {
	t.Helper()
	for _, d := range r.Decks {
		must(t, r, judge, before(50*time.Minute), Command{Type: ActApprove, Deck: d.ID})
	}
}

// toPickStart: all approved, a wins the roll 15:3.
func toPickStart(t *testing.T, r *Room) {
	t.Helper()
	approveAll(t, r)
	must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 15})
	must(t, r, teamB, seeding, Command{Type: ActRoll, Value: 3})
}

// toPlaying: a starts with 7101 and counters with 7102, b starts with 7201
// and counters with 7202.
func toPlaying(t *testing.T, r *Room) {
	t.Helper()
	toPickStart(t, r)
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101})
	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201})
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7102})
	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7202})
}

func game(table, no int, winner string, overtime ...bool) Command {
	return Command{Type: ActGame, Table: table, Game: no, Winner: winner, Overtime: len(overtime) > 0 && overtime[0]}
}

// toLevel: 3:3 after three tables.
func toLevel(t *testing.T, r *Room) {
	t.Helper()
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(1, 1, "a"), game(1, 2, "b"), game(2, 1, "a"), game(2, 2, "b"), game(3, 1, "a"), game(3, 2, "b"))
}

func TestTransitions(t *testing.T) {
	cases := []struct {
		name  string
		stage string
		setup func(t *testing.T, r *Room)
		actor Actor
		now   time.Time
		cmd   Command
		err   error
		phase string
	}{
		{"before the lists nothing is reviewed", "regular", nil, judge, before(2 * time.Hour), Command{Type: ActApprove, Deck: 7101}, ErrPhase, PhaseWaiting},
		{"the judge opens early", "regular", nil, judge, before(2 * time.Hour), Command{Type: ActOpen}, nil, PhasePreparation},
		{"an admin opens", "regular", nil, admin, before(2 * time.Hour), Command{Type: ActOpen}, nil, PhasePreparation},
		{"a team can't open", "regular", nil, teamA, before(2 * time.Hour), Command{Type: ActOpen}, ErrForbidden, PhaseWaiting},
		{"a spectator can't open", "regular", nil, spectator, before(2 * time.Hour), Command{Type: ActOpen}, ErrForbidden, PhaseWaiting},
		{"open twice", "regular", func(t *testing.T, r *Room) { must(t, r, judge, before(2*time.Hour), Command{Type: ActOpen}) },
			judge, before(2 * time.Hour), Command{Type: ActOpen}, ErrOpened, PhasePreparation},
		{"open after the seeding started", "regular", toPickStart, judge, seeding, Command{Type: ActOpen}, ErrPhase, PhasePickStart},
		{"the judge approves in the check", "regular", nil, judge, before(50 * time.Minute), Command{Type: ActApprove, Deck: 7101}, nil, PhaseCheck},
		{"a team can't approve", "regular", nil, teamA, before(50 * time.Minute), Command{Type: ActApprove, Deck: 7101}, ErrForbidden, PhaseCheck},
		{"an unknown deck", "regular", nil, judge, before(50 * time.Minute), Command{Type: ActApprove, Deck: 9999}, ErrDeck, PhaseCheck},
		{"approve twice", "regular", func(t *testing.T, r *Room) {
			must(t, r, judge, before(50*time.Minute), Command{Type: ActApprove, Deck: 7101})
		}, judge, before(50 * time.Minute), Command{Type: ActApprove, Deck: 7101}, ErrUnchanged, PhaseCheck},
		{"a rejection needs a reason", "regular", nil, judge, before(50 * time.Minute), Command{Type: ActReject, Deck: 7101, Reason: "  "}, ErrReason, PhaseCheck},
		{"a rejection with a reason", "regular", nil, judge, before(20 * time.Minute), Command{Type: ActReject, Deck: 7101, Reason: "Zu wenige Karten"}, nil, PhasePreparation},
		{"all approved before the seeding gate", "regular", approveAll, judge, before(20 * time.Minute), Command{Type: ActReject, Deck: 7101, Reason: "x"}, nil, PhasePreparation},
		{"all approved at the seeding gate rolls", "regular", approveAll, teamA, seeding, Command{Type: ActRoll, Value: 4}, nil, PhaseRoll},
		{"not all approved: no roll", "regular", nil, teamA, seeding, Command{Type: ActRoll}, ErrPhase, PhasePreparation},
		{"override starts the seeding", "regular", nil, judge, seeding, Command{Type: ActOverride, Note: "Liste per Mail"}, nil, PhaseRoll},
		{"override needs three decks each", "regular", func(t *testing.T, r *Room) { r.Decks = r.Decks[:5] },
			judge, seeding, Command{Type: ActOverride}, ErrOverride, PhasePreparation},
		{"override twice", "regular", func(t *testing.T, r *Room) { must(t, r, judge, seeding, Command{Type: ActOverride}) },
			judge, seeding, Command{Type: ActOverride}, ErrOverridden, PhaseRoll},
		{"a team can't override", "regular", nil, teamA, seeding, Command{Type: ActOverride}, ErrForbidden, PhasePreparation},
		{"roll twice", "regular", func(t *testing.T, r *Room) {
			approveAll(t, r)
			must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 9})
		}, teamA, seeding, Command{Type: ActRoll}, ErrRolled, PhaseRoll},
		{"the judge doesn't roll", "regular", approveAll, judge, seeding, Command{Type: ActRoll}, ErrForbidden, PhaseRoll},
		{"an admin names the team", "regular", approveAll, admin, seeding, Command{Type: ActRoll}, ErrTeam, PhaseRoll},
		{"an admin rolls for a team", "regular", approveAll, admin, seeding, Command{Type: ActRoll, Team: SideB, Value: 2}, nil, PhaseRoll},
		{"a team can't roll for the other", "regular", approveAll, teamA, seeding, Command{Type: ActRoll, Team: SideB}, ErrForbidden, PhaseRoll},
		{"a tie rolls again", "regular", func(t *testing.T, r *Room) {
			approveAll(t, r)
			must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 7})
		}, teamB, seeding, Command{Type: ActRoll, Value: 7}, nil, PhaseRoll},
		{"no review once rolled", "regular", func(t *testing.T, r *Room) {
			approveAll(t, r)
			must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 7})
		}, judge, seeding, Command{Type: ActReject, Deck: 7101, Reason: "x"}, ErrPhase, PhaseRoll},
		{"the higher roll wins", "regular", func(t *testing.T, r *Room) {
			approveAll(t, r)
			must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 7})
		}, teamB, seeding, Command{Type: ActRoll, Value: 8}, nil, PhasePickStart},
		{"pick the other team's deck", "regular", toPickStart, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201}, ErrDeck, PhasePickStart},
		{"pick in the wrong round", "regular", toPickStart, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7101}, ErrRound, PhasePickStart},
		{"the judge doesn't pick", "regular", toPickStart, judge, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101}, ErrForbidden, PhasePickStart},
		{"one start pick stays hidden", "regular", toPickStart, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101}, nil, PhasePickStart},
		{"a start pick may change before the reveal", "regular", func(t *testing.T, r *Room) {
			toPickStart(t, r)
			must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101})
		}, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7103}, nil, PhasePickStart},
		{"both start picks reveal", "regular", func(t *testing.T, r *Room) {
			toPickStart(t, r)
			must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101})
		}, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201}, nil, PhasePickCounter},
		{"the start deck can't counter", "regular", func(t *testing.T, r *Room) {
			toPickStart(t, r)
			must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101})
			must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201})
		}, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7101}, ErrSameDeck, PhasePickCounter},
		{"both counter picks seat the tables", "regular", func(t *testing.T, r *Room) {
			toPickStart(t, r)
			must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7101})
			must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7201})
			must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7102})
		}, teamB, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7202}, nil, PhasePlaying},
		{"a team reports a game", "regular", toPlaying, teamB, kickoff, game(1, 1, "a"), nil, PhasePlaying},
		{"the first report counts", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(1, 1, "a"))
		}, teamB, kickoff, game(1, 1, "b"), ErrReported, PhasePlaying},
		{"the judge corrects", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(1, 1, "a"))
		}, judge, kickoff, game(1, 1, "b"), nil, PhasePlaying},
		{"a spectator can't report", "regular", toPlaying, spectator, kickoff, game(1, 1, "a"), ErrForbidden, PhasePlaying},
		{"game 2 before game 1", "regular", toPlaying, teamA, kickoff, game(2, 2, "a"), ErrGame, PhasePlaying},
		{"game 3", "regular", toPlaying, teamA, kickoff, game(1, 3, "a"), ErrGame, PhasePlaying},
		{"no such table", "regular", toPlaying, teamA, kickoff, game(4, 1, "a"), ErrTable, PhasePlaying},
		{"a draw needs overtime", "regular", toPlaying, teamA, kickoff, game(1, 1, "draw"), ErrWinner, PhasePlaying},
		{"a bad winner", "regular", toPlaying, teamA, kickoff, game(1, 1, "c"), ErrWinner, PhasePlaying},
		{"a drawn overtime game", "regular", toPlaying, teamA, kickoff, game(1, 1, "draw", true), nil, PhasePlaying},
		{"a table ends only after overtime", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(3, 1, "a"))
		}, teamA, kickoff, Command{Type: ActTableEnd, Table: 3}, ErrTableEnd, PhasePlaying},
		{"a table ends after an overtime game 1", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(3, 1, "a", true))
		}, teamB, kickoff, Command{Type: ActTableEnd, Table: 3}, nil, PhasePlaying},
		{"no game 2 at an ended table", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(3, 1, "a", true), Command{Type: ActTableEnd, Table: 3})
		}, teamA, kickoff, game(3, 2, "b"), ErrGame, PhasePlaying},
		{"a team can't void", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(1, 1, "a"))
		}, teamA, kickoff, Command{Type: ActVoid, Table: 1, Game: 1}, ErrForbidden, PhasePlaying},
		{"only the last game is voided", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(1, 1, "a"), game(1, 2, "a"))
		}, judge, kickoff, Command{Type: ActVoid, Table: 1, Game: 1}, ErrGame, PhasePlaying},
		{"the judge voids the last game", "regular", func(t *testing.T, r *Room) {
			toPlaying(t, r)
			must(t, r, teamA, kickoff, game(1, 1, "a"), game(1, 2, "a"))
		}, judge, kickoff, Command{Type: ActVoid, Table: 1, Game: 2}, nil, PhasePlaying},
		{"no finish while playing", "regular", toPlaying, judge, kickoff, Command{Type: ActFinish}, ErrPhase, PhasePlaying},
		{"a regular match may end level", "regular", toLevel, judge, kickoff, Command{Type: ActFinish}, nil, PhaseFinished},
		{"a team can't finish", "regular", toLevel, teamA, kickoff, Command{Type: ActFinish}, ErrForbidden, PhaseReview},
		{"the judge corrects in review", "regular", toLevel, judge, kickoff, game(3, 2, "a"), nil, PhaseReview},
		{"a team can't report in review", "regular", toLevel, teamA, kickoff, game(3, 2, "a"), ErrPhase, PhaseReview},
		{"nothing after the finish", "regular", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, judge, kickoff, Command{Type: ActFinish})
		}, judge, kickoff, game(3, 2, "a"), ErrPhase, PhaseFinished},
		{"a knockout level after three tables can't finish", "final", toLevel, judge, kickoff, Command{Type: ActFinish}, ErrPhase, PhaseDeciderPick},
		{"decider picks name the open table", "final", toLevel, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Table: 5, Deck: 7103}, ErrTable, PhaseDeciderPick},
		{"both decider picks seat table 4", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
		}, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Table: 4, Deck: 7201}, nil, PhasePlaying},
		{"a decider has one game", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
			must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
		}, teamA, kickoff, game(4, 2, "a"), ErrGame, PhasePlaying},
		{"a drawn decider opens the next", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
			must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
		}, teamA, kickoff, game(4, 1, "draw", true), nil, PhaseDeciderPick},
		{"no correction before an open decider", "final", toLevel, judge, kickoff, game(1, 1, "b"), ErrPhase, PhaseDeciderPick},
		{"a won decider goes to review", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
			must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
		}, teamA, kickoff, game(4, 1, "b"), nil, PhaseReview},
		{"no correction behind a seated decider", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
			must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
			must(t, r, teamA, kickoff, game(4, 1, "b"))
		}, judge, kickoff, game(3, 2, "a"), ErrDeciderOpen, PhaseReview},
		{"the knockout finishes after its decider", "final", func(t *testing.T, r *Room) {
			toLevel(t, r)
			must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
			must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
			must(t, r, teamA, kickoff, game(4, 1, "b"))
		}, judge, kickoff, Command{Type: ActFinish}, nil, PhaseFinished},
		{"warnings come from the judge", "regular", nil, teamA, kickoff, Command{Type: ActWarn, Team: SideB}, ErrForbidden, PhasePreparation},
		{"a warning names a team", "regular", nil, judge, kickoff, Command{Type: ActWarn}, ErrTeam, PhasePreparation},
		{"the judge warns", "regular", nil, judge, kickoff, Command{Type: ActWarn, Team: SideB, Warning: 3, CategoryName: "Verspätung"}, nil, PhasePreparation},
		{"unknown command", "regular", nil, judge, kickoff, Command{Type: "teleport"}, ErrCommand, PhasePreparation},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := room(c.stage)
			if c.setup != nil {
				c.setup(t, r)
			}
			err := do(r, c.actor, c.now, c.cmd)
			if !errors.Is(err, c.err) {
				t.Fatalf("err = %v, want %v", err, c.err)
			}
			if got := phase(t, r, c.now); got != c.phase {
				t.Errorf("phase = %s, want %s", got, c.phase)
			}
		})
	}
}

func lastType(r *Room) string { return r.Events[len(r.Events)-1].Type }

func TestFollowUps(t *testing.T) {
	r := room("regular")
	approveAll(t, r)
	must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 7})
	must(t, r, teamB, seeding, Command{Type: ActRoll, Value: 7})
	if got := lastType(r); got != EvRollResult {
		t.Fatalf("after the tie: %s, want roll_result", got)
	}
	s, _ := Replay(*r, seeding)
	if len(s.Rolls) != 1 || s.RollWinner != "" || s.rolled(SideA) {
		t.Fatalf("after a tie: rolls %+v, winner %q", s.Rolls, s.RollWinner)
	}
	must(t, r, teamB, seeding, Command{Type: ActRoll, Value: 2})
	must(t, r, teamA, seeding, Command{Type: ActRoll, Value: 1})
	s, _ = Replay(*r, seeding)
	if len(s.Rolls) != 2 || s.RollWinner != SideB {
		t.Fatalf("rolls %+v, winner %q, want b after round 2", s.Rolls, s.RollWinner)
	}
	for i, e := range r.Events {
		if e.Seq != int64(i+1) {
			t.Fatalf("event %d has seq %d", i, e.Seq)
		}
	}
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7103})
	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundStart, Deck: 7202})
	if got := lastType(r); got != EvReveal {
		t.Fatalf("after both start picks: %s, want reveal", got)
	}
	must(t, r, teamA, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7101})
	must(t, r, teamB, seeding, Command{Type: ActPick, Round: RoundCounter, Deck: 7203})
	s, _ = Replay(*r, kickoff)
	want := []struct {
		deckA, deckB int64
		aOnPlay      bool
	}{{7103, 7203, false}, {7101, 7202, true}, {7102, 7201, false}}
	if len(s.Tables) != 3 {
		t.Fatalf("tables %+v", s.Tables)
	}
	for i, w := range want {
		tb := s.Tables[i]
		if tb.No != i+1 || tb.DeckA != w.deckA || tb.DeckB != w.deckB || tb.AOnPlayG1 != w.aOnPlay {
			t.Errorf("table %d = %+v, want %+v (b won the roll: on the play at tables 1 and 3)", i+1, tb, w)
		}
		if d := s.decks[tb.DeckA]; tb.PlayerA != d.PlayerID || tb.InkA != d.Inks {
			t.Errorf("table %d seats player %d with %s, want the deck's", i+1, tb.PlayerA, tb.InkA)
		}
	}
	must(t, r, teamA, kickoff, game(2, 1, "a"), game(2, 2, "b"))
	s, _ = Replay(*r, kickoff)
	if g := s.Tables[1].Games; !g[0].AOnPlay || g[1].AOnPlay {
		t.Errorf("table 2 on the play: %+v, want a then b", g)
	}
}

func TestDeciderOnPlay(t *testing.T) {
	r := room("semi1")
	toLevel(t, r)
	if got := lastType(r); got != EvDeciderOpen {
		t.Fatalf("after 3:3: %s, want decider_open", got)
	}
	must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7103})
	must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7203})
	must(t, r, judge, kickoff, game(4, 1, "draw", true))
	must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7101})
	must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
	s, _ := Replay(*r, kickoff)
	if len(s.Tables) != 5 || !s.Tables[3].AOnPlayG1 || s.Tables[4].AOnPlayG1 {
		t.Fatalf("deciders %+v, want a (roll winner) on the play at 4, b at 5", s.Tables[3:])
	}
	tables, complete := s.Result()
	if len(tables) != 5 || complete {
		t.Errorf("Result = %d tables, complete %v", len(tables), complete)
	}
}

func TestResetStartsOver(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	r.Events = append(r.Events, Event{Seq: int64(len(r.Events) + 1), Type: EvReset, Payload: []byte("{}"), At: kickoff})
	s, err := Replay(*r, before(50*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if s.Phase != PhaseCheck || len(s.Tables) != 0 || s.Review(7101).Status != StatusPending || s.Seq != int64(len(r.Events)) {
		t.Errorf("after reset: phase %s, %d tables, deck %s, seq %d", s.Phase, len(s.Tables), s.Review(7101).Status, s.Seq)
	}
	must(t, r, judge, before(50*time.Minute), Command{Type: ActApprove, Deck: 7101})
	if got := r.Events[len(r.Events)-1].Seq; got != s.Seq+1 {
		t.Errorf("next event after reset has seq %d, want %d", got, s.Seq+1)
	}
}

func TestResubmitClearsTheReview(t *testing.T) {
	r := room("regular")
	must(t, r, judge, before(50*time.Minute), Command{Type: ActReject, Deck: 7101, Reason: "Illegal"})
	r.Events = append(r.Events, Event{Seq: 2, Type: EvDeckResubmit, Team: ptr(int64(10)),
		Payload: []byte(`{"deck":7101,"team":"a","slot":1,"inks":"amber","late":true}`), At: before(40 * time.Minute)})
	s, _ := Replay(*r, before(40*time.Minute))
	if s.Review(7101).Status != StatusPending {
		t.Errorf("after resubmit: %+v, want pending", s.Review(7101))
	}
}

func TestNextChange(t *testing.T) {
	r := room("regular")
	for _, c := range []struct {
		now  time.Time
		want *time.Time
	}{
		{before(2 * time.Hour), ptr(before(ListsBefore))},
		{before(ListsBefore), ptr(before(PrepBefore))},
		{before(20 * time.Minute), ptr(before(SeedingBefore))},
		{seeding, ptr(kickoff)},
		{kickoff, nil},
	} {
		s, _ := Replay(*r, c.now)
		got := s.NextChange()
		if (got == nil) != (c.want == nil) || (got != nil && !got.Equal(*c.want)) {
			t.Errorf("at %s: NextChange = %v, want %v", c.now, got, c.want)
		}
	}
	must(t, r, judge, before(2*time.Hour), Command{Type: ActOpen})
	if s, _ := Replay(*r, before(2*time.Hour)); s.NextChange() != nil {
		t.Errorf("an open room still waits for %v", s.NextChange())
	}
	undated := room("regular")
	undated.Match.ScheduledAt = nil
	if s, _ := Replay(*undated, kickoff); s.Phase != PhaseWaiting || s.NextChange() != nil {
		t.Errorf("undated: phase %s, next %v", s.Phase, s.NextChange())
	}
}

func TestCan(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	s, _ := Replay(*r, kickoff)
	for _, c := range []struct {
		v    Viewer
		want string
	}{
		{spectator.Viewer, "[]"},
		{teamA.Viewer, "[game table_end chat]"},
		{judge.Viewer, "[game void table_end chat warn]"},
		{admin.Viewer, "[game void table_end reset chat warn]"},
	} {
		if got := fmtList(s.Can(c.v, kickoff)); got != c.want {
			t.Errorf("%s can %s, want %s", c.v.Role, got, c.want)
		}
	}
}

func fmtList(l []string) string {
	out := "["
	for i, s := range l {
		if i > 0 {
			out += " "
		}
		out += s
	}
	return out + "]"
}

func TestStoppedRoomRefusesReports(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(1, 1, "a"))
	r.Match.IsLive, r.Match.Published = false, false
	for _, c := range []struct {
		a   Actor
		cmd Command
	}{{teamB, game(1, 2, "b")}, {judge, Command{Type: ActVoid, Table: 1, Game: 1}}, {judge, game(1, 1, "b")}} {
		if err := do(r, c.a, kickoff, c.cmd); !errors.Is(err, ErrStopped) {
			t.Errorf("%s by %s after the admin stopped the match: %v", c.cmd.Type, c.a.Role, err)
		}
	}
	s, _ := Replay(*r, kickoff)
	if !s.stopped() || len(s.Can(judge.Viewer, kickoff)) != 2 {
		t.Errorf("stopped %v, judge can %v", s.stopped(), s.Can(judge.Viewer, kickoff))
	}
}

func TestCorrectingOvertimeReopensTheTable(t *testing.T) {
	r := room("regular")
	toPlaying(t, r)
	must(t, r, teamA, kickoff, game(3, 1, "draw", true), Command{Type: ActTableEnd, Table: 3})
	must(t, r, judge, kickoff, game(3, 1, "a"))
	s, _ := Replay(*r, kickoff)
	if s.Tables[2].Ended || s.Tables[2].Done() {
		t.Fatalf("table 3 after the correction: %+v", s.Tables[2])
	}
	must(t, r, teamB, kickoff, game(3, 2, "b"))
}

// toStuck: a final level after deciders 4-9, all drawn in overtime.
func toStuck(t *testing.T, r *Room) {
	t.Helper()
	toLevel(t, r)
	for no := 4; no <= MaxTables; no++ {
		must(t, r, teamA, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7101})
		must(t, r, teamB, kickoff, Command{Type: ActPick, Round: RoundDecider, Deck: 7201})
		must(t, r, teamA, kickoff, game(no, 1, "draw", true))
	}
}

func TestAwardEndsAKnockoutLevelAfterTheLastDecider(t *testing.T) {
	r := room("final")
	toStuck(t, r)
	s, _ := Replay(*r, kickoff)
	if s.Phase != PhaseReview || fmtList(s.Can(judge.Viewer, kickoff)) != "[game void award chat warn]" {
		t.Fatalf("stuck: %s, judge can %v", s.Phase, s.Can(judge.Viewer, kickoff))
	}
	if err := do(r, judge, kickoff, Command{Type: ActFinish}); !errors.Is(err, ErrAward) {
		t.Errorf("plain finish: %v", err)
	}
	if err := do(r, judge, kickoff, Command{Type: ActAward}); !errors.Is(err, ErrTeam) {
		t.Errorf("award without a side: %v", err)
	}
	if err := do(r, teamA, kickoff, Command{Type: ActAward, Team: SideA}); !errors.Is(err, ErrForbidden) {
		t.Errorf("award by a team: %v", err)
	}
	must(t, r, judge, kickoff, Command{Type: ActAward, Team: SideB})
	s, _ = Replay(*r, kickoff)
	tables, complete := s.Result()
	last := tables[len(tables)-1].Games[0]
	if a, b := s.Score(); !complete || s.Phase != PhaseFinished || last.Winner != SideB || !last.Awarded || a != 3 || b != 4 {
		t.Errorf("awarded: complete %v, phase %s, last game %+v, score %d:%d", complete, s.Phase, last, a, b)
	}
	if err := do(room("final"), judge, kickoff, Command{Type: ActAward, Team: SideA}); !errors.Is(err, ErrPhase) {
		t.Errorf("award before the review: %v", err)
	}
	r2 := room("regular")
	toLevel(t, r2)
	if err := do(r2, judge, kickoff, Command{Type: ActAward, Team: SideA}); !errors.Is(err, ErrAward) {
		t.Errorf("award in a level regular match: %v", err)
	}
}
