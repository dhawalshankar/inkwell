package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// dachScheduleLeague is Saison 4 (dach2027) with matchday 1 (15.02.–07.03.2027,
// reported by Sunday 21.02.), matchday 3 reported on 28.03., the day clocks go
// forward, matchday 11 (25.10.–14.11.) reported on 31.10., the day they go
// back, and the makeup week 15.–21.11. Saison 3 is legacy, its matchday 1
// (01.–14.03.2027) answered by 23.02. 23:00 UTC.
func dachScheduleLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (3, 'Saison 3', '2026-09-01', 0);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'), (3, 'ducks', 'Puddle Ducks');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 1), (3, 1, 1), (3, 2, 1);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to, report_by) VALUES
			(1, 4, 1, '2027-02-15', '2027-03-07', '2027-02-21'),
			(3, 4, 3, '2027-03-22', '2027-04-25', '2027-03-28'),
			(11, 4, 11, '2027-10-25', '2027-11-14', '2027-10-31');
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (5, 3, 1, '2027-03-01', '2027-03-14');
		INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES (4, 'makeup', 'Nachholwoche', '2027-11-15', '2027-11-21');
		INSERT INTO matches (id, season_id, stage, matchday_id, team_a, team_b) VALUES
			(40, 4, 'regular', 1, 1, 2),
			(41, 4, 'regular', 11, 1, 3),
			(42, 4, 'regular', 3, 2, 3),
			(30, 3, 'regular', 5, 1, 2);`)
	return s
}

func utcAt(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDACHReportDeadlineInBerlin(t *testing.T) {
	s := dachScheduleLeague(t)
	for _, c := range []struct {
		team, match int64
		want        string
	}{
		{1, 40, "2027-02-21T23:00:00Z"},
		{2, 42, "2027-03-28T22:00:00Z"},
		{1, 41, "2027-10-31T23:00:00Z"},
	} {
		m := ref(t, s, c.team, c.match)
		if !AgreementOnly(m) {
			t.Fatalf("match %d isn't agreement only", c.match)
		}
		if by := RespondBy(m, ScheduleWindow(m).From); stamp(by) != c.want {
			t.Errorf("match %d: respond by %s, want %s", c.match, stamp(by), c.want)
		}
	}
	mustExec(t, s, "UPDATE matchdays SET report_by = NULL WHERE id = 1")
	if by := matchRespondBy(ref(t, s, 1, 40)); by == nil || stamp(*by) != "2027-02-21T23:00:00Z" {
		t.Fatalf("without a stored reporting day: %v", by)
	}
	if AgreementOnly(ref(t, s, 1, 30)) {
		t.Fatal("a legacy match is agreement only")
	}
}

func TestDACHProposalsCloseAtTheReportDeadline(t *testing.T) {
	s := dachScheduleLeague(t)
	ctx := context.Background()
	crows, ducks := ref(t, s, 1, 41), ref(t, s, 3, 41)
	start := utcAt("2027-11-10T18:00:00Z")
	// No day to answer is kept free: nothing binds by default.
	last, err := s.ProposeDate(ctx, 1, crows, start, nil, utcAt("2027-10-31T22:59:00Z"))
	if err != nil {
		t.Fatalf("a minute before the deadline: %v", err)
	}
	if _, err := s.ProposeDate(ctx, 1, crows, start.Add(time.Hour), nil, utcAt("2027-10-31T23:00:00Z")); !errors.Is(err, ErrReportDeadline) {
		t.Fatalf("at the deadline: %v", err)
	}
	if err := s.AnswerProposal(ctx, 3, ducks, last, true, nil, utcAt("2027-10-31T23:00:00Z")); !errors.Is(err, ErrReportDeadline) {
		t.Fatalf("answer at the deadline: %v", err)
	}
	if err := s.AnswerProposal(ctx, 3, ducks, last, true, nil, utcAt("2027-10-31T22:59:59Z")); err != nil {
		t.Fatalf("answer a second before: %v", err)
	}
	var scheduled string
	if err := s.db.QueryRow("SELECT scheduled_at FROM matches WHERE id = 41").Scan(&scheduled); err != nil || scheduled != "2027-11-10T18:00:00Z" {
		t.Fatalf("scheduled_at %q %v", scheduled, err)
	}
}

func TestDACHUnansweredProposalsLapse(t *testing.T) {
	s := dachScheduleLeague(t)
	ctx := context.Background()
	theirs, err := s.ProposeDate(ctx, 2, ref(t, s, 2, 40), utcAt("2027-03-01T18:00:00Z"), nil, utcAt("2027-02-10T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := s.ProposeDate(ctx, 2, ref(t, s, 2, 30), utcAt("2027-03-03T18:00:00Z"), nil, utcAt("2027-02-10T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.BindDueProposalsFor(ctx, 40, utcAt("2027-02-21T22:59:00Z")); err != nil || n != 0 {
		t.Fatalf("before the deadline: %d %v", n, err)
	}
	if proposalStatus(t, s, theirs) != "pending" {
		t.Fatal("lapsed early")
	}
	// Both deadlines have passed: the legacy proposal still binds, in the same run.
	ids, err := s.BindDueProposalMatches(ctx, utcAt("2027-02-23T23:00:00Z"))
	if err != nil || len(ids) != 1 || ids[0] != 30 {
		t.Fatalf("bound %v %v", ids, err)
	}
	if proposalStatus(t, s, legacy) != "accepted" {
		t.Fatal("the legacy proposal didn't bind")
	}
	var status string
	var byDefault bool
	var scheduled *string
	if err := s.db.QueryRow("SELECT p.status, p.by_default, m.scheduled_at FROM schedule_proposals p JOIN matches m ON m.id = p.match_id WHERE p.id = ?", theirs).
		Scan(&status, &byDefault, &scheduled); err != nil {
		t.Fatal(err)
	}
	if status != "superseded" || byDefault || scheduled != nil {
		t.Fatalf("dach2027 proposal %s by default %v, match dated %v", status, byDefault, scheduled)
	}
	var detail string
	if err := s.db.QueryRow("SELECT detail FROM audit_log WHERE action = 'schedule.lapse'").Scan(&detail); err != nil ||
		detail != `{"startsAt":"2027-03-01T18:00:00Z","team":"Bramble Badgers"}` {
		t.Fatalf("lapse audit %s %v", detail, err)
	}
	m := ref(t, s, 1, 40)
	now := utcAt("2027-02-22T12:00:00Z")
	if !AwaitingRuling(m, now) || CanPropose(m, now, 0, nil) {
		t.Fatal("after the deadline the league sets the date")
	}
	if _, err := s.ProposeDate(ctx, 1, m, utcAt("2027-03-01T18:00:00Z"), nil, now); !errors.Is(err, ErrReportDeadline) {
		t.Fatalf("propose after the deadline: %v", err)
	}
}

func TestDACHNeverBindsByDefault(t *testing.T) {
	s := dachScheduleLeague(t)
	ctx := context.Background()
	id, err := s.ProposeDate(ctx, 2, ref(t, s, 2, 40), utcAt("2027-03-01T18:00:00Z"), nil, utcAt("2027-02-10T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		return fix(ctx, tx, 40, id, "2027-03-01T18:00:00Z", true, nil, utcAt("2027-02-22T00:00:00Z"))
	})
	if !errors.Is(err, errNoDefaultBinding) {
		t.Fatalf("fix by default: %v", err)
	}
	if proposalStatus(t, s, id) != "pending" {
		t.Fatal("the refused binding was written")
	}
}

func TestDACHMakeupWeekForPostponedMatches(t *testing.T) {
	s := dachScheduleLeague(t)
	ctx := context.Background()
	crows, ducks := ref(t, s, 1, 41), ref(t, s, 3, 41)
	firstMinute := utcAt("2027-11-14T23:00:00Z")
	// The window still takes a date five days ahead until 09.11. 23:59 UTC.
	if _, err := s.ProposeDate(ctx, 1, crows, firstMinute, nil, utcAt("2027-11-09T22:59:00Z")); !errors.Is(err, ErrMakeupNotAllowed) {
		t.Fatalf("before it is postponed: %v", err)
	}
	if _, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 40), firstMinute, nil, utcAt("2027-02-10T12:00:00Z")); !errors.Is(err, ErrMakeupNotAllowed) {
		t.Fatalf("an early matchday's match: %v", err)
	}
	now := utcAt("2027-11-09T23:00:00Z")
	if !Postponed(crows, now) || AwaitingRuling(crows, now) {
		t.Fatal("postponed")
	}
	if _, err := s.ProposeDate(ctx, 1, crows, firstMinute.Add(time.Minute), nil, now); err != nil {
		t.Fatalf("start of the makeup week: %v", err)
	}
	later := utcAt("2027-11-12T12:00:00Z")
	if _, err := s.ProposeDate(ctx, 1, crows, utcAt("2027-11-21T23:00:00Z"), nil, later); !errors.Is(err, ErrOutsideWindow) {
		t.Fatalf("after the makeup week: %v", err)
	}
	last, err := s.ProposeDate(ctx, 1, crows, utcAt("2027-11-21T22:59:00Z"), nil, later)
	if err != nil {
		t.Fatalf("last minute of the makeup week: %v", err)
	}
	d, err := s.MatchSchedule(ctx, 3, ducks, later)
	if err != nil {
		t.Fatal(err)
	}
	if !d.AgreementOnly || !d.Postponed || d.Makeup == nil || stamp(d.Makeup.From) != "2027-11-14T23:00:00Z" ||
		stamp(d.Makeup.To) != "2027-11-21T23:00:00Z" || !d.CanPropose || d.RespondBy != nil {
		t.Fatalf("schedule %+v", d)
	}
	if err := s.AnswerProposal(ctx, 3, ducks, last, true, nil, later); err != nil {
		t.Fatal(err)
	}
	var matchday int64
	var scheduled string
	if err := s.db.QueryRow("SELECT matchday_id, scheduled_at FROM matches WHERE id = 41").Scan(&matchday, &scheduled); err != nil ||
		matchday != 11 || scheduled != "2027-11-21T22:59:00Z" {
		t.Fatalf("matchday %d, scheduled %s, %v", matchday, scheduled, err)
	}
}

func TestDACHUnansweredMakeupProposalLapses(t *testing.T) {
	s := dachScheduleLeague(t)
	ctx := context.Background()
	start := utcAt("2027-11-18T18:00:00Z")
	id, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 41), start, nil, utcAt("2027-11-10T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.BindDueProposals(ctx, start.Add(-ScheduleLead)); err != nil || n != 0 {
		t.Fatalf("bound %d %v", n, err)
	}
	if proposalStatus(t, s, id) != "superseded" {
		t.Fatal("didn't lapse")
	}
}
