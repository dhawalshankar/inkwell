// Package calendar lays out a season's matchday windows (Ligakonzept 2027 §3):
// windows of whole Monday–Sunday weeks, one after the other, each extended by
// every event week that falls into it. Dates are civil dates in Europe/Berlin,
// carried as time.Time at UTC midnight.
package calendar

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

type Kind string

const (
	// Extends the window it falls into by each week it touches (§3.2). Play
	// stays allowed.
	KindExtension Kind = "extension"
	// Postponed regular matches may be played here (§6).
	KindMakeup     Kind = "makeup"
	KindFinals     Kind = "finals"
	KindQualifier  Kind = "qualifier"
	KindRelegation Kind = "relegation"
)

func (k Kind) Valid() bool {
	switch k {
	case KindExtension, KindMakeup, KindFinals, KindQualifier, KindRelegation:
		return true
	}
	return false
}

type Event struct {
	Kind     Kind
	Name     string
	From, To time.Time
}

// Extension is one week a window was extended by, and why.
type Extension struct {
	Name     string
	WeekFrom time.Time
	WeekTo   time.Time
}

type Window struct {
	No       int
	From, To time.Time
	// Sunday of the first week: the teams report their date by then (§3.1).
	ReportBy   time.Time
	Weeks      int
	Extensions []Extension
}

type Plan struct {
	Start     time.Time
	Matchdays int
	BaseWeeks int
	Events    []Event
}

var (
	ErrNotMonday = errors.New("calendar: the season must start on a Monday")
	ErrBadPlan   = errors.New("calendar: invalid plan")
)

// OverrunError is a makeup week or finals event that starts before the last
// window ends, so the season no longer fits its fixed dates.
type OverrunError struct {
	Event    string
	Matchday int
}

func (e *OverrunError) Error() string {
	return fmt.Sprintf("calendar: %q starts before matchday %d ends", e.Event, e.Matchday)
}

func (e *OverrunError) Unwrap() error { return ErrBadPlan }

// PreseasonError is a qualifier or relegation event that doesn't end before
// the first window starts (§8: both are played before the season).
type PreseasonError struct{ Event string }

func (e *PreseasonError) Error() string {
	return fmt.Sprintf("calendar: %q must end before the season starts", e.Event)
}

func (e *PreseasonError) Unwrap() error { return ErrBadPlan }

func Day(s string) (time.Time, error) { return time.Parse(time.DateOnly, s) }

func mustDay(s string) time.Time {
	d, err := Day(s)
	if err != nil {
		panic(err)
	}
	return d
}

func Format(d time.Time) string { return d.Format(time.DateOnly) }

func monday(d time.Time) time.Time {
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

const week = 7

// Windows lays out the plan's matchday windows. An extension event extends
// the window by each Monday–Sunday week it touches, counted once even if two
// events share it; an extension week that lands in an added week extends the
// window again.
func (p Plan) Windows() ([]Window, error) {
	if p.Start.Weekday() != time.Monday {
		return nil, ErrNotMonday
	}
	if p.Matchdays < 1 || p.Matchdays > 99 || p.BaseWeeks < 1 || p.BaseWeeks > 8 {
		return nil, ErrBadPlan
	}
	type extWeek struct {
		monday time.Time
		names  []string
	}
	weeks := map[time.Time]*extWeek{}
	for _, e := range p.Events {
		if !e.Kind.Valid() || e.To.Before(e.From) {
			return nil, fmt.Errorf("%w: event %q", ErrBadPlan, e.Name)
		}
		if (e.Kind == KindQualifier || e.Kind == KindRelegation) && !e.To.Before(p.Start) {
			return nil, &PreseasonError{Event: e.Name}
		}
		if e.Kind != KindExtension {
			continue
		}
		for m := monday(e.From); !m.After(e.To); m = m.AddDate(0, 0, week) {
			w := weeks[m]
			if w == nil {
				w = &extWeek{monday: m}
				weeks[m] = w
			}
			if !slices.Contains(w.names, e.Name) {
				w.names = append(w.names, e.Name)
			}
		}
	}
	out := make([]Window, 0, p.Matchdays)
	start := p.Start
	for no := 1; no <= p.Matchdays; no++ {
		n := p.BaseWeeks
		for {
			end := start.AddDate(0, 0, n*week-1)
			ext := 0
			for m := range weeks {
				if !m.Before(start) && !m.After(end) {
					ext++
				}
			}
			if p.BaseWeeks+ext == n {
				break
			}
			n = p.BaseWeeks + ext
		}
		w := Window{No: no, From: start, To: start.AddDate(0, 0, n*week-1), ReportBy: start.AddDate(0, 0, week-1), Weeks: n}
		for i := range n {
			m := start.AddDate(0, 0, i*week)
			if ew := weeks[m]; ew != nil {
				for _, name := range ew.names {
					w.Extensions = append(w.Extensions, Extension{Name: name, WeekFrom: m, WeekTo: m.AddDate(0, 0, week-1)})
				}
			}
		}
		out = append(out, w)
		start = w.To.AddDate(0, 0, 1)
	}
	for _, e := range p.Events {
		if e.Kind == KindMakeup || e.Kind == KindFinals {
			if last := out[len(out)-1]; !e.From.After(last.To) {
				return nil, &OverrunError{Event: e.Name, Matchday: last.No}
			}
		}
	}
	return out, nil
}

// DACH2027 is the adopted 2027 calendar (Ligakonzept 2027 §§3, 6, 8): eleven
// three-week windows from 15 February, the four DLCs and both Easter weeks as
// extensions, the makeup week, the finals weekend and the preseason events.
func DACH2027() Plan {
	return Plan{
		Start:     mustDay("2027-02-15"),
		Matchdays: 11,
		BaseWeeks: 3,
		Events: []Event{
			{KindQualifier, "Qualifikationsturnier", mustDay("2027-02-06"), mustDay("2027-02-06")},
			{KindRelegation, "Relegation", mustDay("2027-02-07"), mustDay("2027-02-07")},
			{KindExtension, "DLC Turin", mustDay("2027-03-05"), mustDay("2027-03-07")},
			{KindExtension, "Ostern", mustDay("2027-03-22"), mustDay("2027-04-04")},
			{KindExtension, "DLC Lyon", mustDay("2027-05-07"), mustDay("2027-05-09")},
			{KindExtension, "DLC Utrecht", mustDay("2027-05-28"), mustDay("2027-05-30")},
			{KindExtension, "DLC Düsseldorf", mustDay("2027-07-23"), mustDay("2027-07-25")},
			{KindMakeup, "Nachholwoche", mustDay("2027-11-15"), mustDay("2027-11-21")},
			{KindFinals, "Finalwochenende", mustDay("2027-11-27"), mustDay("2027-11-28")},
		},
	}
}
