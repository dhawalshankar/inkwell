package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"inkwell/internal/draft"
	"inkwell/internal/roster"
)

// The provisional stakeholder decisions of docs/season-4.md on §9:
// registration between windows, transfer authority, departure below six.

func membershipCount(t *testing.T, s *Store, player int64) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM roster_memberships WHERE season_id = 4 AND player_id = ?", player).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDACHRegistrationBetweenWindows(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustExec(t, s, `
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
			(44, 4, 4, '2027-05-03', '2027-05-23'), (45, 4, 5, '2027-05-31', '2027-06-20');
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(12, 4, 43, 'regular', 1, 2, '2027-05-05T18:00:00Z'),
			(15, 4, 44, 'regular', 1, 2, '2027-05-06T18:00:00Z');`)
	mustJoin(t, s, 1, preseason, span(1, 6)...)

	for _, tc := range []struct {
		name string
		at   time.Time
		want *int
	}{
		{"last minute of window 3 in Berlin", time.Date(2027, 4, 25, 21, 59, 0, 0, time.UTC), ptr(4)},
		{"first minute of the gap in Berlin", time.Date(2027, 4, 25, 22, 0, 0, 0, time.UTC), ptr(4)},
		{"last minute of the gap", time.Date(2027, 5, 2, 21, 59, 0, 0, time.UTC), ptr(4)},
		{"window 4 opens", time.Date(2027, 5, 2, 22, 0, 0, 0, time.UTC), ptr(5)},
		{"last day of window 4", time.Date(2027, 5, 23, 12, 0, 0, 0, time.UTC), ptr(5)},
		{"gap before the last window", time.Date(2027, 5, 27, 12, 0, 0, 0, time.UTC), ptr(5)},
		{"inside the last window", time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC), nil},
		{"after the last window", time.Date(2027, 6, 25, 12, 0, 0, 0, time.UTC), nil},
	} {
		r, err := join(t, s, 1, 31, nil, nil, tc.at)
		if err != nil || r.Kind != roster.KindAddition {
			t.Fatalf("%s: %+v %v", tc.name, r, err)
		}
		if (r.Effective == nil) != (tc.want == nil) || (r.Effective != nil && *r.Effective != *tc.want) {
			t.Errorf("%s: effective %v, want %v", tc.name, effectiveText(r.Effective), effectiveText(tc.want))
		}
		mustExec(t, s, "DELETE FROM roster_memberships WHERE player_id = 31")
	}

	gap := time.Date(2027, 4, 28, 12, 0, 0, 0, time.UTC)
	if r, err := join(t, s, 1, 32, nil, nil, gap); err != nil || r.Effective == nil || *r.Effective != 4 {
		t.Fatalf("gap addition: %+v %v", r, err)
	}
	postponedDay := time.Date(2027, 5, 5, 12, 0, 0, 0, time.UTC)
	if err := s.CheckDACHLineup(ctx, 12, 1, []int64{1, 2, 3, 32}, postponedDay); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("window 3 fixture postponed into window 4: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 12, 1, []int64{1, 2, 3, 32}, gap.Add(time.Hour)); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("window 3 fixture played in the gap: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 15, 1, []int64{1, 2, 3, 32}, postponedDay); err != nil {
		t.Fatalf("window 4 fixture: %v", err)
	}
	if got, err := s.DACHEligiblePlayers(ctx, 12, 1, postponedDay); err != nil || slices.Contains(got, 32) {
		t.Fatalf("eligible for the postponed fixture: %v %v", got, err)
	}
}

func effectiveText(p *int) any {
	if p == nil {
		return "pending"
	}
	return *p
}

func TestDACHTransfersNeedALeagueOfficial(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	mustJoin(t, s, 2, preseason, span(13, 18)...)
	mustJoin(t, s, 3, preseason, span(19, 24)...)
	mustJoin(t, s, 4, preseason, span(25, 30)...)
	mustExec(t, s, `
		INSERT INTO accounts (id, email, name, password_hash, disabled_at) VALUES
			(6, 'p13@example.org', 'P13', 'x', NULL), (7, 'gone@example.org', 'G', 'x', '2027-01-15T00:00:00Z');
		INSERT INTO account_roles (account_id, role) VALUES (7, 'admin');
		INSERT INTO player_accounts (player_id, account_id, reason, verified_at) VALUES (13, 6, 'Test', '2027-01-01T00:00:00Z');`)
	manager2, deputy2, nobody, retired, admin := ptr[int64](3), ptr[int64](6), ptr[int64](5), ptr[int64](7), ptr[int64](1)
	if _, err := s.GrantDeputy(ctx, 4, 2, 6, 13, []roster.Permission{roster.PermRoster}, manager2, preseason); err != nil {
		t.Fatal(err)
	}

	if err := s.LeaveDACHRoster(ctx, 4, 3, 19, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	before := membershipCount(t, s, 19)
	for _, tc := range []struct {
		name string
		by   *int64
		want error
	}{
		{"manager re-registers a released player", manager2, roster.ErrTransferNeedsOfficial},
		{"deputy with the roster duty", deputy2, roster.ErrTransferNeedsOfficial},
		{"system path", nil, roster.ErrTransferNeedsOfficial},
		{"disabled admin account", retired, roster.ErrForbidden},
		{"stranger", nobody, roster.ErrForbidden},
	} {
		if _, err := join(t, s, 2, 19, nil, tc.by, inMD1); !errors.Is(err, tc.want) || !errors.Is(err, roster.ErrForbidden) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 19, Departing: ptr[int64](18)}, manager2, inMD1); !errors.Is(err, roster.ErrTransferNeedsOfficial) {
		t.Fatalf("manager with a departure: %v", err)
	}
	if n := membershipCount(t, s, 19); n != before {
		t.Fatalf("refused transfers wrote %d stints", n-before)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 2); ro.AdditionsUsed != 0 || len(ro.Active) != 6 {
		t.Fatalf("refused transfers changed team 2: %+v", ro)
	}

	r, err := join(t, s, 2, 19, nil, admin, inMD1)
	if err != nil || r.Kind != roster.KindTransfer || r.Effective == nil || *r.Effective != 2 {
		t.Fatalf("official transfers the released player: %+v %v", r, err)
	}
	var createdBy, auditBy int64
	var transferFrom *int64
	if err := s.db.QueryRow("SELECT created_by, transfer_from FROM roster_memberships WHERE id = ?", r.MembershipID).Scan(&createdBy, &transferFrom); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT account_id FROM audit_log WHERE action = 'roster.join' AND player_id = 19 ORDER BY id DESC LIMIT 1").Scan(&auditBy); err != nil {
		t.Fatal(err)
	}
	if createdBy != 1 || transferFrom == nil || auditBy != 1 {
		t.Fatalf("transfer record: by %d, from %v, audit by %d", createdBy, transferFrom, auditBy)
	}

	// Released by the recipient, the player's origin is now team 2: their
	// first team can't take them back without an official either.
	if err := s.LeaveDACHRoster(ctx, 4, 2, 19, manager2, inMD1.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, team := range []int64{3, 4} {
		if _, err := join(t, s, team, 19, nil, nil, inMD1.Add(2*time.Hour)); !errors.Is(err, roster.ErrTransferNeedsOfficial) {
			t.Fatalf("team %d re-registers after a second release: %v", team, err)
		}
	}
	if r, err := join(t, s, 2, 19, nil, manager2, inMD1.Add(2*time.Hour)); err != nil || r.Kind != roster.KindAddition {
		t.Fatalf("team 2 takes back its own released player: %+v %v", r, err)
	}

	if r, err := join(t, s, 1, 25, nil, admin, inMD1); err != nil || r.Kind != roster.KindTransfer {
		t.Fatalf("official moves a listed player: %+v %v", r, err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 4); len(ro.Active) != 5 || ro.Former[0].PlayerID != 25 {
		t.Fatalf("source team after the move: %+v", ro)
	}
	if _, err := join(t, s, 3, 26, nil, admin, inMD1); !errors.Is(err, roster.ErrSameDivision) {
		t.Fatalf("official transfer within division 2: %v", err)
	}
	if _, err := join(t, s, 2, 27, nil, admin, inMD1); !errors.Is(err, roster.ErrAdditionsExhausted) {
		t.Fatalf("official transfer past the additions: %v", err)
	}
	mustExec(t, s, `INSERT INTO roster_memberships (season_id, team_id, player_id, kind, joined_at, effective_matchday)
		SELECT 4, 1, id, 'initial', '2027-02-01T00:00:00Z', 0 FROM players WHERE id BETWEEN 7 AND 11`)
	if _, err := join(t, s, 1, 28, nil, admin, inMD1); !errors.Is(err, roster.ErrRosterFull) {
		t.Fatalf("official transfer into a full roster: %v", err)
	}
	if r, err := join(t, s, 1, 28, ptr[int64](11), admin, inMD1); err != nil || r.Kind != roster.KindTransfer {
		t.Fatalf("official transfer with a departure: %+v %v", r, err)
	}
}

func TestDACHConcurrentOfficialTransfers(t *testing.T) {
	s := dachLeague(t)
	mustJoin(t, s, 3, preseason, span(19, 24)...)
	if err := s.LeaveDACHRoster(context.Background(), 4, 3, 19, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, team := range []int64{1, 2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = join(t, s, team, 19, nil, ptr[int64](1), inMD1)
		}()
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("both or neither transfer went through: %v", errs)
	}
	var active int
	if err := s.db.QueryRow("SELECT count(*) FROM roster_memberships WHERE player_id = 19 AND left_at IS NULL").Scan(&active); err != nil || active != 1 {
		t.Fatalf("player 19 active on %d rosters: %v", active, err)
	}
}

func TestDACHDepartureBelowSix(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	manager := ptr[int64](2)
	mustJoin(t, s, 1, preseason, span(1, 6)...)
	mustJoin(t, s, 4, preseason, span(25, 29)...)
	issues := func(team int64) []roster.Issue {
		t.Helper()
		ro, err := s.DACHRoster(ctx, 4, team)
		if err != nil {
			t.Fatal(err)
		}
		return ro.Issues
	}

	if err := s.LeaveDACHRoster(ctx, 4, 1, 6, manager, preseason); err != nil {
		t.Fatal(err)
	}
	if got := issues(1); !slices.Equal(got, []roster.Issue{roster.IssueBelowMinimum}) {
		t.Fatalf("five before the season: %v", got)
	}
	mustJoin(t, s, 1, preseason.Add(time.Hour), 6)
	if got := issues(1); len(got) != 0 {
		t.Fatalf("six at the start: %v", got)
	}

	for _, p := range []int64{5, 6} {
		if err := s.LeaveDACHRoster(ctx, 4, 1, p, manager, inMD1); err != nil {
			t.Fatalf("departure of %d below six: %v", p, err)
		}
	}
	if got := issues(1); !slices.Equal(got, []roster.Issue{roster.IssueBelowMinimumReview}) {
		t.Fatalf("four in season: %v", got)
	}
	if got := issues(4); !slices.Equal(got, []roster.Issue{roster.IssueBelowMinimum, roster.IssueNoManager, roster.IssueNoCountry}) {
		t.Fatalf("never registered six: %v", got)
	}
	at := inMD1.Add(time.Hour)
	if err := s.CheckDACHLineup(ctx, 10, 1, []int64{1, 2, 3, 4}, at); err != nil {
		t.Fatalf("four eligible players on a short roster: %v", err)
	}
	if got, err := s.DACHEligiblePlayers(ctx, 10, 1, at); err != nil || !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Fatalf("eligible: %v %v", got, err)
	}

	if err := s.LeaveDACHRoster(ctx, 4, 1, 4, manager, at); err != nil {
		t.Fatal(err)
	}
	later := at.Add(time.Hour)
	if err := s.CheckDACHLineup(ctx, 10, 1, []int64{1, 2, 3, 4}, later); !errors.Is(err, roster.ErrNotMember) {
		t.Fatalf("three left, departed player named: %v", err)
	}
	if got, _ := s.DACHEligiblePlayers(ctx, 10, 1, later); len(got) != 3 {
		t.Fatalf("three left: %v", got)
	}

	// A short roster earns no extra additions, and new players wait for the
	// next matchday.
	for _, p := range []int64{31, 32} {
		if r, err := join(t, s, 1, p, nil, manager, later); err != nil || r.Kind != roster.KindAddition || *r.Effective != 2 {
			t.Fatalf("addition %d to a short roster: %+v %v", p, r, err)
		}
	}
	if _, err := join(t, s, 1, 33, nil, manager, later); !errors.Is(err, roster.ErrAdditionsExhausted) {
		t.Fatalf("third addition to a short roster: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 10, 1, []int64{1, 2, 3, 31}, later); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("addition in its own matchday: %v", err)
	}
	if got := issues(1); !slices.Equal(got, []roster.Issue{roster.IssueBelowMinimumReview}) {
		t.Fatalf("five after two additions: %v", got)
	}
}

func TestDuelWithAShortRoster(t *testing.T) {
	s := duelLeague(t)
	for _, p := range []int64{5, 6} {
		if err := s.LeaveDACHRoster(context.Background(), 4, 1, p, nil, duelEarly.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if ro, _ := s.DACHRoster(context.Background(), 4, 1); !slices.Equal(ro.Issues, []roster.Issue{roster.IssueBelowMinimumReview}) {
		t.Fatalf("issues: %v", ro.Issues)
	}
	duelRefused(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 5), draft.ErrLineup)
	duelDo(t, s, duelMgrA, duelEarly, duelLineup(1, 2, 3, 4))
}
