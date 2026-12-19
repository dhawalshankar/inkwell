package store

import (
	"context"
	"errors"
	"testing"

	"inkwell/internal/draft"
)

func TestDuelRoomObservers(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO accounts (id, email, name, password_hash) VALUES
		(6, 'six@example.org', 'Six', 'x'), (7, 'seven@example.org', 'Seven', 'x')`)
	if _, err := s.DesignateStaff(ctx, 4, 1, 6, StaffRoleStaff, "Coach Six", duelPtr(int64(1)), preseason); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO account_roles (account_id, role) VALUES (7, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 7, '2027-01-01T00:00:00Z'), (2, 7, '2027-01-01T00:00:00Z')`)

	duelDo(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 4))
	duelDo(t, s, duelMgrB, duelEarly, duelLineup(11, 12, 13, 14))
	duelDo(t, s, duelMgrA, duelCheckIn, draft.DuelCommand{Type: draft.ActCheckIn})
	duelDo(t, s, duelMgrB, duelCheckIn, draft.DuelCommand{Type: draft.ActCheckIn})
	duelDo(t, s, duelMgrA, duelRolling, draft.DuelCommand{Type: draft.ActRoll, Value: 15})
	duelDo(t, s, duelMgrB, duelRolling, draft.DuelCommand{Type: draft.ActRoll, Value: 3})
	seat := func(p int64) draft.DuelCommand { return draft.DuelCommand{Type: draft.ActSeat, Player: p} }
	duelDo(t, s, duelMgrA, duelRolling, seat(1))
	duelDo(t, s, duelMgrB, duelRolling, seat(11), seat(12))
	duelDo(t, s, duelMgrA, duelRolling, seat(2))
	duelDo(t, s, duelMgrB, duelRolling, seat(13))
	duelDo(t, s, duelMgrA, duelRolling, seat(3))

	watch := func(table int, key string) draft.DuelCommand {
		return draft.DuelCommand{Type: draft.ActObserver, Table: table, Observer: key}
	}
	duelRefused(t, s, duelMgrA, duelRolling, watch(1, "account:7"), draft.ErrObserverConflict)
	duelRefused(t, s, duelMgrB, duelRolling, watch(1, "account:7"), draft.ErrObserverConflict)
	duelRefused(t, s, duelMgrB, duelRolling, watch(1, "account:6"), draft.ErrObserver)
	duelRefused(t, s, duelMgrA, duelRolling, watch(1, "account:5"), draft.ErrObserver)
	// The manager of team 1 isn't a player: their account key is.
	duelRefused(t, s, duelDeputyA, duelRolling, watch(1, "account:2"), draft.ErrForbidden)
	duelDo(t, s, duelMgrA, duelRolling, watch(1, "account:6"), watch(2, "account:2"))
	duelDo(t, s, duelMgrB, duelRolling, watch(1, "player:15"), watch(2, "account:3"))

	// Watching gives the staff account nothing in the room.
	r, err := s.DuelRoom(ctx, 10, duelRolling)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := s.DuelActor(ctx, r, who(6), duelRolling); err != nil || a.Role != draft.RoleSpectator || a.Rights != 0 {
		t.Fatalf("observer in the room: %+v %v", a, err)
	}
	duelRefused(t, s, who(6), duelRolling, watch(3, "account:6"), draft.ErrForbidden)

	v := duelView(t, s, duelMgrB, duelRolling)
	if o := v.Tables[0].A.Observer; o == nil || o.Name != "Coach Six" || o.Key != "" {
		t.Fatalf("team 2 sees team 1's observer: %+v", o)
	}
	if o := v.Tables[1].B.Observer; o == nil || o.Name != "M2" || o.Key != "account:3" {
		t.Fatalf("team 2's own observer: %+v", o)
	}
	if v := duelView(t, s, who(6), duelRolling); len(v.Tables) > 0 && v.Tables[0].A.Observer != nil {
		t.Fatal("the observer, a spectator, sees observers")
	}

	if err := s.RevokeStaff(ctx, 4, 1, 6, duelPtr(int64(2)), duelRolling); err != nil {
		t.Fatal(err)
	}
	duelRefused(t, s, duelMgrA, duelKickoff, draft.DuelCommand{Type: draft.ActStart, Table: 1}, draft.ErrObserverLapsed)
	v = duelView(t, s, duelMgrA, duelKickoff)
	if o := v.Tables[0].A.Observer; o == nil || !o.Lapsed || o.Name != "Coach Six" || o.Key != "account:6" {
		t.Fatalf("revoked observer: %+v", o)
	}
	duelDo(t, s, duelMgrA, duelKickoff, watch(1, "player:5"))
	duelDo(t, s, duelMgrA, duelKickoff, draft.DuelCommand{Type: draft.ActStart, Table: 1})
	if _, err := s.DuelCommand(ctx, 10, watch(1, "player:6"), duelMgrA, duelKickoff); !errors.Is(err, draft.ErrStarted) {
		t.Fatalf("observer swap after the start: %v", err)
	}
}
