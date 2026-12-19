package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"inkwell/internal/calendar"
)

func TestReleaseDayInBerlin(t *testing.T) {
	for _, c := range []struct{ released, day string }{
		{"2027-02-14T23:00:00Z", "2027-02-15"},
		{"2027-02-14T23:00", "2027-02-15"},
		{"2027-02-14 23:00", "2027-02-15"},
		{"2027-02-14T22:00-01:00", "2027-02-15"},
		{"2027-02-15", "2027-02-15"},
		{"2027-02-14T23:30:00Z", "2027-02-15"},
		{"2027-02-15T22:59:59Z", "2027-02-15"},
		{"2027-02-15T23:00:00Z", "2027-02-16"},
		{"2027-02-14 23:30:00", "2027-02-15"},
		{"2027-02-14T23:30:00-01:00", "2027-02-15"},
		{"2027-02-15T00:30:00+01:00", "2027-02-15"},
		{"2027-03-27T23:30:00Z", "2027-03-28"},
		{"2027-03-28T21:59:59Z", "2027-03-28"},
		{"2027-03-28T22:00:00Z", "2027-03-29"},
		{"2027-05-17T21:30:00.5Z", "2027-05-17"},
		{"2027-05-17T22:30:00Z", "2027-05-18"},
		{"2027-10-30T22:30:00Z", "2027-10-31"},
		{"2027-10-31T22:30:00Z", "2027-10-31"},
		{"2027-10-31T23:00:00Z", "2027-11-01"},
	} {
		if got, ok := releaseDay(c.released); !ok || got != c.day {
			t.Errorf("%s: %q %v, want %s", c.released, got, ok, c.day)
		}
	}
	if _, ok := releaseDay("Sommer 2027"); ok {
		t.Error("an unreadable release counts")
	}
}

const releaseSeason = `
	INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (1, 'Saison 4', '2027-02-15', 1, 'dach2027');
	INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
	INSERT INTO sets (code, lorcast_id, name, released_at) VALUES
		('10', 's10', 'Zehn', '2026-11-14'),
		('11', 's11', 'Elf', '2027-02-14T23:30:00Z'),
		('12', 's12', 'Zwölf', '2027-05-17T22:30:00Z'),
		('13', 's13', 'Dreizehn', '2027-07-04T22:30:00Z'),
		('14', 's14', 'Vierzehn', '2027-08-23'),
		('099', 'special99', 'Sonderdruck', '2027-01-01'),
		('15', 's15', 'Fünfzehn', 'bald')`

func windowSets(plan CalendarPlan, n int) string {
	sets := []string{}
	for _, w := range plan.Windows[:n] {
		if w.To.SetNo == nil {
			sets = append(sets, "-")
		} else {
			sets = append(sets, fmt.Sprint(*w.To.SetNo))
		}
	}
	return strings.Join(sets, ",")
}

func TestCalendarSetsByBerlinOpeningDay(t *testing.T) {
	s := formatStore(t, releaseSeason)
	ctx := context.Background()
	req := CalendarRequestOf(calendar.DACH2027())

	plan, err := s.PlanSeasonCalendar(ctx, 1, req, noonOn("2026-12-19"))
	if err != nil {
		t.Fatal(err)
	}
	// 11 comes out at 00:30 on matchday 1's opening day (CET), so it counts
	// for all of matchday 1. 12 comes out at 00:30 CEST the day after
	// matchday 4 opens and waits for matchday 5, though its UTC date is the
	// opening day. 13 lands at 00:30 CEST on matchday 6's opening day, and
	// the plain date of 14 is matchday 8's opening day as written.
	if got := windowSets(plan, 9); got != "11,11,11,11,12,13,13,14,14" {
		t.Fatalf("sets %s", got)
	}

	if _, err := s.ApplySeasonCalendar(ctx, 1, req, noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	mds, err := s.MatchdaysAdmin(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	postponed := scheduleOn(t, s, mds[0].ID, 1, 2, "2027-11-17T18:00:00Z")

	// A later release time defers 14 past matchday 8's opening day, but the
	// set matchday 8 was assigned stays unless the admin overrides it.
	mustExec(t, s, "UPDATE sets SET released_at = '2027-08-23T22:00:00Z' WHERE code = '14'")
	if plan, err = s.PlanSeasonCalendar(ctx, 1, req, noonOn("2026-12-19")); err != nil {
		t.Fatal(err)
	}
	if w := plan.Windows[7]; *w.To.SetNo != 14 || w.SuggestedSetNo == nil || *w.SuggestedSetNo != 13 || w.Action != "same" {
		t.Errorf("kept matchday 8 %+v", w)
	}
	override := req
	override.OverrideSets = true
	if plan, err = s.PlanSeasonCalendar(ctx, 1, override, noonOn("2026-12-19")); err != nil {
		t.Fatal(err)
	}
	if got := windowSets(plan, 9); got != "11,11,11,11,12,13,13,13,14" {
		t.Errorf("overridden sets %s", got)
	}

	// Once matchday 1 has started, its set stays even if 11 turns out to come
	// later, and so does its postponed fixture in the makeup week.
	mustExec(t, s, "UPDATE sets SET released_at = '2027-02-15T23:00:00Z' WHERE code = '11'")
	if plan, err = s.PlanSeasonCalendar(ctx, 1, override, noonOn("2027-02-20")); err != nil {
		t.Fatal(err)
	}
	if w := plan.Windows[0]; !w.Started || *w.To.SetNo != 11 || len(w.Stranded) != 0 {
		t.Errorf("started matchday 1 %+v", w)
	}
	if got := windowSets(plan, 2); got != "11,11" {
		t.Errorf("sets after a late 11 %s", got)
	}
	if _, err := s.ApplySeasonCalendar(ctx, 1, override, noonOn("2027-02-20"), nil); err != nil {
		t.Fatal(err)
	}
	match, err := s.Match(ctx, postponed)
	if err != nil || match == nil || match.Matchday == nil {
		t.Fatalf("missing postponed matchday: %v", err)
	}
	if md := match.Matchday; md.ID != mds[0].ID || md.SetNo == nil || *md.SetNo != 11 {
		t.Errorf("postponed fixture lost original set: %+v", md)
	}
}
