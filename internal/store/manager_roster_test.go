package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

var (
	beforeLock = time.Date(2026, 9, 13, 21, 0, 0, 0, time.UTC)
	// 00:30 on 14 September in Berlin, the first matchday's first day.
	atLock = time.Date(2026, 9, 13, 22, 30, 0, 0, time.UTC)
)

func rosterLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'), (3, 'ducks', 'Puddle Ducks');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (2, 1, 2), (2, 2, 2);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
			(1, 2, 1, '2026-09-14', '2026-09-27'), (2, 2, 2, '2026-09-28', '2026-10-11');
		INSERT INTO players (id, slug, name, nickname, erased_at) VALUES
			(1, 'ann', 'Ann', NULL, NULL), (2, 'bo', 'Bo', NULL, NULL), (3, 'cy', 'Cy', NULL, NULL), (4, 'di', 'Di', NULL, NULL),
			(5, 'geloescht-5', 'Gelöschte Person', NULL, '2026-08-01T00:00:00Z'), (6, 'eve', 'Eve', NULL, NULL),
			(7, 'joerg-mueller', 'Jörg Müller', NULL, NULL), (8, 'zoe', 'Zoë', 'Tintenfee', NULL);
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(1, 6, 1, 'player'), (1, 5, 2, 'player'),
			(2, 1, 1, 'captain'), (2, 2, 1, 'player'), (2, 3, 1, 'sub'), (2, 4, 2, 'player');
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, scheduled_at, has_result) VALUES
			(20, 2, 1, 1, 2, '2026-09-15T18:00:00Z', 0);`)
	return s
}

func rosterRoles(t *testing.T, s *Store, now time.Time) map[string]string {
	t.Helper()
	r, err := s.ManagerRoster(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range r.Players {
		out[p.Slug] = p.Role
	}
	return out
}

func TestManagerRosterLock(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()

	r, err := s.ManagerRoster(ctx, 1, beforeLock)
	if err != nil || r.Season == nil || r.Season.ID != 2 || !r.Entered || r.Locked || r.LockedSince != nil || r.CaptainChangeUsed {
		t.Fatalf("before the first matchday: %+v %v", r, err)
	}
	if len(r.Players) != 3 || r.Players[0].Slug != "ann" || r.Players[0].Role != "captain" || r.Players[2].Slug != "cy" || r.Players[0].Played {
		t.Fatalf("players = %+v", r.Players)
	}
	r, err = s.ManagerRoster(ctx, 1, atLock)
	if err != nil || !r.Locked || r.LockedSince == nil || *r.LockedSince != "2026-09-14" {
		t.Fatalf("on the first matchday: %+v %v", r, err)
	}

	mustExec(t, s, `UPDATE matchdays SET date_from = '2026-12-01', date_to = '2026-12-14' WHERE id = 1; UPDATE matches SET has_result = 1 WHERE id = 20`)
	r, err = s.ManagerRoster(ctx, 1, atLock)
	if err != nil || !r.Locked || r.LockedSince != nil {
		t.Fatalf("after a result: %+v %v", r, err)
	}

	r, err = s.ManagerRoster(ctx, 3, beforeLock)
	if err != nil || r.Season == nil || r.Entered || len(r.Players) != 0 {
		t.Fatalf("team not entered: %+v %v", r, err)
	}
	mustExec(t, s, `UPDATE seasons SET is_current = 0`)
	if r, err = s.ManagerRoster(ctx, 1, beforeLock); err != nil || r.Season != nil || len(r.Players) != 0 {
		t.Fatalf("no current season: %+v %v", r, err)
	}
	if err := s.AddRosterPlayer(ctx, 1, 6, "player", beforeLock, nil); !errors.Is(err, ErrNoSeason) {
		t.Fatalf("add without a season: %v", err)
	}
}

func TestRosterCandidates(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()
	slugs := func(q string) []string {
		t.Helper()
		got, err := s.RosterCandidates(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, c := range got {
			out = append(out, c.Slug)
		}
		return out
	}
	for q, want := range map[string]string{"jörg": "joerg-mueller", "MUELL": "joerg-mueller", "tintenf": "zoe", "zoe": "zoe", "ev": "eve"} {
		if got := slugs(q); len(got) != 1 || got[0] != want {
			t.Errorf("%q = %v, want %s", q, got, want)
		}
	}
	for _, q := range []string{"ann", "di", "gel"} {
		if got := slugs(q); len(got) != 0 {
			t.Errorf("%q = %v, want none: rostered or erased", q, got)
		}
	}
	got, err := s.RosterCandidates(ctx, "eve")
	if err != nil || len(got) != 1 || got[0].LastTeam == nil || got[0].LastTeam.Slug != "crows" {
		t.Fatalf("eve = %+v %v", got, err)
	}
	if got, _ := s.RosterCandidates(ctx, "jo"); len(got) != 1 || got[0].LastTeam != nil {
		t.Fatalf("jörg = %+v", got)
	}
	for i := range 30 {
		mustExec(t, s, `INSERT INTO players (slug, name) VALUES (?, 'Nova')`, "nova-"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if got := slugs("nova"); len(got) != 20 {
		t.Fatalf("nova: %d candidates, want 20", len(got))
	}
}

func TestCreateRosterPlayer(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()
	acc, _ := signUp(t, s, "m@example.org", "manager")

	nick := "Jo"
	id, err := s.CreateRosterPlayer(ctx, 1, RosterPlayerData{Name: "Jörg Müller", Nickname: &nick}, "captain", beforeLock, &acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PlayerAdmin(ctx, id, 2)
	if err != nil || p.Slug != "joerg-mueller-2" || p.Name != "Jörg Müller" || *p.Nickname != "Jo" || p.Roster == nil || p.Roster.Role != "captain" {
		t.Fatalf("new player = %+v %v", p, err)
	}
	if roles := rosterRoles(t, s, beforeLock); roles["ann"] != "player" || roles["joerg-mueller-2"] != "captain" {
		t.Fatalf("roles = %v, want Ann demoted", roles)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM audit_log WHERE account_id = ? AND action IN ('player.create', 'roster.create', 'roster.update')`,
		acc.ID).Scan(&n); err != nil || n != 3 {
		t.Fatalf("audit entries by the manager = %d %v", n, err)
	}
	var edited bool
	if err := s.db.QueryRowContext(ctx, `SELECT roster_edited_at IS NOT NULL FROM season_teams WHERE season_id = 2 AND team_id = 1`).Scan(&edited); err != nil || !edited {
		t.Fatalf("roster_edited_at set = %v %v", edited, err)
	}

	if id, err := s.CreateRosterPlayer(ctx, 1, RosterPlayerData{Name: "Jörg Müller"}, "sub", beforeLock, nil); err != nil {
		t.Fatal(err)
	} else if p, _ := s.PlayerAdmin(ctx, id, 2); p.Slug != "joerg-mueller-3" {
		t.Fatalf("third Jörg = %s", p.Slug)
	}
	if _, err := s.CreateRosterPlayer(ctx, 3, RosterPlayerData{Name: "Ida"}, "player", beforeLock, nil); !errors.Is(err, ErrTeamNotEntered) {
		t.Fatalf("team not entered: %v", err)
	}
	if _, err := s.CreateRosterPlayer(ctx, 1, RosterPlayerData{Name: "Ida"}, "player", atLock, nil); !errors.Is(err, ErrRosterLocked) {
		t.Fatalf("locked: %v", err)
	}
}

func TestRosterFull(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()
	for i := 3; i < MaxRoster; i++ {
		if _, err := s.CreateRosterPlayer(ctx, 1, RosterPlayerData{Name: "Neu"}, "sub", beforeLock, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateRosterPlayer(ctx, 1, RosterPlayerData{Name: "Neu"}, "sub", beforeLock, nil); !errors.Is(err, ErrRosterFull) {
		t.Fatalf("create on a full roster: %v", err)
	}
	if err := s.AddRosterPlayer(ctx, 1, 6, "sub", beforeLock, nil); !errors.Is(err, ErrRosterFull) {
		t.Fatalf("add to a full roster: %v", err)
	}
}

func TestAddAndRemoveRosterPlayer(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()

	if err := s.AddRosterPlayer(ctx, 1, 6, "player", beforeLock, nil); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]error{4: ErrOnRoster, 1: ErrOnRoster, 5: ErrPlayerErased, 99: ErrNoPlayer} {
		if err := s.AddRosterPlayer(ctx, 1, id, "player", beforeLock, nil); !errors.Is(err, want) {
			t.Errorf("add player %d: %v, want %v", id, err, want)
		}
	}
	if err := s.RemoveRosterPlayer(ctx, 1, 4, beforeLock, nil); !errors.Is(err, ErrNoRoster) {
		t.Fatalf("remove another team's player: %v", err)
	}
	if err := s.RemoveRosterPlayer(ctx, 1, 6, beforeLock, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRosterPlayer(ctx, 1, 6, "player", atLock, nil); !errors.Is(err, ErrRosterLocked) {
		t.Fatalf("add after the lock: %v", err)
	}
	if err := s.RemoveRosterPlayer(ctx, 1, 2, atLock, nil); !errors.Is(err, ErrRosterLocked) {
		t.Fatalf("remove after the lock: %v", err)
	}
}

func TestUpdateRosterPlayer(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()

	discord := "bo.plays"
	if err := s.UpdateRosterPlayer(ctx, 1, 2, RosterPlayerData{Name: "Bo Brett", Discord: &discord}, "player", atLock, nil); err != nil {
		t.Fatal(err)
	}
	p, err := s.PlayerAdmin(ctx, 2, 2)
	if err != nil || p.Slug != "bo" || p.Name != "Bo Brett" || *p.Discord != "bo.plays" {
		t.Fatalf("bo = %+v %v", p, err)
	}
	if err := s.UpdateRosterPlayer(ctx, 1, 4, RosterPlayerData{Name: "Di"}, "player", atLock, nil); !errors.Is(err, ErrNoRoster) {
		t.Fatalf("another team's player: %v", err)
	}

	// After the lock: player and sub swap freely, the captain changes once.
	if err := s.UpdateRosterPlayer(ctx, 1, 3, RosterPlayerData{Name: "Cy"}, "player", atLock, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateRosterPlayer(ctx, 1, 1, RosterPlayerData{Name: "Ann"}, "player", atLock, nil); !errors.Is(err, ErrCaptainStays) {
		t.Fatalf("demote the captain after the lock: %v", err)
	}
	if err := s.UpdateRosterPlayer(ctx, 1, 2, RosterPlayerData{Name: "Bo Brett"}, "captain", atLock, nil); err != nil {
		t.Fatal(err)
	}
	if roles := rosterRoles(t, s, atLock); roles["ann"] != "player" || roles["bo"] != "captain" || roles["cy"] != "player" {
		t.Fatalf("roles = %v", roles)
	}
	if r, _ := s.ManagerRoster(ctx, 1, atLock); !r.CaptainChangeUsed {
		t.Fatal("captain change not recorded")
	}
	if err := s.UpdateRosterPlayer(ctx, 1, 3, RosterPlayerData{Name: "Cy"}, "captain", atLock, nil); !errors.Is(err, ErrCaptainChangeUsed) {
		t.Fatalf("second captain change: %v", err)
	}
}

func TestCaptainBeforeLock(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()
	for _, id := range []int64{2, 3, 1} {
		if err := s.UpdateRosterPlayer(ctx, 1, id, RosterPlayerData{Name: map[int64]string{1: "Ann", 2: "Bo", 3: "Cy"}[id]}, "captain", beforeLock, nil); err != nil {
			t.Fatal(err)
		}
	}
	if roles := rosterRoles(t, s, beforeLock); roles["ann"] != "captain" || roles["bo"] != "player" || roles["cy"] != "player" {
		t.Fatalf("roles = %v", roles)
	}
	if r, _ := s.ManagerRoster(ctx, 1, beforeLock); r.CaptainChangeUsed {
		t.Fatal("a change before the lock counted")
	}
}

func TestSetRosterPhoto(t *testing.T) {
	s := rosterLeague(t)
	ctx := context.Background()
	photo := "private/players/a.png"
	if _, err := s.SetRosterPhoto(ctx, 1, 2, &photo, beforeLock, nil); err != nil {
		t.Fatal(err)
	}
	if path, _, ok, err := s.PlayerPhotoFor(ctx, "bo", 0, true); err != nil || !ok || path != photo {
		t.Fatalf("shown photo = %q %v %v", path, ok, err)
	}
	if _, err := s.SetRosterPhoto(ctx, 1, 4, &photo, beforeLock, nil); !errors.Is(err, ErrNoRoster) {
		t.Fatalf("another team's player: %v", err)
	}
	if old, err := s.SetRosterPhoto(ctx, 1, 2, nil, beforeLock, nil); err != nil || old == nil || *old != photo {
		t.Fatalf("remove = %v %v", old, err)
	}
}

func TestPlayerSlug(t *testing.T) {
	for in, want := range map[string]string{"Jörg Müller": "joerg-mueller", "  Straße ": "strasse", "Zoë O'Neil": "zoe-o-neil", "???": "spieler"} {
		if got := playerSlug(in); got != want {
			t.Errorf("playerSlug(%q) = %q, want %q", in, got, want)
		}
	}
}
