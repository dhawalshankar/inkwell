package store

import (
	"context"
	"database/sql"
	"testing"
)

// Ann plays for crows this season, Eve played for crows last season only,
// Bo moved from crows (last season) to bears (this season), Cy never played.
func consentLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (2, 1, 1), (2, 2, 1);
		INSERT INTO players (id, slug, name, image_path) VALUES
			(1, 'ann', 'Ann', 'private/players/a.png'), (2, 'bo', 'Bo', 'private/players/b.png'),
			(3, 'cy', 'Cy', 'private/players/c.png'), (4, 'eve', 'Eve', 'private/players/e.png');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(2, 1, 1, 'captain'), (1, 4, 1, 'player'), (1, 2, 1, 'player'), (2, 2, 2, 'player');`)
	return s
}

func shown(t *testing.T, s *Store, slug string) bool {
	t.Helper()
	_, public, ok, err := s.PlayerPhotoFor(context.Background(), slug, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	return ok && public
}

func TestPlayerPhotoFollowsTeamConsent(t *testing.T) {
	s := consentLeague(t)
	ctx := context.Background()
	admin, _ := signUp(t, s, "admin@example.org", "admin")
	for _, slug := range []string{"ann", "bo", "cy", "eve"} {
		if shown(t, s, slug) {
			t.Fatalf("%s shown before any consent", slug)
		}
	}

	before, _ := s.DataVersion(ctx)
	if err := s.SetTeamConsent(ctx, 1, true, &admin.ID, t0); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.DataVersion(ctx); after <= before {
		t.Fatalf("data_version %d -> %d", before, after)
	}
	want := map[string]bool{"ann": true, "eve": true, "bo": false, "cy": false}
	for slug, w := range want {
		if got := shown(t, s, slug); got != w {
			t.Fatalf("crows consented: %s shown = %v, want %v", slug, got, w)
		}
	}
	p, err := s.TeamProfile(ctx, "crows")
	if err != nil || p.Roster[0].Player.Photo == nil {
		t.Fatalf("team page photo = %+v %v", p, err)
	}

	if err := s.SetTeamConsent(ctx, 2, true, &admin.ID, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTeamConsent(ctx, 1, false, &admin.ID, t0); err != nil {
		t.Fatal(err)
	}
	want = map[string]bool{"ann": false, "eve": false, "bo": true, "cy": false}
	for slug, w := range want {
		if got := shown(t, s, slug); got != w {
			t.Fatalf("only bears consented: %s shown = %v, want %v", slug, got, w)
		}
	}
	var at, by sql.NullString
	if err := s.db.QueryRow("SELECT publish_consent_at, publish_consent_by FROM teams WHERE id = 1").Scan(&at, &by); err != nil || at.Valid || by.Valid {
		t.Fatalf("withdrawn consent = %v %v %v", at, by, err)
	}
	if err := s.db.QueryRow("SELECT publish_consent_at FROM teams WHERE id = 2").Scan(&at); err != nil || at.String != stamp(t0) {
		t.Fatalf("consent at = %v %v", at, err)
	}
	var actions string
	if err := s.db.QueryRow("SELECT group_concat(action, ' ') FROM (SELECT action FROM audit_log WHERE action LIKE 'team.consent%' ORDER BY id)").Scan(&actions); err != nil ||
		actions != "team.consent team.consent team.consent_withdraw" {
		t.Fatalf("audit = %q %v", actions, err)
	}
}

func TestPlayerPhotoForManagersAndAdmins(t *testing.T) {
	s := consentLeague(t)
	ctx := context.Background()
	crows, _ := signUp(t, s, "crows@example.org", "manager")
	bears, _ := signUp(t, s, "bears@example.org", "manager")
	owls, _ := signUp(t, s, "owls@example.org", "manager")
	mustExec(t, s, "INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, ?, '2026-01-01T00:00:00Z'), (2, ?, '2026-01-01T00:00:00Z')", crows.ID, bears.ID)
	mustExec(t, s, `INSERT INTO teams (id, slug, name) VALUES (3, 'owls', 'Quali Owls');
		INSERT INTO tournaments (id, slug, name, rounds_total, created_at) VALUES (1, 'quali', 'Quali', 3, '2026-09-01T00:00:00Z');
		INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES (1, 1, 3, 1, '2026-09-01T00:00:00Z');
		INSERT INTO t_roster (participant_id, player_id, added_at) VALUES (1, 3, '2026-09-01T00:00:00Z');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (3, ?, '2026-01-01T00:00:00Z')`, owls.ID)
	cases := []struct {
		slug    string
		account int64
		admin   bool
		ok      bool
	}{
		{"ann", crows.ID, false, true},
		{"ann", bears.ID, false, false},
		{"bo", bears.ID, false, true},
		{"bo", crows.ID, false, false},
		{"cy", crows.ID, false, false},
		{"cy", owls.ID, false, true},
		{"ann", owls.ID, false, false},
		{"cy", 0, true, true},
		{"nobody", 0, true, false},
	}
	for _, c := range cases {
		path, public, ok, err := s.PlayerPhotoFor(ctx, c.slug, c.account, c.admin)
		if err != nil || ok != c.ok || public || ok && path == "" {
			t.Fatalf("%+v: %q %v %v %v", c, path, public, ok, err)
		}
	}
}

func TestStreamerConsent(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	acc, _ := signUp(t, s, "st@example.org", "streamer")
	mustExec(t, s, `INSERT INTO streamers (id, account_id, slug, name, photo_path, public, created_at)
		VALUES (1, ?, 'sam', 'Sam', 'uploads/streamers/s.png', 1, '2026-01-01T00:00:00Z')`, acc.ID)
	if _, _, ok, err := s.StreamerPhotoFor(ctx, "sam", 0, false); err != nil || ok {
		t.Fatalf("photo before consent: %v %v", ok, err)
	}
	if _, public, ok, err := s.StreamerPhotoFor(ctx, "sam", acc.ID, false); err != nil || !ok || public {
		t.Fatalf("own photo before consent: %v %v", ok, err)
	}
	if err := s.SetStreamerConsent(ctx, 1, true, &acc.ID, t0); err != nil {
		t.Fatal(err)
	}
	st, err := s.StreamerByID(ctx, 1)
	if err != nil || st.ConsentAt == nil || *st.ConsentAt != stamp(t0) {
		t.Fatalf("streamer = %+v %v", st, err)
	}
	if _, public, ok, err := s.StreamerPhotoFor(ctx, "sam", 0, false); err != nil || !ok || !public {
		t.Fatalf("photo after consent: %v %v", ok, err)
	}
	if err := s.SetStreamerConsent(ctx, 1, false, &acc.ID, t0); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.StreamerByID(ctx, 1); st.ConsentAt != nil {
		t.Fatalf("withdrawn consent = %v", *st.ConsentAt)
	}
	var actions string
	if err := s.db.QueryRow("SELECT group_concat(action, ' ') FROM (SELECT action FROM audit_log WHERE action LIKE 'streamer.consent%' ORDER BY id)").Scan(&actions); err != nil ||
		actions != "streamer.consent streamer.consent_withdraw" {
		t.Fatalf("audit = %q %v", actions, err)
	}
}

// Cy plays only qualifiers: for bears in an older tournament, for owls in the
// latest. Ann has a league roster (crows), so her owls entry doesn't count.
func TestQualifierPhotoFollowsLatestTournamentTeam(t *testing.T) {
	s := consentLeague(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO teams (id, slug, name) VALUES (3, 'owls', 'Quali Owls');
		INSERT INTO tournaments (id, slug, name, starts_at, rounds_total, created_at) VALUES
			(1, 'quali-1', 'Quali 1', '2025-08-01T10:00:00Z', 3, '2025-07-01T00:00:00Z'),
			(2, 'quali-2', 'Quali 2', '2026-08-01T10:00:00Z', 3, '2026-07-01T00:00:00Z');
		INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES
			(1, 1, 2, 1, '2025-07-01T00:00:00Z'), (2, 2, 3, 1, '2026-07-01T00:00:00Z');
		INSERT INTO t_roster (participant_id, player_id, added_at) VALUES
			(1, 3, '2025-07-01T00:00:00Z'), (2, 3, '2026-07-01T00:00:00Z'), (2, 1, '2026-07-01T00:00:00Z')`)
	if err := s.SetTeamConsent(ctx, 2, true, nil, t0); err != nil {
		t.Fatal(err)
	}
	if shown(t, s, "cy") {
		t.Fatal("cy shown by the older tournament's team")
	}
	if err := s.SetTeamConsent(ctx, 3, true, nil, t0); err != nil {
		t.Fatal(err)
	}
	if !shown(t, s, "cy") {
		t.Fatal("cy hidden after the latest tournament's team agreed")
	}
	if shown(t, s, "ann") {
		t.Fatal("ann shown by her qualifier team, though crows haven't agreed")
	}
}

func TestFinishedQualifierGivesManagersNoLookAtHiddenPhotos(t *testing.T) {
	s := consentLeague(t)
	ctx := context.Background()
	owls, _ := signUp(t, s, "owls@example.org", "manager")
	mustExec(t, s, `INSERT INTO teams (id, slug, name) VALUES (3, 'owls', 'Quali Owls');
		INSERT INTO tournaments (id, slug, name, rounds_total, status, created_at) VALUES (1, 'quali', 'Quali', 3, 'running', '2026-07-01T00:00:00Z');
		INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES (1, 1, 3, 1, '2026-07-01T00:00:00Z');
		INSERT INTO t_roster (participant_id, player_id, added_at) VALUES (1, 1, '2026-07-01T00:00:00Z');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (3, ?, '2026-01-01T00:00:00Z')`, owls.ID)
	if _, _, ok, err := s.PlayerPhotoFor(ctx, "ann", owls.ID, false); err != nil || !ok {
		t.Fatalf("running qualifier: %v %v", ok, err)
	}
	mustExec(t, s, "UPDATE tournaments SET status = 'complete' WHERE id = 1")
	if _, _, ok, err := s.PlayerPhotoFor(ctx, "ann", owls.ID, false); err != nil || ok {
		t.Fatalf("finished qualifier: %v %v", ok, err)
	}
}

// Without start times the tournaments order by creation, not by id.
func TestQualifierPhotoOrdersUndatedTournamentsByCreation(t *testing.T) {
	s := consentLeague(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO teams (id, slug, name) VALUES (3, 'owls', 'Quali Owls');
		INSERT INTO tournaments (id, slug, name, rounds_total, created_at) VALUES
			(1, 'quali-new', 'Neu', 3, '2026-07-01T00:00:00Z'), (2, 'quali-old', 'Alt', 3, '2025-07-01T00:00:00Z');
		INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES
			(1, 1, 3, 1, '2026-07-01T00:00:00Z'), (2, 2, 2, 1, '2025-07-01T00:00:00Z');
		INSERT INTO t_roster (participant_id, player_id, added_at) VALUES (1, 3, '2026-07-01T00:00:00Z'), (2, 3, '2025-07-01T00:00:00Z')`)
	if err := s.SetTeamConsent(ctx, 2, true, nil, t0); err != nil {
		t.Fatal(err)
	}
	if shown(t, s, "cy") {
		t.Fatal("cy follows the older tournament's team")
	}
	if err := s.SetTeamConsent(ctx, 3, true, nil, t0); err != nil {
		t.Fatal(err)
	}
	if !shown(t, s, "cy") {
		t.Fatal("cy doesn't follow the newer tournament's team")
	}
}
