package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"inkwell/internal/draft"
	"inkwell/internal/roster"
)

// stakeholderLeague adds to dachLeague: players 1–6 on team 1 and 13–18 on
// team 2, account 4 a result deputy for player 2, accounts 6 and 7 nobody.
func stakeholderLeague(t *testing.T) *Store {
	t.Helper()
	s := dachLeague(t)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	mustJoin(t, s, 2, preseason, span(13, 18)...)
	linkAccount(t, s, 4, 2)
	if _, err := s.GrantDeputy(context.Background(), 4, 1, 4, 2, []roster.Permission{roster.PermResult}, ptr[int64](2), preseason); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO accounts (id, email, name, password_hash) VALUES
		(6, 'six@example.org', 'Six', 'x'), (7, 'seven@example.org', 'Seven', 'x')`)
	return s
}

// linkAccount verifies the account as the player's, which deputy grants
// need once player_accounts is migrated.
func linkAccount(t *testing.T, s *Store, account, player int64) {
	t.Helper()
	if ok, err := stakeholderTable(context.Background(), s.db, "player_accounts"); err != nil || !ok {
		return
	}
	mustExec(t, s, `INSERT INTO player_accounts (player_id, account_id, reason, verified_at) VALUES (?, ?, 'test', '2027-01-01T00:00:00Z')`, player, account)
}

func unlinkAccount(t *testing.T, s *Store, account int64) {
	t.Helper()
	if ok, err := stakeholderTable(context.Background(), s.db, "player_accounts"); err != nil || !ok {
		return
	}
	mustExec(t, s, `UPDATE player_accounts SET revoked_at = '2027-01-02T00:00:00Z' WHERE account_id = ? AND revoked_at IS NULL`, account)
}

func TestDesignateStaff(t *testing.T) {
	s := stakeholderLeague(t)
	ctx := context.Background()
	manager1, manager2, deputy, nobody := ptr[int64](2), ptr[int64](3), ptr[int64](4), ptr[int64](5)

	for _, by := range []*int64{nobody, deputy} {
		if _, err := s.DesignateStaff(ctx, 4, 1, 5, StaffRoleStaff, "Coach", by, preseason); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("designated by %d: %v", *by, err)
		}
	}
	for _, name := range []string{"", "   ", "a\u202eb", "a\x00b", strings.Repeat("x", 61)} {
		if _, err := s.DesignateStaff(ctx, 4, 1, 5, StaffRoleStaff, name, manager1, preseason); !errors.Is(err, ErrStaffName) {
			t.Fatalf("name %q: %v", name, err)
		}
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 5, "judge", "Coach", manager1, preseason); !errors.Is(err, ErrStaffRole) {
		t.Fatalf("role: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 3, 1, 5, StaffRoleStaff, "Coach", manager1, preseason); !errors.Is(err, ErrNotDACHSeason) {
		t.Fatalf("legacy season: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 99, StaffRoleStaff, "Coach", manager1, preseason); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("no account: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 2, StaffRoleStaff, "Me", manager1, preseason); !errors.Is(err, ErrStaffRedundant) {
		t.Fatalf("the manager: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 4, StaffRoleStaff, "P2", manager1, preseason); !errors.Is(err, ErrStaffRedundant) {
		t.Fatalf("a deputy: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 3, StaffRoleStaff, "M2", manager1, preseason); !errors.Is(err, ErrStakeholderConflict) {
		t.Fatalf("the other team's manager: %v", err)
	}

	if _, err := s.DesignateStaff(ctx, 4, 1, 5, StaffRoleStaff, "  Ada \t Lovelace ", manager1, preseason); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 2, 5, StaffRoleStaff, "Ada", manager2, preseason); !errors.Is(err, ErrStakeholderConflict) {
		t.Fatalf("staff of both teams: %v", err)
	}
	linkAccount(t, s, 5, 13)
	if _, err := s.GrantDeputy(ctx, 4, 2, 5, 13, []roster.Permission{roster.PermLineup}, manager2, preseason); !errors.Is(err, ErrStakeholderConflict) {
		t.Fatalf("the other team's staff as deputy: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 5, StaffRoleDeputy, "Ada L.", manager1, preseason); !errors.Is(err, ErrStakeholderConflict) {
		t.Fatalf("redesignated while verified as the other team's player: %v", err)
	}
	unlinkAccount(t, s, 5)
	if _, err := s.DesignateStaff(ctx, 4, 1, 5, StaffRoleDeputy, "Ada L.", manager1, preseason); err != nil {
		t.Fatal(err)
	}
	staff, err := s.TeamStaff(ctx, 4, 1)
	if err != nil || len(staff) != 1 || staff[0].AccountID != 5 || staff[0].Role != StaffRoleDeputy || staff[0].Name != "Ada L." {
		t.Fatalf("staff after redesignation: %+v %v", staff, err)
	}
	var history int
	if err := s.db.QueryRow("SELECT count(*) FROM team_staff WHERE account_id = 5").Scan(&history); err != nil || history != 2 {
		t.Fatalf("history rows: %d %v", history, err)
	}

	// Supervision grants nothing.
	for _, p := range roster.Permissions {
		if err := s.AuthorizeDACH(ctx, 5, 4, 1, p, inMD1); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("staff may %s: %v", p, err)
		}
	}
	room, err := s.DuelRoom(ctx, 10, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := s.DuelActor(ctx, room, DuelWho{Account: ptr[int64](5)}, inMD1); err != nil || a.Role != draft.RoleSpectator || a.Rights != 0 {
		t.Fatalf("staff in the room: %+v %v", a, err)
	}
	if slices.ContainsFunc(room.Roster, func(m draft.Member) bool { return m.PlayerID == 0 }) {
		t.Fatal("staff became a roster member")
	}

	if err := s.RevokeStaff(ctx, 4, 1, 5, nobody, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("revoked by nobody: %v", err)
	}
	if err := s.RevokeStaff(ctx, 4, 1, 5, manager1, preseason); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeStaff(ctx, 4, 1, 5, manager1, preseason); !errors.Is(err, ErrNoStaff) {
		t.Fatalf("revoked twice: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 2, 5, StaffRoleStaff, "Ada", manager2, preseason); err != nil {
		t.Fatalf("other team after revocation: %v", err)
	}
	var audits int
	if err := s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action IN ('staff.designate', 'staff.revoke')").Scan(&audits); err != nil || audits != 4 {
		t.Fatalf("audit entries: %d %v", audits, err)
	}
}

func keys(obs []Observer) []string {
	out := make([]string, len(obs))
	for i, o := range obs {
		out[i] = o.Key
	}
	slices.Sort(out)
	return out
}

func TestDuelObservers(t *testing.T) {
	s := stakeholderLeague(t)
	ctx := context.Background()
	admin := ptr[int64](1)
	// The manager of team 1 is also player 3.
	linkAccount(t, s, 2, 3)
	if _, err := s.GrantDeputy(ctx, 4, 1, 2, 3, []roster.Permission{roster.PermLineup}, admin, preseason); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 6, StaffRoleStaff, "Coach Six", admin, preseason); err != nil {
		t.Fatal(err)
	}

	obs, err := s.DuelObservers(ctx, 10, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	wantA := []string{"account:6", "player:1", "player:2", "player:3", "player:4", "player:5", "player:6"}
	wantB := []string{"account:3", "player:13", "player:14", "player:15", "player:16", "player:17", "player:18"}
	if !slices.Equal(keys(obs.A), wantA) || !slices.Equal(keys(obs.B), wantB) || len(obs.Conflicts) != 0 {
		t.Fatalf("observers: %v %v %v", keys(obs.A), keys(obs.B), keys(obs.Conflicts))
	}
	byKey := map[string]Observer{}
	for _, o := range append(obs.A, obs.B...) {
		if strings.Contains(o.Name, "@") {
			t.Fatalf("%s shows an email: %q", o.Key, o.Name)
		}
		byKey[o.Key] = o
	}
	if o := byKey["player:3"]; !slices.Equal(o.Kinds, []ObserverKind{ObserverRoster, ObserverManager, ObserverDeputy}) || o.AccountID == nil || *o.AccountID != 2 {
		t.Fatalf("manager and deputy merged into their player: %+v", o)
	}
	if o := byKey["player:2"]; !slices.Equal(o.Kinds, []ObserverKind{ObserverRoster, ObserverDeputy}) || o.AccountID == nil || *o.AccountID != 4 {
		t.Fatalf("deputy: %+v", o)
	}
	if o := byKey["account:6"]; o.Name != "Coach Six" || o.PlayerID != nil || !slices.Equal(o.Kinds, []ObserverKind{ObserverStaff}) {
		t.Fatalf("staff: %+v", o)
	}
	if o := byKey["account:3"]; o.Name != "M2" || !slices.Equal(o.Kinds, []ObserverKind{ObserverManager}) {
		t.Fatalf("manager: %+v", o)
	}

	if o, err := s.CheckDuelObserver(ctx, 10, 1, "account:6", inMD1); err != nil || o.Name != "Coach Six" {
		t.Fatalf("staff check: %+v %v", o, err)
	}
	if _, err := s.CheckDuelObserver(ctx, 10, 1, "account:2", inMD1); !errors.Is(err, ErrObserverUnknown) {
		t.Fatalf("merged account key: %v", err)
	}
	if _, err := s.CheckDuelObserver(ctx, 10, 1, "player:13", inMD1); !errors.Is(err, ErrObserverUnknown) {
		t.Fatalf("other team's player: %v", err)
	}
	if _, err := s.CheckDuelObserver(ctx, 10, 3, "player:1", inMD1); !errors.Is(err, ErrNotInMatch) {
		t.Fatalf("team not in match: %v", err)
	}
	for _, k := range []string{"player:01", "player:-1", "staff:6", "6", "account:"} {
		if _, err := s.CheckDuelObserver(ctx, 10, 1, k, inMD1); !errors.Is(err, ErrObserverKey) {
			t.Fatalf("key %q: %v", k, err)
		}
	}

	// An account managing both teams can watch neither side.
	mustExec(t, s, `INSERT INTO account_roles (account_id, role) VALUES (7, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 7, '2027-01-01T00:00:00Z'), (2, 7, '2027-01-01T00:00:00Z')`)
	obs, err = s.DuelObservers(ctx, 10, inMD1)
	if err != nil || !slices.Equal(keys(obs.Conflicts), []string{"account:7", "account:7"}) ||
		slices.Contains(keys(obs.A), "account:7") || slices.Contains(keys(obs.B), "account:7") {
		t.Fatalf("conflict: %v %v", keys(obs.Conflicts), err)
	}
	if _, err := s.CheckDuelObserver(ctx, 10, 2, "account:7", inMD1); !errors.Is(err, ErrObserverConflict) {
		t.Fatalf("conflicted check: %v", err)
	}
	// A deputy account of team 1 that manages team 2 conflicts as its player.
	mustExec(t, s, `INSERT INTO team_managers (team_id, account_id, added_at) VALUES (2, 4, '2027-01-01T00:00:00Z');
		INSERT INTO account_roles (account_id, role) VALUES (4, 'manager')`)
	obs, _ = s.DuelObservers(ctx, 10, inMD1)
	if c := keys(obs.Conflicts); !slices.Contains(c, "player:2") || slices.Contains(c, "account:4") {
		t.Fatalf("deputy managing the other team: %v", c)
	}

	if err := s.LeaveDACHRoster(ctx, 4, 1, 6, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "UPDATE accounts SET disabled_at = '2027-03-01T00:00:00Z' WHERE id = 6")
	obs, _ = s.DuelObservers(ctx, 11, inMD2)
	if a := keys(obs.A); slices.Contains(a, "player:6") || slices.Contains(a, "account:6") {
		t.Fatalf("former player and disabled staff: %v", a)
	}

	mustExec(t, s, `INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 2, 1);
		INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (20, 3, 'final', 1, 2)`)
	if _, err := s.DuelObservers(ctx, 20, inMD1); !errors.Is(err, ErrNotDuel) {
		t.Fatalf("legacy match: %v", err)
	}
}

func TestDuelAdminConfirmation(t *testing.T) {
	s := stakeholderLeague(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO room_events (match_id, seq, type, team_id, account_id, payload, created_at) VALUES
		(10, 1, 'open', NULL, NULL, '{}', '2027-02-20T11:00:00Z'),
		(10, 2, 'confirm', 1, 1, '{"team":"a","revision":1}', '2027-02-20T12:00:00Z'),
		(10, 3, 'check_in', NULL, 2, '{"team":"a"}', '2027-02-20T12:00:00Z')`)
	adminActor := draft.DuelActor{Account: 1, Role: draft.RoleAdmin}
	teamActor := draft.DuelActor{Account: 2, Role: draft.RoleTeam, Side: draft.SideA, Rights: draft.RightConfirm}
	confirm := draft.DuelCommand{Type: draft.ActConfirm, Team: draft.SideA, Revision: 1}

	for _, note := range []string{"", " \t\n", strings.Repeat("x", 1001), "\u200b", "\u3164\u2800", "ok\u202egnorw", "a\x07b", "a\u2028b", "\xff"} {
		cmd := confirm
		cmd.Note = note
		if _, err := DuelAdminConfirmReason(adminActor, cmd); !errors.Is(err, ErrConfirmReason) {
			t.Fatalf("note %q: %v", note, err)
		}
	}
	cmd := confirm
	cmd.Note = "  Manager offline, confirmed by phone  "
	reason, err := DuelAdminConfirmReason(adminActor, cmd)
	if err != nil || reason != "Manager offline, confirmed by phone" {
		t.Fatalf("reason: %q %v", reason, err)
	}
	if r, err := DuelAdminConfirmReason(teamActor, confirm); r != "" || err != nil {
		t.Fatalf("team confirmation needs no reason: %q %v", r, err)
	}
	if r, err := DuelAdminConfirmReason(adminActor, draft.DuelCommand{Type: draft.ActCheckIn}); r != "" || err != nil {
		t.Fatalf("other command: %q %v", r, err)
	}

	room := draft.DuelRoom{Match: draft.Match{ID: 10, SeasonID: 4, TeamA: 1, TeamB: 2}}
	confirmEv := draft.Event{Seq: 2, Type: draft.EvConfirm, Payload: []byte(`{"team":"a","revision":1}`)}
	checkIn := draft.Event{Seq: 3, Type: draft.EvCheckIn, Payload: []byte(`{"team":"a"}`)}
	record := func(actor draft.DuelActor, reason string, evs ...draft.Event) error {
		return s.Write(ctx, func(tx *sql.Tx) error {
			return recordDuelAdminConfirmations(ctx, tx, room, actor, reason, evs, inMD1)
		})
	}
	if err := record(teamActor, "", confirmEv); err != nil {
		t.Fatal(err)
	}
	if err := record(adminActor, reason, checkIn, confirmEv); err != nil {
		t.Fatal(err)
	}
	got, err := s.DuelAdminConfirmations(ctx, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("confirmations: %+v %v", got, err)
	}
	if c := got[0]; c.TeamID != 1 || c.Revision != 1 || c.EventSeq != 2 || c.AccountID == nil || *c.AccountID != 1 ||
		c.Reason != reason || c.ConfirmedAt != stamp(inMD1) {
		t.Fatalf("confirmation: %+v", c)
	}
	var detail string
	if err := s.db.QueryRow("SELECT detail FROM audit_log WHERE action = 'duel.admin_confirm' AND account_id = 1").Scan(&detail); err != nil ||
		!strings.Contains(detail, `"reason":"Manager offline`) || !strings.Contains(detail, `"revision":1`) || !strings.Contains(detail, `"team":1`) {
		t.Fatalf("audit: %s %v", detail, err)
	}
	if err := record(adminActor, reason, confirmEv); err == nil {
		t.Fatal("same confirm event recorded twice")
	}

	// Without a valid exception the confirm event is rolled back with it.
	appendAndRecord := func(c DuelAdminConfirmation) error {
		return s.Write(ctx, func(tx *sql.Tx) error {
			ev := draft.Event{Type: draft.EvConfirm, Team: ptr[int64](2), Account: ptr[int64](1), Payload: []byte(`{"team":"b","revision":1}`), At: inMD1}
			if err := appendRoomEvents(ctx, tx, 10, ev); err != nil {
				return err
			}
			c.EventSeq = 4
			return recordDuelAdminConfirmation(ctx, tx, c, inMD1)
		})
	}
	mustExec(t, s, "INSERT INTO account_roles (account_id, role) VALUES (7, 'admin')")
	for _, tc := range []struct {
		c   DuelAdminConfirmation
		err error
	}{
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, AccountID: ptr[int64](1), Reason: "  "}, ErrConfirmReason},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, AccountID: ptr[int64](2), Reason: "why"}, ErrNotAdmin},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, Reason: "why"}, ErrNotAdmin},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 3, Revision: 1, AccountID: ptr[int64](1), Reason: "why"}, ErrNotInMatch},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, AccountID: ptr[int64](1), Reason: "a\u200bb"}, ErrConfirmReason},
		// The exception must name the event's actor, team and revision.
		{DuelAdminConfirmation{MatchID: 10, TeamID: 1, Revision: 1, AccountID: ptr[int64](1), Reason: "why"}, ErrConfirmEvent},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 2, AccountID: ptr[int64](1), Reason: "why"}, ErrConfirmEvent},
		{DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, AccountID: ptr[int64](7), Reason: "why"}, ErrConfirmEvent},
	} {
		if err := appendAndRecord(tc.c); !errors.Is(err, tc.err) {
			t.Fatalf("%+v: %v, want %v", tc.c, err, tc.err)
		}
	}
	var events int
	if err := s.db.QueryRow("SELECT count(*) FROM room_events WHERE match_id = 10").Scan(&events); err != nil || events != 3 {
		t.Fatalf("rolled back confirm events remain: %d %v", events, err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		return recordDuelAdminConfirmation(ctx, tx, DuelAdminConfirmation{MatchID: 10, EventSeq: 3, TeamID: 1, Revision: 1, AccountID: ptr[int64](1), Reason: "why"}, inMD1)
	}); err == nil {
		t.Fatal("recorded against a check-in event")
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		return recordDuelAdminConfirmation(ctx, tx, DuelAdminConfirmation{MatchID: 10, EventSeq: 99, TeamID: 1, Revision: 1, AccountID: ptr[int64](1), Reason: "why"}, inMD1)
	}); !errors.Is(err, ErrConfirmEvent) {
		t.Fatalf("recorded against a missing event: %v", err)
	}
	if err := appendAndRecord(DuelAdminConfirmation{MatchID: 10, TeamID: 2, Revision: 1, AccountID: ptr[int64](1), Reason: "Team B unreachable"}); err != nil {
		t.Fatal(err)
	}
	hist, err := s.DuelAdminConfirmationHistory(ctx, 4)
	if err != nil || len(hist) != 2 || hist[0].TeamID != 2 || hist[0].Reason != "Team B unreachable" || hist[1].EventSeq != 2 ||
		hist[0].TeamA.ID != 1 || hist[0].TeamB.ID != 2 || hist[0].TeamA.Name == "" || strings.Contains(hist[0].Admin, "@") {
		t.Fatalf("history: %+v %v", hist, err)
	}
	if other, err := s.DuelAdminConfirmationHistory(ctx, 3); err != nil || len(other) != 0 {
		t.Fatalf("history of another season: %+v %v", other, err)
	}
	if _, err := s.db.Exec(`INSERT INTO duel_admin_confirmations (match_id, event_seq, team_id, revision, account_id, reason, confirmed_at)
		VALUES (10, 2, 1, 2, 1, '   ', '2027-02-20T12:00:00Z')`); err == nil {
		t.Fatal("schema accepted a blank reason")
	}
}

func TestObserversFollowVerifiedPlayerLinks(t *testing.T) {
	s := stakeholderLeague(t)
	ctx := context.Background()
	if ok, err := stakeholderTable(ctx, s.db, "player_accounts"); err != nil || !ok {
		t.Skip("player_accounts is not migrated")
	}
	// Account 3 manages team 2 and is verified as player 4 of team 1.
	linkAccount(t, s, 3, 4)
	linkAccount(t, s, 6, 14)
	obs, err := s.DuelObservers(ctx, 10, inMD1)
	if err != nil {
		t.Fatal(err)
	}
	if c := keys(obs.Conflicts); !slices.Equal(c, []string{"player:4", "player:4"}) {
		t.Fatalf("manager of team 2 who plays for team 1: %v", c)
	}
	if b := keys(obs.B); slices.Contains(b, "account:3") {
		t.Fatalf("linked account listed apart from its player: %v", b)
	}
	if _, err := s.DesignateStaff(ctx, 4, 1, 6, StaffRoleStaff, "Six", ptr[int64](2), preseason); !errors.Is(err, ErrStakeholderConflict) {
		t.Fatalf("staff who plays for the other team: %v", err)
	}
	if _, err := s.DesignateStaff(ctx, 4, 2, 6, StaffRoleStaff, "Six", ptr[int64](1), preseason); !errors.Is(err, ErrStaffRedundant) {
		t.Fatalf("staff who plays for the team: %v", err)
	}
}

func TestObserversNeedAName(t *testing.T) {
	s := stakeholderLeague(t)
	ctx := context.Background()
	for _, name := range []string{"", "   ", "M\u202e2"} {
		mustExec(t, s, "UPDATE accounts SET name = ? WHERE id = 3", name)
		obs, err := s.DuelObservers(ctx, 10, inMD1)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range append(obs.A, obs.B...) {
			if o.Name == "" || o.Key == "account:3" || strings.Contains(o.Name, "@") {
				t.Fatalf("name %q: observer %+v", name, o)
			}
		}
		if _, err := s.CheckDuelObserver(ctx, 10, 2, "account:3", inMD1); !errors.Is(err, ErrObserverUnknown) {
			t.Fatalf("name %q: nameless manager accepted: %v", name, err)
		}
	}
	mustExec(t, s, "UPDATE accounts SET name = '  Manager \t Zwei ' WHERE id = 3")
	if o, err := s.CheckDuelObserver(ctx, 10, 2, "account:3", inMD1); err != nil || o.Name != "Manager Zwei" {
		t.Fatalf("named manager: %+v %v", o, err)
	}

	// A manager link to a team counts only in seasons the team plays.
	mustExec(t, s, `INSERT INTO accounts (id, email, name, password_hash) VALUES (8, 'eight@example.org', 'Eight', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (8, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (3, 8, '2027-01-01T00:00:00Z')`)
	for season, want := range map[int64]bool{4: true, 3: false} {
		set, err := teamObservers(ctx, s.db, season, 3, inMD1)
		if err != nil {
			t.Fatal(err)
		}
		if _, listed := set.byAccount[8]; listed != want {
			t.Fatalf("manager of team 3 listed in season %d: %v", season, listed)
		}
	}
}
