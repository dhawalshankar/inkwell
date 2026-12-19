package draft

import (
	"encoding/json"
	"strings"
	"testing"
)

func watch(table int, key string) DuelCommand {
	return DuelCommand{Type: ActObserver, Table: table, Observer: key}
}

// observerRoom adds to duelRoom a staff account 900 of team a, account 901
// serving both teams, and account 902 of team b.
func observerRoom() *DuelRoom {
	r := duelRoom("regular")
	r.Observers = append(r.Observers,
		DuelObserver{Key: "account:900", TeamID: 10, Name: "Coach"},
		DuelObserver{Key: "account:901", TeamID: 10, Name: "Both", Conflict: true},
		DuelObserver{Key: "account:901", TeamID: 20, Name: "Both", Conflict: true},
		DuelObserver{Key: "account:902", TeamID: 20, Name: "Trainerin"})
	return r
}

func seatAll(t *testing.T, r *DuelRoom) {
	t.Helper()
	duelMust(t, r, mgrA, rolling, seat(1))
	duelMust(t, r, mgrB, rolling, seat(11), seat(12))
	duelMust(t, r, mgrA, rolling, seat(2))
	duelMust(t, r, mgrB, rolling, seat(13))
	duelMust(t, r, mgrA, rolling, seat(3))
}

func TestDuelObserverKeys(t *testing.T) {
	r := observerRoom()
	toSeating(t, r)
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "account:901")), ErrObserverConflict)
	duelIs(t, duelDo(r, mgrB, rolling, watch(1, "account:901")), ErrObserverConflict)
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "account:902")), ErrObserver)
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "account:903")), ErrObserver)
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "player:11")), ErrObserver)
	for _, k := range []string{"", "player:01", "staff:900", "account:-1", "900"} {
		duelIs(t, duelDo(r, mgrA, rolling, watch(1, k)), ErrObserver)
	}
	duelIs(t, duelDo(r, mgrA, rolling, watch(5, "account:900")), ErrTable)
	duelIs(t, duelDo(r, memberA, rolling, watch(1, "account:900")), ErrForbidden)
	duelIs(t, duelDo(r, onCall, rolling, watch(1, "account:900")), ErrForbidden)

	duelMust(t, r, mgrA, rolling, watch(1, "account:900"))
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "account:900")), ErrUnchanged)
	// One table per round: not table 2 at the same time, but round 2 is fine.
	duelIs(t, duelDo(r, mgrA, rolling, watch(2, "account:900")), ErrObserver)
	duelMust(t, r, mgrA, rolling, watch(3, "account:900"))
	duelMust(t, r, mgrB, rolling, watch(1, "account:902"))
	// An admin appoints for a team, by key or by a bare player.
	duelMust(t, r, duelAdmin, rolling, DuelCommand{Type: ActObserver, Team: SideB, Table: 2, Player: 15})

	s := duelState(t, r, rolling)
	if s.Tables[0].ObserverA != "account:900" || s.Tables[2].ObserverA != "account:900" || s.Tables[1].ObserverB != "player:15" {
		t.Fatalf("observers: %+v", s.Tables)
	}
	var p map[string]any
	last := r.Events[len(r.Events)-1]
	if err := json.Unmarshal(last.Payload, &p); err != nil || p["observer"] != "player:15" || p["player"] != float64(15) {
		t.Fatalf("player payload %s", last.Payload)
	}

	// A player watching round 1 can't sit in round 1.
	duelMust(t, r, mgrA, rolling, watch(2, "player:1"))
	duelIs(t, duelDo(r, mgrA, rolling, seat(1)), ErrPlayer)
}

func TestDuelObserverProjection(t *testing.T) {
	r := observerRoom()
	toSeating(t, r)
	seatAll(t, r)
	duelMust(t, r, mgrA, rolling, watch(1, "account:900"))
	duelMust(t, r, mgrB, rolling, watch(1, "account:902"))
	s := duelState(t, r, rolling)

	own := ProjectDuel(*r, s, mgrA, rolling).Tables[0]
	if o := own.A.Observer; o == nil || o.Name != "Coach" || o.Key != "account:900" || o.Lapsed {
		t.Fatalf("own observer: %+v", o)
	}
	if o := own.B.Observer; o == nil || o.Name != "Trainerin" || o.Key != "" {
		t.Fatalf("other team's observer: %+v", o)
	}
	if o := ProjectDuel(*r, s, duelAdmin, rolling).Tables[0].B.Observer; o == nil || o.Key != "account:902" {
		t.Fatalf("admin: %+v", o)
	}
	if v := ProjectDuel(*r, s, viewer, rolling); len(v.Tables) > 0 && (v.Tables[0].A.Observer != nil || v.Tables[0].B.Observer != nil) {
		t.Fatal("spectators see observers")
	}
	for _, e := range ProjectDuel(*r, s, mgrA, rolling).Log {
		if e.Type != EvObserver {
			continue
		}
		team, _ := e.Data["team"].(string)
		_, hasKey := e.Data["observer"]
		if (team == SideA) != hasKey {
			t.Errorf("log entry %d for team %s: %v", e.Seq, team, e.Data)
		}
	}
	for _, e := range ProjectDuel(*r, s, viewer, rolling).Log {
		if e.Type == EvObserver {
			t.Error("spectator log shows observers")
		}
	}
	if c := s.ObserverCandidates(SideA); len(c) != 8 || c[len(c)-1].Key != "account:900" {
		t.Errorf("candidates: %+v", c)
	}
}

func TestDuelObserverLapses(t *testing.T) {
	r := observerRoom()
	toSeating(t, r)
	seatAll(t, r)
	duelMust(t, r, mgrA, rolling, watch(1, "account:900"))
	duelMust(t, r, mgrB, rolling, watch(1, "account:902"))

	// The staff grant is revoked before the table starts.
	r.Observers = r.Observers[:len(r.Observers)-4]
	r.Observers = append(r.Observers, DuelObserver{Key: "account:902", TeamID: 20, Name: "Trainerin"})
	r.ObserverNames = map[string]string{"account:900": "Coach"}
	duelIs(t, duelDo(r, mgrA, kickoff, DuelCommand{Type: ActStart, Table: 1}), ErrObserverLapsed)
	s := duelState(t, r, kickoff)
	if o := ProjectDuel(*r, s, mgrB, kickoff).Tables[0].A.Observer; o == nil || !o.Lapsed || o.Name != "Coach" {
		t.Fatalf("lapsed observer: %+v", o)
	}
	duelIs(t, duelDo(r, mgrA, kickoff, watch(1, "account:900")), ErrObserver)
	duelMust(t, r, mgrA, kickoff, watch(1, "player:5"))
	duelMust(t, r, mgrA, kickoff, DuelCommand{Type: ActStart, Table: 1})

	// Once the table runs, a later revocation changes nothing in the room.
	r.Observers = r.Observers[:0]
	s = duelState(t, r, kickoff)
	if o := ProjectDuel(*r, s, mgrA, kickoff).Tables[0].A.Observer; o == nil || o.Lapsed || o.Name != "Spieler 5" {
		t.Fatalf("observer of a started table: %+v", o)
	}
	duelIs(t, duelDo(r, mgrA, kickoff, watch(1, "player:6")), ErrStarted)
}

// Rooms recorded before observer keys stored a bare roster player.
func TestDuelObserverLegacyEvents(t *testing.T) {
	r := observerRoom()
	toSeating(t, r)
	seatAll(t, r)
	s := duelState(t, r, rolling)
	legacy := event(EvObserver, ptr(int64(10)), ptr(int64(1001)), rolling, map[string]any{"team": SideA, "table": 1, "player": 5})
	legacy.Seq = s.Seq + 1
	r.Events = append(r.Events, legacy)
	s = duelState(t, r, rolling)
	if s.Tables[0].ObserverA != "player:5" {
		t.Fatalf("legacy observer: %q", s.Tables[0].ObserverA)
	}
	duelIs(t, duelDo(r, mgrA, rolling, watch(1, "player:5")), ErrUnchanged)
	duelIs(t, duelDo(r, mgrA, rolling, watch(2, "player:5")), ErrObserver)
	if v := ProjectDuel(*r, s, mgrA, rolling); v.Tables[0].A.Observer == nil || !strings.HasPrefix(v.Tables[0].A.Observer.Name, "Spieler 5") {
		t.Fatalf("legacy observer view: %+v", v.Tables[0].A.Observer)
	}
}

// Observers appointed at check-in, before any seat, show to participants.
func TestDuelObserverBeforeSeating(t *testing.T) {
	r := observerRoom()
	toRoll(t, r)
	duelMust(t, r, mgrA, rolling, watch(2, "account:900"))
	s := duelState(t, r, rolling)
	v := ProjectDuel(*r, s, mgrA, rolling)
	if len(v.Tables) != 1 || v.Tables[0].No != 2 || v.Tables[0].A.Observer == nil || v.Tables[0].A.Observer.Key != "account:900" {
		t.Fatalf("tables: %+v", v.Tables)
	}
	if v := ProjectDuel(*r, s, viewer, rolling); len(v.Tables) != 0 {
		t.Fatalf("spectator tables: %+v", v.Tables)
	}
}
