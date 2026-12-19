package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// scheduleLeague is a current season of crows, bears and ducks with matchday 1
// from 30.11. to 13.12.2026 (proposals answered by 25.11. 00:00 German time)
// and matchday 2 after it. Match 20 (crows v bears, matchday 1) and the final
// 21 are undated; ducks play bears on matchday 1 and crows on matchday 2.
func scheduleLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'), (3, 'ducks', 'Puddle Ducks');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (1, 1, 1, '2026-11-30', '2026-12-13'), (2, 1, 2, '2026-12-14', '2026-12-27');
		INSERT INTO matches (id, season_id, stage, matchday_id, team_a, team_b, scheduled_at) VALUES
			(20, 1, 'regular', 1, 1, 2, NULL),
			(21, 1, 'final', NULL, 1, 2, NULL),
			(22, 1, 'regular', 2, 3, 1, '2026-12-15T18:00:00Z'),
			(23, 1, 'regular', 1, 3, 2, '2026-12-02T18:00:00Z');`)
	return s
}

var (
	schedNow      = time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	matchdayOne   = time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	answerByMDOne = "2026-11-24T23:00:00Z"
)

func ref(t *testing.T, s *Store, team, match int64) MatchRef {
	t.Helper()
	m, err := s.ManagerMatch(context.Background(), team, match)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestScheduleWindowAndRespondBy(t *testing.T) {
	s := scheduleLeague(t)
	m := ref(t, s, 1, 20)
	w := ScheduleWindow(m)
	if w == nil || stamp(w.From) != "2026-11-29T23:00:00Z" || stamp(w.To) != "2026-12-13T23:00:00Z" {
		t.Fatalf("window = %+v", w)
	}
	if by := RespondBy(m, matchdayOne); stamp(by) != answerByMDOne {
		t.Fatalf("respond by = %s", by)
	}
	final := ref(t, s, 1, 21)
	if ScheduleWindow(final) != nil {
		t.Fatal("a knockout match has a window")
	}
	start := time.Date(2027, 1, 20, 19, 0, 0, 0, time.UTC)
	if by := RespondBy(final, start); !by.Equal(start.Add(-ScheduleLead)) {
		t.Fatalf("knockout respond by = %s", by)
	}
}

func TestProposeDateRules(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	m := ref(t, s, 1, 20)
	for _, c := range []struct {
		name  string
		match MatchRef
		start time.Time
		now   time.Time
		want  error
	}{
		{"before the matchday", m, time.Date(2026, 11, 29, 22, 0, 0, 0, time.UTC), schedNow, ErrOutsideWindow},
		{"after the matchday", m, time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC), schedNow, ErrOutsideWindow},
		{"under five days", ref(t, s, 1, 21), schedNow.Add(4 * 24 * time.Hour), schedNow, ErrTooSoon},
		{"under a day to answer", m, matchdayOne, time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), ErrDeadlinePassed},
		{"knockout without a day to answer", ref(t, s, 1, 21), schedNow.Add(5*24*time.Hour + time.Hour), schedNow, ErrDeadlinePassed},
	} {
		if _, err := s.ProposeDate(ctx, 1, c.match, c.start, nil, c.now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	first := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
	if _, err := s.ProposeDate(ctx, 1, m, first, nil, schedNow); err != nil {
		t.Fatalf("first minute of the matchday: %v", err)
	}
	for i := 1; i < MaxPendingProposals; i++ {
		if _, err := s.ProposeDate(ctx, 1, m, first.Add(time.Duration(i)*time.Hour), nil, schedNow); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ProposeDate(ctx, 1, m, matchdayOne, nil, schedNow); !errors.Is(err, ErrTooManyProposals) {
		t.Fatalf("fourth proposal: %v", err)
	}
	if _, err := s.ProposeDate(ctx, 2, ref(t, s, 2, 20), matchdayOne, nil, schedNow); err != nil {
		t.Fatalf("the other team's: %v", err)
	}
	if !CanPropose(m, schedNow, MaxPendingProposals-1, nil) || CanPropose(m, schedNow, MaxPendingProposals, nil) ||
		CanPropose(m, time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), 0, nil) {
		t.Fatal("CanPropose")
	}

	mustExec(t, s, "UPDATE matches SET scheduled_at = '2026-11-12T18:00:00Z' WHERE id = 21")
	if _, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 21), schedNow.Add(10*24*time.Hour), nil, schedNow); !errors.Is(err, ErrMatchFixed) {
		t.Fatalf("fixed within five days: %v", err)
	}
	mustExec(t, s, "UPDATE matches SET has_result = 1 WHERE id = 20")
	if _, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), matchdayOne, nil, schedNow); !errors.Is(err, ErrMatchPlayed) {
		t.Fatalf("played: %v", err)
	}

	var by string
	var n int
	if err := s.db.QueryRow("SELECT count(*), min(respond_by) FROM schedule_proposals WHERE match_id = 20").Scan(&n, &by); err != nil || n != 4 || by != answerByMDOne {
		t.Fatalf("stored %d, respond by %s, %v", n, by, err)
	}
	var target, detail string
	if err := s.db.QueryRow("SELECT target, detail FROM audit_log WHERE action = 'schedule.propose' ORDER BY id LIMIT 1").Scan(&target, &detail); err != nil ||
		target != "Saison 2, Spieltag 1: Soot Crows – Bramble Badgers" || detail != `{"startsAt":"2026-11-29T23:00:00Z","team":"Soot Crows"}` {
		t.Fatalf("audit = %q %s %v", target, detail, err)
	}
}

func TestAnswerProposal(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	crows, bears := ref(t, s, 1, 20), ref(t, s, 2, 20)
	first, err := s.ProposeDate(ctx, 1, crows, matchdayOne, nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.ProposeDate(ctx, 1, crows, matchdayOne.Add(24*time.Hour), nil, schedNow)
	theirs, _ := s.ProposeDate(ctx, 2, bears, matchdayOne.Add(48*time.Hour), nil, schedNow)

	if err := s.AnswerProposal(ctx, 1, crows, first, true, nil, schedNow); !errors.Is(err, ErrOwnProposal) {
		t.Fatalf("own: %v", err)
	}
	if err := s.AnswerProposal(ctx, 2, bears, 999, true, nil, schedNow); !errors.Is(err, ErrNoProposal) {
		t.Fatalf("unknown: %v", err)
	}
	if err := s.AnswerProposal(ctx, 2, bears, first, true, nil, time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrDeadlinePassed) {
		t.Fatalf("too late: %v", err)
	}
	if err := s.WithdrawProposal(ctx, 2, bears, second, nil, schedNow); !errors.Is(err, ErrNotProposer) {
		t.Fatalf("withdraw theirs: %v", err)
	}
	if err := s.AnswerProposal(ctx, 1, crows, theirs, false, nil, schedNow); err != nil {
		t.Fatal(err)
	}

	v0, _ := s.DataVersion(ctx)
	if err := s.AnswerProposal(ctx, 2, bears, first, true, nil, schedNow); err != nil {
		t.Fatal(err)
	}
	if v1, _ := s.DataVersion(ctx); v1 != v0+1 {
		t.Fatalf("data_version %d -> %d", v0, v1)
	}
	var at, edited *string
	if err := s.db.QueryRow("SELECT scheduled_at, edited_at FROM matches WHERE id = 20").Scan(&at, &edited); err != nil ||
		at == nil || *at != "2026-12-03T18:00:00Z" || edited == nil {
		t.Fatalf("match = %v %v %v", at, edited, err)
	}
	statuses := map[int64]string{}
	rows, _ := s.db.Query("SELECT id, status FROM schedule_proposals")
	for rows.Next() {
		var id int64
		var st string
		rows.Scan(&id, &st)
		statuses[id] = st
	}
	rows.Close()
	if statuses[first] != "accepted" || statuses[second] != "superseded" || statuses[theirs] != "declined" {
		t.Fatalf("statuses = %v", statuses)
	}
	if err := s.AnswerProposal(ctx, 2, bears, second, true, nil, schedNow); !errors.Is(err, ErrNotPending) {
		t.Fatalf("superseded: %v", err)
	}
	if err := s.WithdrawProposal(ctx, 1, crows, second, nil, schedNow); !errors.Is(err, ErrNotPending) {
		t.Fatalf("withdraw superseded: %v", err)
	}
	var n int
	s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action IN ('schedule.accept', 'schedule.decline')").Scan(&n)
	if n != 2 {
		t.Fatalf("%d answers audited", n)
	}
}

func TestBindDueProposals(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	crows, bears := ref(t, s, 1, 20), ref(t, s, 2, 20)
	theirs, err := s.ProposeDate(ctx, 2, bears, matchdayOne.Add(time.Hour), nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	ours, _ := s.ProposeDate(ctx, 1, crows, matchdayOne, nil, schedNow.Add(time.Minute))
	ko, _ := s.ProposeDate(ctx, 1, ref(t, s, 1, 21), time.Date(2027, 1, 20, 19, 0, 0, 0, time.UTC), nil, schedNow)

	if n, err := s.BindDueProposals(ctx, time.Date(2026, 11, 24, 22, 59, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("before the deadline: %d %v", n, err)
	}
	v0, _ := s.DataVersion(ctx)
	if n, err := s.BindDueProposals(ctx, time.Date(2026, 11, 24, 23, 0, 0, 0, time.UTC)); err != nil || n != 1 {
		t.Fatalf("at the deadline: %d %v", n, err)
	}
	if v1, _ := s.DataVersion(ctx); v1 != v0+1 {
		t.Fatalf("data_version %d -> %d", v0, v1)
	}
	var status string
	var byDefault bool
	var decidedBy *int64
	s.db.QueryRow("SELECT status, by_default, decided_by FROM schedule_proposals WHERE id = ?", theirs).Scan(&status, &byDefault, &decidedBy)
	if status != "accepted" || !byDefault || decidedBy != nil {
		t.Fatalf("earliest = %s %v %v", status, byDefault, decidedBy)
	}
	s.db.QueryRow("SELECT status FROM schedule_proposals WHERE id = ?", ours).Scan(&status)
	if status != "superseded" {
		t.Fatalf("later = %s", status)
	}
	s.db.QueryRow("SELECT status FROM schedule_proposals WHERE id = ?", ko).Scan(&status)
	if status != "pending" {
		t.Fatalf("knockout, not due = %s", status)
	}
	var at string
	s.db.QueryRow("SELECT scheduled_at FROM matches WHERE id = 20").Scan(&at)
	if at != "2026-12-03T19:00:00Z" {
		t.Fatalf("scheduled_at = %s", at)
	}
	var account *int64
	var target, detail string
	if err := s.db.QueryRow("SELECT account_id, target, detail FROM audit_log WHERE action = 'schedule.default'").Scan(&account, &target, &detail); err != nil ||
		account != nil || target != "Saison 2, Spieltag 1: Soot Crows – Bramble Badgers" || detail != `{"startsAt":"2026-12-03T19:00:00Z","team":"Bramble Badgers"}` {
		t.Fatalf("audit = %v %q %s %v", account, target, detail, err)
	}
	if n, err := s.BindDueProposalsFor(ctx, 21, time.Date(2027, 1, 16, 0, 0, 0, 0, time.UTC)); err != nil || n != 1 {
		t.Fatalf("knockout at its deadline: %d %v", n, err)
	}
}

func TestBindDueProposalsSkipsPlayedMatches(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	id, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), matchdayOne, nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "UPDATE matches SET has_result = 1 WHERE id = 20")
	if n, err := s.BindDueProposals(ctx, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("bound %d %v", n, err)
	}
	var status string
	s.db.QueryRow("SELECT status FROM schedule_proposals WHERE id = ?", id).Scan(&status)
	if status != "superseded" {
		t.Fatalf("status = %s", status)
	}
}

func TestScheduleSlots(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	if _, err := s.CreateSlot(ctx, 2, schedNow.Add(-time.Hour), schedNow.Add(time.Hour), nil, nil, schedNow); !errors.Is(err, ErrSlotPast) {
		t.Fatalf("past: %v", err)
	}
	if _, err := s.CreateSlot(ctx, 2, at(1, 6), at(1, 19), nil, nil, schedNow); !errors.Is(err, ErrSlotTooLong) {
		t.Fatalf("13 h: %v", err)
	}
	inside, err := s.CreateSlot(ctx, 2, at(2, 17), at(2, 21), ptr("ab 18 Uhr"), nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSlot(ctx, 2, at(20, 17), at(20, 21), nil, nil, schedNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSlot(ctx, 1, at(5, 17), at(5, 21), nil, nil, schedNow); err != nil {
		t.Fatal(err)
	}

	d, err := s.MatchSchedule(ctx, 1, ref(t, s, 1, 20), schedNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.OpponentSlots) != 1 || d.OpponentSlots[0].ID != inside || *d.OpponentSlots[0].Note != "ab 18 Uhr" || len(d.OwnSlots) != 1 {
		t.Fatalf("slots = %+v / %+v", d.OpponentSlots, d.OwnSlots)
	}
	if len(d.Busy) != 1 || d.Busy[0].ID != 23 {
		t.Fatalf("busy = %+v", d.Busy)
	}
	if !d.CanPropose || d.RespondBy == nil || stamp(*d.RespondBy) != answerByMDOne {
		t.Fatalf("detail = %+v", d)
	}

	if err := s.DeleteSlot(ctx, 1, inside, nil); !errors.Is(err, ErrNoSlot) {
		t.Fatalf("foreign slot: %v", err)
	}
	if err := s.DeleteSlot(ctx, 2, inside, nil); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 50)
		INSERT INTO schedule_slots (team_id, starts_at, ends_at, created_at)
		SELECT 3, '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z', '2026-11-01T00:00:00Z' FROM n`)
	if _, err := s.CreateSlot(ctx, 3, at(2, 17), at(2, 21), nil, nil, schedNow); !errors.Is(err, ErrTooManySlots) {
		t.Fatalf("51st: %v", err)
	}
	var n int
	s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action IN ('schedule.slot_create', 'schedule.slot_delete')").Scan(&n)
	if n != 4 {
		t.Fatalf("%d slot changes audited", n)
	}
}

func TestTeamSchedule(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	if _, err := s.ProposeDate(ctx, 2, ref(t, s, 2, 20), matchdayOne, nil, schedNow); err != nil {
		t.Fatal(err)
	}
	list, err := s.TeamSchedule(ctx, 1, 1)
	if err != nil || len(list) != 3 {
		t.Fatalf("list = %+v %v", list, err)
	}
	byID := map[int64]TeamScheduleMatch{}
	for _, m := range list {
		byID[m.ID] = m
	}
	if m := byID[20]; m.PendingOpponent != 1 || m.PendingOwn != 0 || m.IsA != true || m.MatchdayFrom == nil {
		t.Fatalf("match 20 = %+v", m)
	}
	if m := byID[22]; m.IsA || m.ScheduledAt == nil {
		t.Fatalf("match 22 = %+v", m)
	}
}

func proposalStatus(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var status string
	if err := s.db.QueryRow("SELECT status FROM schedule_proposals WHERE id = ?", id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestAdminDateChangesSupersedeProposals(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	regular, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), matchdayOne, nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	knockout, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 21), time.Date(2027, 1, 20, 19, 0, 0, 0, time.UTC), nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 22), time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC), nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "DELETE FROM matches WHERE id = 23")

	admin := "2026-12-10T18:00:00Z"
	if err := s.UpdateScheduledMatch(ctx, 20, MatchSettings{MatchdayID: 1, TeamA: 1, TeamB: 2, ScheduledAt: &admin}, nil); err != nil {
		t.Fatal(err)
	}
	if got := proposalStatus(t, s, regular); got != "superseded" {
		t.Fatalf("after the admin set a date: %s", got)
	}
	if n, err := s.BindDueProposals(ctx, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("bound %d %v", n, err)
	}
	var at string
	s.db.QueryRow("SELECT scheduled_at FROM matches WHERE id = 20").Scan(&at)
	if at != admin {
		t.Fatalf("the admin's date became %s", at)
	}

	koAt := "2027-01-22T18:00:00Z"
	if err := s.ScheduleKnockout(ctx, 21, &koAt, nil); err != nil {
		t.Fatal(err)
	}
	if got := proposalStatus(t, s, knockout); got != "superseded" {
		t.Fatalf("after the admin set the final's date: %s", got)
	}

	if got := proposalStatus(t, s, other); got != "pending" {
		t.Fatalf("match 22's proposal = %s", got)
	}
}

func TestMatchdayChangesSupersedeProposals(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	id, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), matchdayOne, nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateMatchday(ctx, 1, MatchdaySettings{No: 1, DateFrom: "2026-11-30", DateTo: "2026-12-12"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := proposalStatus(t, s, id); got != "superseded" {
		t.Fatalf("after the matchday moved: %s", got)
	}
}

func TestAnswerAndBindRecheckTheMatchday(t *testing.T) {
	s := scheduleLeague(t)
	ctx := context.Background()
	inside, err := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), matchdayOne, nil, schedNow)
	if err != nil {
		t.Fatal(err)
	}
	early, _ := s.ProposeDate(ctx, 1, ref(t, s, 1, 20), time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC), nil, schedNow)
	// Behind the admin pages' back, so only the recheck can notice.
	mustExec(t, s, "UPDATE matchdays SET date_from = '2026-12-02', date_to = '2026-12-15' WHERE id = 1")

	if err := s.AnswerProposal(ctx, 2, ref(t, s, 2, 20), early, true, nil, schedNow); !errors.Is(err, ErrOutsideWindow) {
		t.Fatalf("accepting a date the matchday no longer has: %v", err)
	}
	// The new deadline is 27.11., after the stored 25.11.
	if n, err := s.BindDueProposals(ctx, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("bound before the new deadline: %d %v", n, err)
	}
	if got := proposalStatus(t, s, early); got != "superseded" {
		t.Fatalf("misfit proposal = %s", got)
	}
	if got := proposalStatus(t, s, inside); got != "pending" {
		t.Fatalf("fitting proposal before its new deadline = %s", got)
	}
	if err := s.AnswerProposal(ctx, 2, ref(t, s, 2, 20), inside, true, nil, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("accepting before the new deadline: %v", err)
	}
}
