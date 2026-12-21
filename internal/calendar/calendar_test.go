package calendar

import (
	"errors"
	"strings"
	"testing"
)

func TestDACH2027MatchesTheConceptTable(t *testing.T) {
	want := []struct {
		from, to, reportBy string
		weeks              int
		reasons            string
	}{
		{"2027-02-15", "2027-03-14", "2027-02-21", 4, "DLC Turin"},
		{"2027-03-15", "2027-04-18", "2027-03-21", 5, "Ostern,Ostern"},
		{"2027-04-19", "2027-05-16", "2027-04-25", 4, "DLC Lyon"},
		{"2027-05-17", "2027-06-13", "2027-05-23", 4, "DLC Utrecht"},
		{"2027-06-14", "2027-07-04", "2027-06-20", 3, ""},
		{"2027-07-05", "2027-08-01", "2027-07-11", 4, "DLC Düsseldorf"},
		{"2027-08-02", "2027-08-22", "2027-08-08", 3, ""},
		{"2027-08-23", "2027-09-12", "2027-08-29", 3, ""},
		{"2027-09-13", "2027-10-03", "2027-09-19", 3, ""},
		{"2027-10-04", "2027-10-24", "2027-10-10", 3, ""},
		{"2027-10-25", "2027-11-14", "2027-10-31", 3, ""},
	}
	got, err := DACH2027().Windows()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d windows", len(got))
	}
	extended := 0
	for i, w := range want {
		g := got[i]
		var reasons []string
		for _, e := range g.Extensions {
			reasons = append(reasons, e.Name)
			if e.WeekFrom.Weekday() != 1 || e.WeekTo.Sub(e.WeekFrom).Hours() != 6*24 {
				t.Errorf("matchday %d: extension week %v–%v", g.No, e.WeekFrom, e.WeekTo)
			}
		}
		extended += len(g.Extensions)
		if g.No != i+1 || Format(g.From) != w.from || Format(g.To) != w.to || Format(g.ReportBy) != w.reportBy ||
			g.Weeks != w.weeks || strings.Join(reasons, ",") != w.reasons {
			t.Errorf("matchday %d: %s–%s report %s, %d weeks, %v; want %+v",
				g.No, Format(g.From), Format(g.To), Format(g.ReportBy), g.Weeks, reasons, w)
		}
		if g.ReportBy.Weekday() != 0 || g.To.Weekday() != 0 {
			t.Errorf("matchday %d does not end on Sundays", g.No)
		}
	}
	if extended != 6 {
		t.Errorf("%d extension weeks, the concept has 6", extended)
	}
}

func TestEventWeeksAreCountedOnceAndExtensionsCascade(t *testing.T) {
	p := Plan{Start: mustDay("2027-01-04"), Matchdays: 2, BaseWeeks: 1, Events: []Event{
		{KindExtension, "A", mustDay("2027-01-08"), mustDay("2027-01-10")},
		{KindExtension, "B", mustDay("2027-01-09"), mustDay("2027-01-09")},
		{KindExtension, "C", mustDay("2027-01-13"), mustDay("2027-01-13")},
		{KindExtension, "D", mustDay("2027-01-20"), mustDay("2027-01-20")},
	}}
	got, err := p.Windows()
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Weeks != 4 || Format(got[0].To) != "2027-01-31" || len(got[0].Extensions) != 4 {
		t.Errorf("first window %+v", got[0])
	}
	if Format(got[1].From) != "2027-02-01" || got[1].Weeks != 1 {
		t.Errorf("second window %+v", got[1])
	}
}

func TestPlanErrors(t *testing.T) {
	if _, err := (Plan{Start: mustDay("2027-02-16"), Matchdays: 1, BaseWeeks: 3}).Windows(); !errors.Is(err, ErrNotMonday) {
		t.Errorf("tuesday: %v", err)
	}
	if _, err := (Plan{Start: mustDay("2027-02-15"), Matchdays: 0, BaseWeeks: 3}).Windows(); !errors.Is(err, ErrBadPlan) {
		t.Errorf("no matchdays: %v", err)
	}
	p := DACH2027()
	p.Matchdays = 12
	if _, err := p.Windows(); !errors.Is(err, ErrBadPlan) {
		t.Errorf("makeup week inside matchday 12: %v", err)
	}
}

func TestPreseasonEventsEndBeforeTheSeason(t *testing.T) {
	for _, kind := range []Kind{KindQualifier, KindRelegation} {
		p := DACH2027()
		p.Events = append(p.Events, Event{kind, "Spät", mustDay("2027-02-14"), mustDay("2027-02-15")})
		var pre *PreseasonError
		if _, err := p.Windows(); !errors.As(err, &pre) || pre.Event != "Spät" || !errors.Is(err, ErrBadPlan) {
			t.Errorf("%s on the first day: %v", kind, err)
		}
		p.Events[len(p.Events)-1].To = mustDay("2027-02-14")
		if _, err := p.Windows(); err != nil {
			t.Errorf("%s the day before: %v", kind, err)
		}
	}
}
