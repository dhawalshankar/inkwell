package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkwell/internal/calendar"
	"inkwell/internal/league"
)

func formatStore(t *testing.T, setup string) *Store {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { s.Close() })
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(setup)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCompetitionFormatIsPinnedOnInsertAndChangedOnlyBeforePlay(t *testing.T) {
	s := formatStore(t, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1);
		INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (2, 'Saison 4', '2027-02-15', 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (2, 1, 1), (2, 2, 1);
		INSERT INTO matchdays (id, season_id, no) VALUES (11, 1, 1), (21, 2, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 1, 11, 1, 2), (2, 2, 21, 1, 2);
		INSERT INTO tournaments (id, season_id, slug, name, rounds_total, created_at) VALUES
			(1, 2, 'quali', 'Quali', 5, '2026-12-01T00:00:00Z'), (2, NULL, 'open', 'Open', 3, '2026-12-01T00:00:00Z')`)
	ctx := context.Background()
	for id, want := range map[int64]league.CompetitionFormat{1: league.FormatLegacy, 2: league.FormatDACH2027} {
		if f, err := s.MatchCompetitionFormat(ctx, id); err != nil || f != want {
			t.Errorf("match %d: %q %v", id, f, err)
		}
	}
	for id, want := range map[int64]league.CompetitionFormat{1: league.FormatDACH2027, 2: league.FormatLegacy} {
		if f, err := s.TournamentCompetitionFormat(ctx, id); err != nil || f != want {
			t.Errorf("tournament %d: %q %v", id, f, err)
		}
	}
	if _, err := s.MatchCompetitionFormat(ctx, 99); !errors.Is(err, ErrUnknownMatch) {
		t.Errorf("unknown match: %v", err)
	}
	if se, err := s.SeasonAdmin(ctx, 2); err != nil || se.CompetitionFormat != league.FormatDACH2027 {
		t.Fatalf("season 2 %+v %v", se, err)
	}

	if err := s.SetCompetitionFormat(ctx, 2, league.FormatLegacy, nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.MatchCompetitionFormat(ctx, 2); f != league.FormatLegacy {
		t.Errorf("unplayed match not re-pinned: %q", f)
	}
	if f, _ := s.TournamentCompetitionFormat(ctx, 1); f != league.FormatLegacy {
		t.Errorf("tournament in setup not re-pinned: %q", f)
	}
	if action, target, detail := lastAudit(t, s); action != "season.competition" || target != "Saison 4" || !strings.Contains(detail, `"to":"legacy"`) {
		t.Errorf("audit %s %s %s", action, target, detail)
	}

	if _, err := s.db.Exec("UPDATE matches SET has_result = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCompetitionFormat(ctx, 1, league.FormatDACH2027, nil); !errors.Is(err, ErrFormatPinned) {
		t.Errorf("played season: %v", err)
	}
	if _, err := s.db.Exec("UPDATE tournaments SET status = 'running' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCompetitionFormat(ctx, 2, league.FormatDACH2027, nil); !errors.Is(err, ErrFormatPinned) {
		t.Errorf("running qualifier: %v", err)
	}
	if err := s.SetCompetitionFormat(ctx, 7, league.FormatDACH2027, nil); !errors.Is(err, ErrNoSeason) {
		t.Errorf("unknown season: %v", err)
	}
	if err := s.SetCompetitionFormat(ctx, 2, "s5", nil); !errors.Is(err, league.ErrUnknownFormat) {
		t.Errorf("unknown format: %v", err)
	}

	id, err := s.CreateSeason(ctx, SeasonSettings{Name: "Saison 5", StartsOn: "2028-02-14", PlayoffDivisions: 1, DirectMoves: 2,
		StartElo: 1200, KFactor: 32, CompetitionFormat: league.FormatDACH2027}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f, err := s.SeasonCompetitionFormat(ctx, id); err != nil || f != league.FormatDACH2027 {
		t.Errorf("created season %q %v", f, err)
	}
}

const calendarSeason = `
	INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (1, 'Saison 4', '2027-02-15', 1, 'dach2027');
	INSERT INTO sets (code, lorcast_id, name, released_at) VALUES
		('10', 's10', 'Zehn', '2026-11-14'), ('11', 's11', 'Elf', '2027-02-20'), ('12', 's12', 'Zwölf', '2027-05-16'), ('P1', 'p1', 'Promo', '2027-01-01')`

func noonOn(day string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, day, scheduleZone)
	return t.Add(12 * time.Hour)
}

func TestSeasonCalendarDACH2027(t *testing.T) {
	s := formatStore(t, calendarSeason)
	ctx := context.Background()
	req := CalendarRequestOf(calendar.DACH2027())

	plan, err := s.PlanSeasonCalendar(ctx, 1, req, noonOn("2026-12-19"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := s.MatchdaysAdmin(ctx, 1); len(n) != 0 {
		t.Fatal("the preview wrote matchdays")
	}
	if len(plan.Windows) != 11 || plan.Windows[0].Action != "create" || plan.Windows[0].To.DateFrom != "2027-02-15" ||
		plan.Windows[0].To.DateTo != "2027-03-14" || plan.Windows[0].ReportBy != "2027-02-21" || plan.Windows[0].Weeks != 4 {
		t.Fatalf("plan %+v", plan.Windows[0])
	}
	sets := []string{}
	for _, w := range plan.Windows[:4] {
		sets = append(sets, fmt.Sprint(*w.To.SetNo))
	}
	// Set 11 comes out during matchday 1 and waits for matchday 2; set 12 on
	// matchday 3's last day and waits for matchday 4.
	if strings.Join(sets, ",") != "10,11,11,12" {
		t.Errorf("sets %v", sets)
	}

	if _, err := s.ApplySeasonCalendar(ctx, 1, req, noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	mds, err := s.MatchdaysAdmin(ctx, 1)
	if err != nil || len(mds) != 11 {
		t.Fatalf("%d matchdays %v", len(mds), err)
	}
	if md := mds[1]; md.DateTo != "2027-04-18" || md.ReportBy != "2027-03-21" || len(md.Extensions) != 2 ||
		md.Extensions[0] != (CalendarExtension{"Ostern", "2027-03-22", "2027-03-28"}) {
		t.Errorf("matchday 2 %+v", md)
	}
	events, err := s.SeasonEvents(ctx, 1)
	if err != nil || len(events) != 9 || events[0].Kind != calendar.KindQualifier || events[8].Kind != calendar.KindFinals {
		t.Fatalf("events %+v %v", events, err)
	}
	if action, _, detail := lastAudit(t, s); action != "season.calendar" || !strings.Contains(detail, `"created":11`) {
		t.Errorf("audit %s %s", action, detail)
	}

	reordered := req
	reordered.Events = append([]SeasonEvent{req.Events[len(req.Events)-1]}, req.Events[:len(req.Events)-1]...)
	again, err := s.ApplySeasonCalendar(ctx, 1, reordered, noonOn("2026-12-19"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range again.Windows {
		if w.Action != "same" {
			t.Errorf("matchday %d: %s on a second run", w.No, w.Action)
		}
	}
	if again.EventsChanged {
		t.Error("the same events in another order count as a change")
	}
	if action, _, _ := lastAudit(t, s); action != "season.calendar" {
		t.Fatal(action)
	}
	var audits int
	s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action = 'season.calendar'").Scan(&audits)
	if audits != 1 {
		t.Errorf("%d calendar audits after an unchanged run", audits)
	}

	// Only the makeup week moves: no window changes, the events do.
	renamed := CalendarRequestOf(calendar.DACH2027())
	for i, e := range renamed.Events {
		if e.Kind == calendar.KindFinals {
			renamed.Events[i].Name = "Finale"
		}
	}
	if plan, err = s.PlanSeasonCalendar(ctx, 1, renamed, noonOn("2026-12-19")); err != nil || !plan.EventsChanged {
		t.Errorf("renamed event: %v %v", plan.EventsChanged, err)
	}

	// A world championship confirmed for June, previewed during matchday 4,
	// would push matchday 11 into the makeup week, which leaves no slack.
	req.Events = append(req.Events, SeasonEvent{Kind: calendar.KindExtension, Name: "WM", DateFrom: "2027-06-25", DateTo: "2027-06-27"})
	if _, err := s.PlanSeasonCalendar(ctx, 1, req, noonOn("2027-05-20")); !errors.Is(err, calendar.ErrBadPlan) {
		t.Errorf("overflow into the makeup week: %v", err)
	}
	// With the makeup week and finals a week later, matchday 5 grows a week
	// and everything after it moves.
	for i, e := range req.Events {
		if e.Kind == calendar.KindMakeup || e.Kind == calendar.KindFinals {
			from, _ := calendar.Day(e.DateFrom)
			to, _ := calendar.Day(e.DateTo)
			req.Events[i].DateFrom, req.Events[i].DateTo = calendar.Format(from.AddDate(0, 0, 7)), calendar.Format(to.AddDate(0, 0, 7))
		}
	}
	plan, err = s.PlanSeasonCalendar(ctx, 1, req, noonOn("2027-05-20"))
	if err != nil {
		t.Fatal(err)
	}
	if w := plan.Windows[3]; !w.Started || w.Action != "same" {
		t.Errorf("matchday 4 %+v", w)
	}
	if w := plan.Windows[4]; w.Started || w.Action != "update" || w.To.DateTo != "2027-07-11" || w.Weeks != 4 || w.Extensions[0].Name != "WM" {
		t.Errorf("matchday 5 %+v", w)
	}
	if w := plan.Windows[10]; w.To.DateTo != "2027-11-21" {
		t.Errorf("matchday 11 %+v", w)
	}

	// A window not started yet can't be moved to a start already past.
	var locked *CalendarLockedError
	early := CalendarRequestOf(calendar.DACH2027())
	early.Start = "2027-02-08"
	if _, err := s.PlanSeasonCalendar(ctx, 1, early, noonOn("2027-02-10")); !errors.As(err, &locked) || locked.No != 1 {
		t.Errorf("moved into the past: %v", err)
	}

	// A window that ended can't change; a running one may still grow.
	moved := CalendarRequestOf(calendar.DACH2027())
	moved.Events = moved.Events[:len(moved.Events)-2]
	moved.Events = append(moved.Events, SeasonEvent{Kind: calendar.KindExtension, Name: "Extra", DateFrom: "2027-02-17", DateTo: "2027-02-17"})
	if _, err := s.PlanSeasonCalendar(ctx, 1, moved, noonOn("2027-03-20")); !errors.As(err, &locked) || locked.No != 1 {
		t.Errorf("locked: %v", err)
	}
	plan, err = s.PlanSeasonCalendar(ctx, 1, moved, noonOn("2027-02-18"))
	if err != nil {
		t.Fatal(err)
	}
	if w := plan.Windows[0]; !w.Started || w.To.DateTo != "2027-03-21" || *w.To.SetNo != 10 {
		t.Errorf("running matchday 1 %+v", w)
	}
}

func TestMakeupWeekAcceptsPostponedMatches(t *testing.T) {
	s := formatStore(t, calendarSeason+`;
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1)`)
	ctx := context.Background()
	if _, err := s.ApplySeasonCalendar(ctx, 1, CalendarRequestOf(calendar.DACH2027()), noonOn("2026-12-19"), nil); err != nil {
		t.Fatal(err)
	}
	mds, _ := s.MatchdaysAdmin(ctx, 1)
	at := func(v string) *string { return &v }
	m := MatchSettings{MatchdayID: mds[2].ID, TeamA: 1, TeamB: 2, ScheduledAt: at("2027-11-17T18:00:00Z")}
	if _, err := s.CreateScheduledMatch(ctx, 1, m, nil); err != nil {
		t.Fatalf("makeup week: %v", err)
	}
	m.MatchdayID, m.ScheduledAt = mds[3].ID, at("2027-11-24T18:00:00Z")
	_, err := s.CreateScheduledMatch(ctx, 1, m, nil)
	wantProblem(t, err, ProblemOutsideMatchday, "scheduledAt")
	m.ScheduledAt = at("2027-04-01T18:00:00Z")
	_, err = s.CreateScheduledMatch(ctx, 1, m, nil)
	wantProblem(t, err, ProblemOutsideMatchday, "scheduledAt")
}

func dachDivisions(t *testing.T, relegations string) *Store {
	t.Helper()
	var b strings.Builder
	b.WriteString(`
		INSERT INTO seasons (id, name, starts_on) VALUES (1, 'Saison 3', '2026-09-01');
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (2, 'Saison 4', '2027-02-15', 1, 'dach2027');`)
	for i := 1; i <= 26; i++ {
		fmt.Fprintf(&b, "INSERT INTO teams (id, slug, name, sort_order) VALUES (%d, 't%d', 'Team %02d', %d);\n", i, i, i, i)
		fmt.Fprintf(&b, "INSERT INTO season_teams (season_id, team_id, division) VALUES (1, %d, 1);\n", i)
		if i <= 24 {
			fmt.Fprintf(&b, "INSERT INTO season_teams (season_id, team_id, division) VALUES (2, %d, %d);\n", i, (i-1)/12+1)
		}
	}
	for no := 1; no <= 11; no++ {
		fmt.Fprintf(&b, "INSERT INTO matchdays (id, season_id, no) VALUES (%d, 2, %d);\n", 100+no, no)
	}
	b.WriteString(relegations)
	return formatStore(t, b.String())
}

const bothRelegationsPlayed = `
	INSERT INTO matches (season_id, stage, team_a, team_b, has_result) VALUES
		(1, 'div1_relegation', 10, 13, 1), (1, 'qualifier_relegation', 22, 25, 1);`

func TestDACH2027RoundRobin(t *testing.T) {
	s := dachDivisions(t, bothRelegationsPlayed)
	ctx := context.Background()
	for division := 1; division <= 2; division++ {
		plan, err := s.GenerateSchedule(ctx, 2, division, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := plan.Check
		if c == nil || !c.OK() || c.Pairs != 66 || c.WantPerMatchday != 6 || c.MinAppearances != 11 || len(c.PerMatchday) != 11 || c.RelegationPending {
			t.Fatalf("division %d check %+v", division, c)
		}
		if first := plan.Matches[0]; first.MatchdayNo != 1 || first.TeamA.Division != division {
			t.Errorf("first match %+v", first)
		}
		if _, err := s.GenerateSchedule(ctx, 2, division, false, nil); err != nil {
			t.Fatal(err)
		}
		if _, target, _ := lastAudit(t, s); !strings.HasSuffix(target, ", Liga "+strconv.Itoa(division)) {
			t.Errorf("audit target %q", target)
		}
	}
	var n, days int
	if err := s.db.QueryRow(`SELECT count(*), count(DISTINCT matchday_id) FROM matches WHERE season_id = 2`).Scan(&n, &days); err != nil || n != 132 || days != 11 {
		t.Fatalf("%d matches on %d matchdays %v", n, days, err)
	}
	var pinned int
	if err := s.db.QueryRow(`SELECT count(*) FROM matches WHERE season_id = 2 AND competition_format = 'dach2027'`).Scan(&pinned); err != nil || pinned != 132 {
		t.Errorf("%d pinned %v", pinned, err)
	}
	plan, err := s.GenerateSchedule(ctx, 2, 1, true, nil)
	if err != nil || len(plan.Matches) != 0 || plan.Skipped != 66 || !plan.Check.OK() {
		t.Errorf("second run %+v %v", plan, err)
	}
}

func TestDACH2027RoundRobinRefusals(t *testing.T) {
	ctx := context.Background()

	s := dachDivisions(t, `INSERT INTO matches (season_id, stage, team_a, team_b, has_result) VALUES (1, 'div1_relegation', 10, 13, 1);`)
	plan, err := s.GenerateSchedule(ctx, 2, 1, true, nil)
	if err != nil || !plan.Check.RelegationPending {
		t.Fatalf("preview with a relegation missing: %+v %v", plan.Check, err)
	}
	_, err = s.GenerateSchedule(ctx, 2, 1, false, nil)
	wantProblem(t, err, ProblemRelegationPending, "")

	// A transition into the season decides by its publication alone.
	s = dachDivisions(t, `INSERT INTO league_transitions (id, from_season_id, to_season_id, kind, standings) VALUES (1, 1, 2, 'expansion_2027', '{}');`)
	if plan, err = s.GenerateSchedule(ctx, 2, 1, true, nil); err != nil || !plan.Check.RelegationPending {
		t.Fatalf("unpublished transition: %+v %v", plan.Check, err)
	}
	if _, err := s.db.Exec(`UPDATE league_transitions SET qualifier_finalized_at = 'x', published_at = 'x', result = '{}'`); err != nil {
		t.Fatal(err)
	}
	if plan, err = s.GenerateSchedule(ctx, 2, 1, true, nil); err != nil || plan.Check.RelegationPending {
		t.Fatalf("published transition: %+v %v", plan.Check, err)
	}

	s = dachDivisions(t, bothRelegationsPlayed+`
		INSERT INTO matches (season_id, matchday_id, team_a, team_b) VALUES (2, 101, 1, 2), (2, 102, 1, 3);`)
	plan, err = s.GenerateSchedule(ctx, 2, 1, true, nil)
	if err != nil || plan.Check.OK() || len(plan.Unplaced) == 0 {
		t.Fatalf("matches by hand: %+v %v", plan.Check, err)
	}
	_, err = s.GenerateSchedule(ctx, 2, 1, false, nil)
	wantProblem(t, err, ProblemIncompleteRoundRobin, "")

	s = dachDivisions(t, bothRelegationsPlayed+`DELETE FROM season_teams WHERE season_id = 2 AND team_id = 12;`)
	_, err = s.GenerateSchedule(ctx, 2, 1, true, nil)
	var se *ScheduleError
	if !errors.As(err, &se) || se.Problem != ProblemTeamCount || se.Need != 12 || se.Have != 11 {
		t.Errorf("11 teams: %v", err)
	}
}
