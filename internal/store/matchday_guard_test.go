package store

import (
	"context"
	"errors"
	"testing"

	"inkwell/internal/calendar"
)

const guardSeason = calendarSeason + `;
	INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B'), (3, 'c', 'C'), (4, 'd', 'D');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1), (1, 4, 1)`

func laidOutSeason(t *testing.T) (*Store, []MatchdayAdmin) {
	t.Helper()
	s := formatStore(t, guardSeason)
	ctx := context.Background()
	if _, err := s.ApplySeasonCalendar(ctx, 1, CalendarRequestOf(calendar.DACH2027()), noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	mds, err := s.MatchdaysAdmin(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s, mds
}

func scheduleOn(t *testing.T, s *Store, matchday int64, a, b int64, at string) int64 {
	t.Helper()
	id, err := s.CreateScheduledMatch(context.Background(), 1, MatchSettings{MatchdayID: matchday, TeamA: a, TeamB: b, ScheduledAt: &at}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// withoutTurin is the 2027 calendar without the DLC Turin week: matchday 1
// ends on 7 March instead of 14 March.
func withoutTurin() CalendarRequest {
	req := CalendarRequestOf(calendar.DACH2027())
	events := []SeasonEvent{}
	for _, e := range req.Events {
		if e.Name != "DLC Turin" {
			events = append(events, e)
		}
	}
	req.Events = events
	return req
}

func TestCalendarRefusesToStrandAgreedDates(t *testing.T) {
	s, mds := laidOutSeason(t)
	ctx := context.Background()
	stranded := scheduleOn(t, s, mds[0].ID, 1, 2, "2027-03-10T18:00:00Z")
	scheduleOn(t, s, mds[0].ID, 3, 4, "2027-03-01T18:00:00Z")
	// A postponed match agreed for the makeup week fits wherever its window
	// moves, as long as the makeup week comes after it.
	scheduleOn(t, s, mds[2].ID, 1, 2, "2027-11-17T18:00:00Z")

	plan, err := s.PlanSeasonCalendar(ctx, 1, withoutTurin(), noonOn("2026-12-19"))
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Windows[0].Stranded; len(got) != 1 || got[0].ID != stranded || got[0].TeamA != "A" || got[0].Matchday != 1 {
		t.Fatalf("matchday 1 stranded %+v", got)
	}
	for _, w := range plan.Windows[1:] {
		if len(w.Stranded) != 0 {
			t.Errorf("matchday %d stranded %+v", w.No, w.Stranded)
		}
	}

	var se *StrandedError
	if _, err := s.ApplySeasonCalendar(ctx, 1, withoutTurin(), noonOn("2026-12-19"), nil); !errors.As(err, &se) || len(se.Matches) != 1 {
		t.Fatalf("apply: %v", err)
	}
	if after, _ := s.MatchdaysAdmin(ctx, 1); after[0].DateTo != "2027-03-14" {
		t.Errorf("a refused layout moved matchday 1 to %s", after[0].DateTo)
	}

	// Moving the makeup week away strands the postponed match too.
	req := CalendarRequestOf(calendar.DACH2027())
	for i, e := range req.Events {
		if e.Kind == calendar.KindMakeup {
			req.Events[i].DateFrom, req.Events[i].DateTo = "2027-11-22", "2027-11-26"
		}
	}
	if plan, err = s.PlanSeasonCalendar(ctx, 1, req, noonOn("2026-12-19")); err != nil {
		t.Fatal(err)
	}
	if got := plan.Windows[2].Stranded; len(got) != 1 || got[0].Matchday != 3 {
		t.Errorf("the window stays, the makeup week moves: %+v", got)
	}

	if _, err := s.db.Exec("UPDATE matches SET scheduled_at = '2027-03-05T18:00:00Z' WHERE id = ?", stranded); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplySeasonCalendar(ctx, 1, withoutTurin(), noonOn("2026-12-19"), nil); err != nil {
		t.Fatalf("after moving the match: %v", err)
	}
}

func TestCalendarLeavesDatesThatAlreadyDidNotFit(t *testing.T) {
	s, mds := laidOutSeason(t)
	ctx := context.Background()
	// Imported from the original: a date outside its matchday long before.
	if _, err := s.db.Exec(`INSERT INTO matches (season_id, matchday_id, team_a, team_b, scheduled_at) VALUES (1, ?, 1, 2, '2027-01-10T18:00:00Z')`, mds[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplySeasonCalendar(ctx, 1, withoutTurin(), noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateMatchday(ctx, mds[0].ID, MatchdaySettings{No: 1, DateFrom: "2027-02-15", DateTo: "2027-02-28", SetNo: mds[0].SetNo}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCalendarKeepsChosenSets(t *testing.T) {
	s, mds := laidOutSeason(t)
	ctx := context.Background()
	ten := 10
	md2 := mds[1].MatchdaySettings
	md2.SetNo = &ten
	if err := s.UpdateMatchday(ctx, mds[1].ID, md2, nil); err != nil {
		t.Fatal(err)
	}

	req := CalendarRequestOf(calendar.DACH2027())
	plan, err := s.PlanSeasonCalendar(ctx, 1, req, noonOn("2026-12-19"))
	if err != nil {
		t.Fatal(err)
	}
	w := plan.Windows[1]
	if w.Action != "same" || *w.To.SetNo != 10 || w.SuggestedSetNo == nil || *w.SuggestedSetNo != 11 {
		t.Fatalf("kept set: %+v", w)
	}
	if plan.Windows[0].SuggestedSetNo != nil {
		t.Errorf("matchday 1 already has the calendar's set: %+v", plan.Windows[0])
	}

	req.OverrideSets = true
	if _, err := s.ApplySeasonCalendar(ctx, 1, req, noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.MatchdaysAdmin(ctx, 1); *after[1].SetNo != 11 {
		t.Errorf("overridden set %d", *after[1].SetNo)
	}
}

func TestCalendarKeepsLegacyMatchdaySets(t *testing.T) {
	s := formatStore(t, guardSeason+`;
		INSERT INTO matchdays (season_id, no, date_from, date_to, set_no) VALUES (1, 1, '2027-02-15', '2027-02-28', 9)`)
	ctx := context.Background()
	plan, err := s.PlanSeasonCalendar(ctx, 1, CalendarRequestOf(calendar.DACH2027()), noonOn("2026-12-19"))
	if err != nil {
		t.Fatal(err)
	}
	if w := plan.Windows[0]; w.Action != "update" || *w.To.SetNo != 9 || *w.SuggestedSetNo != 10 {
		t.Errorf("legacy matchday 1 %+v", w)
	}
}

func TestHandEditsKeepWeeksAndAgreedDates(t *testing.T) {
	s, mds := laidOutSeason(t)
	ctx := context.Background()
	scheduleOn(t, s, mds[0].ID, 1, 2, "2027-03-10T18:00:00Z")
	md := mds[0].MatchdaySettings

	md.DateTo = "2027-03-07"
	var se *StrandedError
	if err := s.UpdateMatchday(ctx, mds[0].ID, md, nil); !errors.As(err, &se) || se.Matches[0].TeamB != "B" {
		t.Fatalf("stranding edit: %v", err)
	}
	md.DateTo = "2027-03-12"
	if err := s.UpdateMatchday(ctx, mds[0].ID, md, nil); !errors.Is(err, ErrNotWeekWindow) {
		t.Errorf("ending on a Friday: %v", err)
	}
	md.DateFrom, md.DateTo = "2027-02-16", "2027-03-14"
	if err := s.UpdateMatchday(ctx, mds[0].ID, md, nil); !errors.Is(err, ErrNotWeekWindow) {
		t.Errorf("starting on a Tuesday: %v", err)
	}
	md.DateFrom, md.DateTo = "2027-02-08", "2027-03-14"
	if err := s.UpdateMatchday(ctx, mds[0].ID, md, nil); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.MatchdaysAdmin(ctx, 1); after[0].ReportBy != "2027-02-14" || len(after[0].Extensions) != 0 {
		t.Errorf("deadline after the edit %+v", after[0])
	}

	if _, err := s.CreateMatchday(ctx, 1, MatchdaySettings{No: 12, DateFrom: "2027-11-30", DateTo: "2027-12-12"}, nil); !errors.Is(err, ErrNotWeekWindow) {
		t.Errorf("new matchday on a Tuesday: %v", err)
	}
	if _, err := s.CreateMatchday(ctx, 1, MatchdaySettings{No: 12, DateFrom: "2027-11-29", DateTo: "2027-12-12"}, nil); err != nil {
		t.Error(err)
	}
}

func TestLegacyHandEditsTakeAnyDays(t *testing.T) {
	s := formatStore(t, `
		INSERT INTO seasons (id, name, starts_on) VALUES (1, 'Saison 3', '2026-09-01');
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (10, 1, 1, '2026-09-01', '2026-09-14')`)
	ctx := context.Background()
	if err := s.UpdateMatchday(ctx, 10, MatchdaySettings{No: 1, DateFrom: "2026-09-02", DateTo: "2026-09-16"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMatchday(ctx, 1, MatchdaySettings{No: 2, DateFrom: "2026-09-17", DateTo: "2026-09-30"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCalendarRefusesPreseasonEventsInTheSeason(t *testing.T) {
	s := formatStore(t, guardSeason)
	req := CalendarRequestOf(calendar.DACH2027())
	req.Events[0].DateFrom, req.Events[0].DateTo = "2027-02-20", "2027-02-20"
	var pre *calendar.PreseasonError
	if _, err := s.PlanSeasonCalendar(context.Background(), 1, req, noonOn("2026-12-19")); !errors.As(err, &pre) {
		t.Errorf("qualifier in matchday 1: %v", err)
	}
}
