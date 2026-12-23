package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"inkwell/internal/roster"
)

var (
	preseason = time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	inMD1     = time.Date(2027, 2, 20, 12, 0, 0, 0, time.UTC)
	inMD2     = time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	inMD3     = time.Date(2027, 4, 10, 12, 0, 0, 0, time.UTC)
)

// Accounts: 1 admin, 2 manager of team 1, 3 manager of team 2, 4 an
// account of player 2 on team 1, 5 nobody.
func dachLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES
			(3, 'Saison 3', '2026-02-01', 0, 'legacy'), (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO teams (id, slug, name, country) VALUES
			(1, 'crows', 'Soot Crows', 'DE'), (2, 'badgers', 'Bramble Badgers', 'AT'),
			(3, 'ducks', 'Puddle Ducks', 'CH'), (4, 'owls', 'Ink Owls', NULL), (5, 'newts', 'Newts', NULL);
		INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES
			(3, 1, 1, 0), (4, 1, 1, 0), (4, 2, 1, 0), (4, 3, 2, 0), (4, 4, 2, 0), (4, 5, 2, 1);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
			(41, 4, 1, '2027-02-15', '2027-03-07'), (42, 4, 2, '2027-03-08', '2027-04-04'), (43, 4, 3, '2027-04-05', '2027-04-25');
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(10, 4, 41, 'regular', 1, 2, '2027-03-25T18:00:00Z'),
			(11, 4, 42, 'regular', 1, 2, '2027-03-30T18:00:00Z'),
			(13, 4, NULL, 'final', 1, 2, '2027-11-28T18:00:00Z'),
			(14, 4, NULL, 'div1_relegation', 1, 3, '2027-02-07T18:00:00Z');
		INSERT INTO accounts (id, email, name, password_hash, disabled_at) VALUES
			(1, 'admin@example.org', 'A', 'x', NULL), (2, 'm1@example.org', 'M1', 'x', NULL), (3, 'm2@example.org', 'M2', 'x', NULL),
			(4, 'p2@example.org', 'P2', 'x', NULL), (5, 'nobody@example.org', 'N', 'x', NULL);
		INSERT INTO account_roles (account_id, role) VALUES (1, 'admin'), (2, 'manager'), (3, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 2, '2027-01-01T00:00:00Z'), (2, 3, '2027-01-01T00:00:00Z');`)
	for id := 1; id <= 40; id++ {
		mustExec(t, s, "INSERT INTO players (id, slug, name) VALUES (?, ?, ?)", id, "p"+string(rune('a'+id/26))+string(rune('a'+id%26)), "Player")
		if id != 40 {
			mustExec(t, s, "INSERT INTO player_attestations (player_id, kind, attested_at) VALUES (?, 'min_age_13', '2027-01-01T00:00:00Z')", id)
		}
	}
	return s
}

func join(t *testing.T, s *Store, team, player int64, departing *int64, by *int64, now time.Time) (DACHJoinResult, error) {
	t.Helper()
	return s.JoinDACHRoster(context.Background(), DACHJoin{SeasonID: 4, TeamID: team, PlayerID: player, Departing: departing}, by, now)
}

func mustJoin(t *testing.T, s *Store, team int64, now time.Time, players ...int64) {
	t.Helper()
	for _, p := range players {
		if _, err := join(t, s, team, p, nil, nil, now); err != nil {
			t.Fatalf("player %d to team %d: %v", p, team, err)
		}
	}
}

func span(from, to int64) []int64 {
	var out []int64
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func TestDACHInitialRoster(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()

	r, err := join(t, s, 1, 1, nil, nil, preseason)
	if err != nil || r.Kind != roster.KindInitial || r.Effective == nil || *r.Effective != roster.Preseason {
		t.Fatalf("first player: %+v %v", r, err)
	}
	ro, err := s.DACHRoster(ctx, 4, 1)
	if err != nil || len(ro.Active) != 1 || !slices.Equal(ro.Issues, []roster.Issue{roster.IssueBelowMinimum}) {
		t.Fatalf("one player: %+v %v", ro, err)
	}
	mustJoin(t, s, 1, preseason, span(2, 12)...)
	if _, err := join(t, s, 1, 13, nil, nil, preseason); !errors.Is(err, roster.ErrRosterFull) {
		t.Fatalf("13th player: %v", err)
	}
	if _, err := join(t, s, 2, 40, nil, nil, preseason); !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("unattested: %v", err)
	}
	if err := s.AttestMinimumAge(ctx, 4, 2, 40, ptr[int64](5), preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("stranger attests: %v", err)
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 40, AttestMinAge: true}, ptr[int64](3), preseason); err != nil {
		t.Fatalf("attested with the registration: %v", err)
	}
	if _, err := join(t, s, 3, 5, nil, nil, preseason); !errors.Is(err, roster.ErrOnOtherRoster) {
		t.Fatalf("on another roster: %v", err)
	}
	if err := s.LeaveDACHRoster(ctx, 4, 1, 5, nil, preseason); err != nil {
		t.Fatal(err)
	}
	if r, err := join(t, s, 2, 5, nil, nil, preseason.Add(time.Hour)); err != nil || r.Kind != roster.KindInitial {
		t.Fatalf("moves before the season, same division: %+v %v", r, err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 2); ro.AdditionsUsed != 0 || ro.AdditionsLeft != 2 {
		t.Fatalf("initial players counted as additions: %+v", ro)
	}
	ro, err = s.DACHRoster(ctx, 4, 1)
	if err != nil || len(ro.Active) != 11 || len(ro.Former) != 1 || len(ro.Issues) != 0 || ro.Managers != 1 {
		t.Fatalf("team 1: %+v %v", ro, err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 4); !slices.Equal(ro.Issues, []roster.Issue{roster.IssueBelowMinimum, roster.IssueNoManager, roster.IssueNoCountry}) {
		t.Fatalf("team 4 issues: %v", ro.Issues)
	}

	if err := s.SetTeamCountry(ctx, 4, 4, "LI", nil, preseason); !errors.Is(err, roster.ErrUnknownCountry) {
		t.Fatalf("LI: %v", err)
	}
	if err := s.SetTeamCountry(ctx, 4, 1, roster.Switzerland, ptr[int64](3), preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("other team's manager: %v", err)
	}
	if err := s.SetTeamCountry(ctx, 4, 1, roster.Switzerland, ptr[int64](2), preseason); err != nil {
		t.Fatal(err)
	}

	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 3, TeamID: 1, PlayerID: 30}, nil, preseason); !errors.Is(err, ErrNotDACHSeason) {
		t.Fatalf("legacy season: %v", err)
	}
	if _, err := s.DACHRoster(ctx, 3, 1); !errors.Is(err, ErrNotDACHSeason) {
		t.Fatalf("legacy roster: %v", err)
	}
}

func TestDACHAdditionsAndTransfers(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustJoin(t, s, 1, preseason, span(1, 12)...)
	mustJoin(t, s, 2, preseason, span(13, 18)...)
	mustJoin(t, s, 3, preseason, span(19, 24)...)
	mustJoin(t, s, 4, preseason, span(25, 30)...)

	if _, err := join(t, s, 1, 31, nil, nil, inMD1); !errors.Is(err, roster.ErrRosterFull) {
		t.Fatalf("full in season: %v", err)
	}
	r, err := join(t, s, 1, 31, ptr[int64](12), nil, inMD1)
	if err != nil || r.Kind != roster.KindAddition || r.Effective == nil || *r.Effective != 2 {
		t.Fatalf("addition with departure: %+v %v", r, err)
	}
	if _, err := join(t, s, 1, 12, ptr[int64](11), nil, inMD2); err != nil {
		t.Fatalf("rejoin after leaving: %v", err)
	}
	if _, err := join(t, s, 1, 32, ptr[int64](10), nil, inMD2); !errors.Is(err, roster.ErrAdditionsExhausted) {
		t.Fatalf("third addition: %v", err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 1); ro.AdditionsUsed != 2 || ro.AdditionsLeft != 0 || len(ro.Active) != 12 {
		t.Fatalf("after two additions: %+v", ro)
	}

	r, err = join(t, s, 2, 19, nil, ptr[int64](1), inMD1)
	if err != nil || r.Kind != roster.KindTransfer || *r.Effective != 2 {
		t.Fatalf("transfer from division 2: %+v %v", r, err)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 3); len(ro.Active) != 5 || ro.Former[0].PlayerID != 19 || ro.AdditionsUsed != 0 {
		t.Fatalf("source team after the transfer: %+v", ro)
	}
	if ro, _ := s.DACHRoster(ctx, 4, 2); ro.AdditionsUsed != 1 {
		t.Fatalf("transfer not counted for the recipient: %+v", ro)
	}
	if _, err := join(t, s, 3, 13, nil, ptr[int64](1), inMD1); err != nil {
		t.Fatalf("admin moves a listed player: %v", err)
	}
	if _, err := join(t, s, 2, 20, nil, ptr[int64](3), inMD1); !errors.Is(err, roster.ErrTransferNeedsOfficial) {
		t.Fatalf("manager takes a player another team still lists: %v", err)
	}
	if err := s.LeaveDACHRoster(ctx, 4, 3, 20, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO roster_memberships (season_id, team_id, player_id, kind, joined_at, effective_matchday)
		SELECT 4, 2, id, 'initial', '2027-02-01T00:00:00Z', 0 FROM players WHERE id BETWEEN 34 AND 39`)
	if _, err := join(t, s, 2, 20, nil, ptr[int64](1), inMD1); !errors.Is(err, roster.ErrRosterFull) {
		t.Fatalf("transfer into a full roster: %v", err)
	}
	mustExec(t, s, "DELETE FROM roster_memberships WHERE team_id = 2 AND player_id BETWEEN 34 AND 39")
	if _, err := join(t, s, 2, 20, nil, ptr[int64](3), inMD1); !errors.Is(err, roster.ErrTransferNeedsOfficial) {
		t.Fatalf("manager re-registers a released player: %v", err)
	}
	if r, err := join(t, s, 2, 20, nil, ptr[int64](1), inMD1); err != nil || r.Kind != roster.KindTransfer {
		t.Fatalf("transfer once released: %+v %v", r, err)
	}
	if _, err := join(t, s, 2, 1, nil, nil, inMD1); !errors.Is(err, roster.ErrSameDivision) {
		t.Fatalf("transfer within division 1: %v", err)
	}
	if err := s.LeaveDACHRoster(ctx, 4, 4, 25, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, s, 3, 25, nil, nil, inMD2); !errors.Is(err, roster.ErrSameDivision) {
		t.Fatalf("leave and rejoin within division 2: %v", err)
	}
	if _, err := join(t, s, 5, 26, nil, nil, inMD1); !errors.Is(err, roster.ErrPolicyUndefined) {
		t.Fatalf("transfer to a qualifier entry: %v", err)
	}

	r, err = join(t, s, 3, 33, nil, nil, inMD3)
	if err != nil || r.Kind != roster.KindAddition || r.Effective != nil {
		t.Fatalf("addition in the last window: %+v %v", r, err)
	}
	if err := s.RuleDACHEffective(ctx, r.MembershipID, 4, "finals", ptr[int64](2), inMD3); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("manager rules: %v", err)
	}
	if err := s.RuleDACHEffective(ctx, r.MembershipID, 5, "", ptr[int64](1), inMD3); !errors.Is(err, ErrBadSlot) {
		t.Fatalf("slot past the finals: %v", err)
	}
	if err := s.RuleDACHEffective(ctx, r.MembershipID, 4, "council: finals only", ptr[int64](1), inMD3); err != nil {
		t.Fatal(err)
	}
	if err := s.RuleDACHEffective(ctx, r.MembershipID, 4, "", ptr[int64](1), inMD3); !errors.Is(err, ErrAlreadyRuled) {
		t.Fatalf("ruled twice: %v", err)
	}
	ro, _ := s.DACHRoster(ctx, 4, 3)
	for _, m := range ro.Active {
		if m.PlayerID == 33 && (m.Effective == nil || *m.Effective != 4 || m.Ruling == nil) {
			t.Fatalf("ruled member: %+v", m)
		}
	}
}

func TestDACHLineupEligibility(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustJoin(t, s, 1, preseason, span(1, 8)...)
	mustJoin(t, s, 2, preseason, span(13, 18)...)
	mustJoin(t, s, 1, inMD1, 9)
	if err := s.LeaveDACHRoster(ctx, 4, 1, 8, nil, inMD2); err != nil {
		t.Fatal(err)
	}

	check := func(match int64, players []int64, at time.Time) error {
		return s.CheckDACHLineup(ctx, match, 1, players, at)
	}
	var ie *IneligibleError
	if err := check(10, []int64{1, 2, 3, 4}, inMD1); err != nil {
		t.Fatalf("initial players: %v", err)
	}
	if err := check(10, []int64{1, 2, 3, 9}, inMD1); !errors.As(err, &ie) || ie.PlayerID != 9 || !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("addition in its own matchday: %v", err)
	}
	if err := check(10, []int64{1, 2, 3, 9}, inMD2); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("matchday 1 fixture postponed into matchday 2: %v", err)
	}
	if err := check(11, []int64{1, 2, 3, 9}, inMD2); err != nil {
		t.Fatalf("next matchday: %v", err)
	}
	if err := check(13, []int64{1, 2, 3, 9}, inMD3); err != nil {
		t.Fatalf("finals: %v", err)
	}
	if err := check(14, []int64{1, 2, 3, 9}, inMD1); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("addition in a preseason tie: %v", err)
	}
	if err := check(11, []int64{1, 2, 3, 8}, inMD2.Add(time.Hour)); !errors.Is(err, roster.ErrNotMember) {
		t.Fatalf("departed player: %v", err)
	}
	if err := check(10, []int64{1, 2, 3, 8}, inMD1); err != nil {
		t.Fatalf("former lineup with the departed player: %v", err)
	}
	if err := check(10, []int64{1, 2, 2, 3}, inMD1); !errors.Is(err, roster.ErrDuplicatePlayer) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := check(10, []int64{1, 13}, inMD1); !errors.Is(err, roster.ErrNotMember) {
		t.Fatalf("opponent's player: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 14, 2, []int64{13}, inMD1); !errors.Is(err, ErrNotInMatch) {
		t.Fatalf("team not in the match: %v", err)
	}
	mustExec(t, s, "INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (45, 4, 5, '2027-05-10', '2027-05-30')")
	gap := time.Date(2027, 5, 1, 12, 0, 0, 0, time.UTC)
	r, err := join(t, s, 2, 19, nil, nil, gap)
	if err != nil || r.Effective == nil || *r.Effective != 5 {
		t.Fatalf("addition between windows: %+v %v", r, err)
	}
	if err := s.RuleDACHEffective(ctx, r.MembershipID, 3, "", nil, gap); !errors.Is(err, ErrAlreadyRuled) {
		t.Fatalf("ruling on a gap addition: %v", err)
	}
	if err := s.CheckDACHLineup(ctx, 13, 2, []int64{19}, gap); err != nil {
		t.Fatalf("gap addition in the finals: %v", err)
	}
	mustExec(t, s, "DELETE FROM matchdays WHERE id = 45")

	got, err := s.DACHEligiblePlayers(ctx, 11, 1, inMD2.Add(time.Hour))
	if err != nil || !slices.Equal(got, []int64{1, 2, 3, 4, 5, 6, 7, 9}) {
		t.Fatalf("eligible for matchday 2: %v %v", got, err)
	}

	mustExec(t, s, `
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (31, 3, 1, '2026-02-15', '2026-03-01');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 2, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (30, 3, 31, 1, 2);`)
	if err := check(30, []int64{1}, inMD1); !errors.Is(err, ErrNotDACHSeason) {
		t.Fatalf("legacy match: %v", err)
	}
}

func TestDACHSeasonStartsAtBerlinMidnight(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	beforeMidnight := time.Date(2027, 2, 14, 22, 30, 0, 0, time.UTC)
	afterMidnight := time.Date(2027, 2, 14, 23, 30, 0, 0, time.UTC)
	if r, err := join(t, s, 1, 1, nil, nil, beforeMidnight); err != nil || r.Kind != roster.KindInitial {
		t.Fatalf("23:30 in Berlin on 14 February: %+v %v", r, err)
	}
	if r, err := join(t, s, 1, 2, nil, nil, afterMidnight); err != nil || r.Kind != roster.KindAddition || *r.Effective != 2 {
		t.Fatalf("00:30 in Berlin on 15 February: %+v %v", r, err)
	}
	if err := s.LeaveDACHRoster(ctx, 4, 1, 1, nil, afterMidnight); err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, s, 2, 1, nil, nil, afterMidnight.Add(time.Minute)); !errors.Is(err, roster.ErrSameDivision) {
		t.Fatalf("a stint left on the first day counts for transfers: %v", err)
	}
}

func TestDACHAuthorization(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	manager, rival, deputy, nobody, admin := ptr[int64](2), ptr[int64](3), ptr[int64](4), ptr[int64](5), ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 6)...)

	if _, err := join(t, s, 1, 7, nil, nobody, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("stranger: %v", err)
	}
	if _, err := join(t, s, 1, 7, nil, rival, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("other team's manager: %v", err)
	}
	if _, err := join(t, s, 1, 7, nil, manager, preseason); err != nil {
		t.Fatalf("manager: %v", err)
	}
	if _, err := join(t, s, 1, 8, nil, admin, preseason); err != nil {
		t.Fatalf("admin: %v", err)
	}

	if _, err := s.VerifyPlayerAccount(ctx, 4, 2, "confirmed in person", admin, preseason); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 13, []roster.Permission{roster.PermResult}, manager, preseason); !errors.Is(err, ErrNoRoster) {
		t.Fatalf("deputy off the roster: %v", err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 2, []roster.Permission{roster.PermResult}, nobody, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("stranger grants: %v", err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 2, []roster.Permission{roster.PermResult, roster.PermLineup}, manager, preseason); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthorizeDACH(ctx, 4, 4, 1, roster.PermResult, inMD1); err != nil {
		t.Fatalf("deputy confirms results: %v", err)
	}
	if err := s.AuthorizeDACH(ctx, 4, 4, 2, roster.PermResult, inMD1); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("deputy for another team: %v", err)
	}
	if _, err := join(t, s, 1, 9, nil, deputy, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("deputy without the roster permission: %v", err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 5, 3, nil, deputy, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("deputy names a deputy: %v", err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 2, []roster.Permission{roster.PermRoster}, manager, preseason.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, s, 1, 9, nil, deputy, preseason.Add(time.Hour)); err != nil {
		t.Fatalf("deputy with the roster permission: %v", err)
	}
	deps, err := s.TeamDeputies(ctx, 4, 1)
	if err != nil || len(deps) != 1 || !slices.Equal(deps[0].Permissions, []roster.Permission{roster.PermRoster}) {
		t.Fatalf("deputies: %+v %v", deps, err)
	}
	if err := s.AuthorizeDACH(ctx, 4, 4, 1, roster.PermResult, inMD1); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("replaced grant keeps the old permission: %v", err)
	}

	if err := s.LeaveDACHRoster(ctx, 4, 1, 2, manager, inMD1); err != nil {
		t.Fatal(err)
	}
	if a, err := s.DACHActor(ctx, 4, 4, 1, inMD1.Add(time.Hour)); err != nil || a.Can(roster.PermRoster) {
		t.Fatalf("deputy who left the roster: %+v %v", a, err)
	}
	if deps, _ := s.TeamDeputies(ctx, 4, 1); len(deps) != 0 {
		t.Fatalf("grant outlived the membership: %+v", deps)
	}
	if err := s.RevokeDeputy(ctx, 4, 1, 4, manager, inMD1); !errors.Is(err, ErrNoDeputy) {
		t.Fatalf("revoke a lapsed grant: %v", err)
	}
	var grants, revoked int
	if err := s.db.QueryRow(`SELECT count(*), count(revoked_at) FROM team_deputies`).Scan(&grants, &revoked); err != nil || grants != 2 || revoked != 2 {
		t.Fatalf("grant history: %d grants, %d revoked, %v", grants, revoked, err)
	}
	var audited int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit_log WHERE action IN ('deputy.grant', 'roster.join', 'roster.leave')`).Scan(&audited); err != nil || audited != 12 {
		t.Fatalf("audit entries: %d %v", audited, err)
	}

	mustExec(t, s, "UPDATE accounts SET disabled_at = '2027-01-02T00:00:00Z' WHERE id = 2")
	if err := s.AuthorizeDACH(ctx, 2, 4, 1, roster.PermSchedule, inMD1); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("disabled manager: %v", err)
	}
}

func TestDACHAttestationStaysWithTheTeam(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	manager, rival, deputy, admin := ptr[int64](2), ptr[int64](3), ptr[int64](4), ptr[int64](1)
	attested := func(player int64) (by *int64) {
		t.Helper()
		if err := s.db.QueryRow("SELECT attested_by FROM player_attestations WHERE player_id = ?", player).Scan(&by); err != nil {
			t.Fatal(err)
		}
		return by
	}
	isAttested := func(player int64) bool {
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM player_attestations WHERE player_id = ?", player).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	mustJoin(t, s, 1, preseason, span(1, 12)...)

	for name, by := range map[string]*int64{"own manager": manager, "rival manager": rival, "deputy": deputy} {
		if err := s.AttestMinimumAge(ctx, 4, 1, 40, by, preseason); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("%s attests apart from a registration: %v", name, err)
		}
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 40, AttestMinAge: true}, manager, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("manager attests by registering for another team: %v", err)
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 1, PlayerID: 40, AttestMinAge: true}, manager, preseason); !errors.Is(err, roster.ErrRosterFull) {
		t.Fatalf("full roster: %v", err)
	}
	if isAttested(40) {
		t.Fatal("a refused registration kept its attestation")
	}
	if _, err := s.JoinDACHRoster(ctx, DACHJoin{SeasonID: 4, TeamID: 1, PlayerID: 40, Departing: ptr[int64](12), AttestMinAge: true}, manager, preseason); err != nil {
		t.Fatal(err)
	}
	if by := attested(40); by == nil || *by != 2 {
		t.Fatalf("attested by %v", by)
	}

	id, res, err := s.CreateDACHPlayer(ctx, DACHJoin{SeasonID: 4, TeamID: 2, AttestMinAge: true}, RosterPlayerData{Name: "Neu Ling"}, rival, preseason)
	if err != nil || res.Kind != roster.KindInitial || !isAttested(id) {
		t.Fatalf("new player: %d %+v %v", id, res, err)
	}
	if _, _, err := s.CreateDACHPlayer(ctx, DACHJoin{SeasonID: 4, TeamID: 2}, RosterPlayerData{Name: "Ohne Zeugnis"}, rival, preseason); !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("new player without attestation: %v", err)
	}
	if _, _, err := s.CreateDACHPlayer(ctx, DACHJoin{SeasonID: 4, TeamID: 2, AttestMinAge: true}, RosterPlayerData{Name: "Fremd"}, manager, preseason); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("new player for another team: %v", err)
	}
	var orphans int
	if err := s.db.QueryRow("SELECT count(*) FROM players WHERE name IN ('Ohne Zeugnis', 'Fremd')").Scan(&orphans); err != nil || orphans != 0 {
		t.Fatalf("refused registrations left %d players: %v", orphans, err)
	}

	mustExec(t, s, "INSERT INTO players (id, slug, name) VALUES (50, 'late', 'Late')")
	if err := s.AttestMinimumAge(ctx, 4, 2, 50, admin, preseason); err != nil {
		t.Fatalf("admin attests: %v", err)
	}
	if by := attested(50); by == nil || *by != 1 {
		t.Fatalf("attested by %v", by)
	}
}

func TestDACHConcurrentEdits(t *testing.T) {
	s := dachLeague(t)
	mustJoin(t, s, 1, preseason, span(1, 6)...)

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = join(t, s, 1, int64(20+i), nil, nil, inMD1)
		})
	}
	wg.Wait()
	var ok, exhausted int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, roster.ErrAdditionsExhausted):
			exhausted++
		default:
			t.Fatalf("concurrent addition: %v", err)
		}
	}
	if ok != 2 || exhausted != 4 {
		t.Fatalf("%d additions, %d refused", ok, exhausted)
	}

	errs = make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = join(t, s, int64(3+i), 30, nil, nil, preseason)
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("two teams took the same player: %v, %v", errs[0], errs[1])
	}
	for _, err := range errs {
		if err != nil && !errors.Is(err, roster.ErrOnOtherRoster) {
			t.Fatalf("race loser: %v", err)
		}
	}
}

func TestSeasonKeepsItsCountry(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (5, 'Saison 5', '2028-02-15', 0, 'dach2027'), (6, 'Saison 6', NULL, 0, 'dach2027');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (5, 1, 1), (5, 4, 1);`)
	country := func(season, team int64) string {
		t.Helper()
		ro, err := s.DACHRoster(ctx, season, team)
		if err != nil {
			t.Fatal(err)
		}
		if ro.Country == nil {
			return ""
		}
		return *ro.Country
	}
	set := func(season, team int64, c roster.Country) {
		t.Helper()
		if err := s.SetTeamCountry(ctx, season, team, c, ptr[int64](1), preseason); err != nil {
			t.Fatal(err)
		}
	}
	want := func(name string, team int64, s4, s5 string) {
		t.Helper()
		if a, b := country(4, team), country(5, team); a != s4 || b != s5 {
			t.Fatalf("%s: Saison 4 %q, Saison 5 %q; want %q, %q", name, a, b, s4, s5)
		}
	}
	want("entered", 1, "DE", "DE")
	set(4, 1, roster.Austria)
	want("changed before the next season", 1, "AT", "AT")
	set(5, 1, roster.Switzerland)
	want("changed in the next season", 1, "AT", "CH")
	set(4, 1, roster.Germany)
	want("the finished season corrected", 1, "DE", "CH")
	mustExec(t, s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (6, 1, 1)")
	if got := country(6, 1); got != "CH" {
		t.Fatalf("a new entry starts with %q", got)
	}

	want("never said", 4, "", "")
	set(5, 4, roster.Austria)
	want("said only in the next season", 4, "", "AT")
	if ro, _ := s.DACHRoster(ctx, 4, 4); !slices.Contains(ro.Issues, roster.IssueNoCountry) {
		t.Fatalf("issues of the finished season: %v", ro.Issues)
	}
}
