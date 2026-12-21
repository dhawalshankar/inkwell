package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/calendar"
	"inkwell/internal/store"
)

// A season's laid-out calendar (season-4.md §4, Ligakonzept 2027 §3): its
// events, and matchday windows derived from them, previewed before they are
// written. The 2027 calendar comes as a preset.

const (
	maxSeasonEvents    = 50
	maxSeasonEventName = 100
)

type seasonEventJSON struct {
	Kind     calendar.Kind `json:"kind"`
	Name     string        `json:"name"`
	DateFrom string        `json:"dateFrom"`
	DateTo   string        `json:"dateTo"`
}

type calendarRequestJSON struct {
	Start     string            `json:"start"`
	Matchdays int               `json:"matchdays"`
	BaseWeeks int               `json:"baseWeeks"`
	Events    []seasonEventJSON `json:"events"`
	// Take the calendar's set for windows not started yet, replacing sets
	// they have.
	OverrideSets bool `json:"overrideSets,omitempty"`
}

func toCalendarRequestJSON(req store.CalendarRequest) calendarRequestJSON {
	return calendarRequestJSON{Start: req.Start, Matchdays: req.Matchdays, BaseWeeks: req.BaseWeeks, Events: toSeasonEvents(req.Events)}
}

func toSeasonEvents(list []store.SeasonEvent) []seasonEventJSON {
	out := make([]seasonEventJSON, len(list))
	for i, e := range list {
		out[i] = seasonEventJSON{e.Kind, e.Name, e.DateFrom, e.DateTo}
	}
	return out
}

type adminSeasonCalendarResponse struct {
	Season            int64               `json:"season"`
	CompetitionFormat string              `json:"competitionFormat"`
	Events            []seasonEventJSON   `json:"events"`
	Matchdays         []adminMatchdayJSON `json:"matchdays"`
	// The adopted calendars to start from, by competition format.
	Presets map[string]calendarRequestJSON `json:"presets"`
}

func (a *API) adminSeasonCalendar(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSeason(r)
	if err != nil {
		return err
	}
	se, err := a.store.SeasonAdmin(r.Context(), id)
	if err != nil {
		return seasonError(err)
	}
	events, err := a.store.SeasonEvents(r.Context(), id)
	if err != nil {
		return seasonError(err)
	}
	mds, err := a.store.MatchdaysAdmin(r.Context(), id)
	if err != nil {
		return seasonError(err)
	}
	out := adminSeasonCalendarResponse{
		Season: id, CompetitionFormat: competitionName(se.CompetitionFormat), Events: toSeasonEvents(events),
		Matchdays: make([]adminMatchdayJSON, len(mds)),
		Presets:   map[string]calendarRequestJSON{"dach2027": toCalendarRequestJSON(store.CalendarRequestOf(calendar.DACH2027()))},
	}
	for i, md := range mds {
		out.Matchdays[i] = toAdminMatchday(md)
	}
	writeJSON(w, out)
	return nil
}

type windowChangeJSON struct {
	No         int                       `json:"no"`
	Action     string                    `json:"action"`
	From       *matchdayDatesJSON        `json:"from"`
	To         matchdayDatesJSON         `json:"to"`
	ReportBy   string                    `json:"reportBy"`
	Weeks      int                       `json:"weeks"`
	Extensions []store.CalendarExtension `json:"extensions"`
	Started    bool                      `json:"started"`
	Matches    int                       `json:"matches"`
	// The calendar's set when the window keeps (or, overridden, had) another.
	SuggestedSetNo *int                `json:"suggestedSetNo"`
	Stranded       []strandedMatchJSON `json:"stranded"`
}

type strandedMatchJSON struct {
	ID          int64  `json:"id"`
	Matchday    int    `json:"matchday"`
	TeamA       string `json:"teamA"`
	TeamB       string `json:"teamB"`
	ScheduledAt string `json:"scheduledAt"`
}

func toStranded(list []store.StrandedMatch) []strandedMatchJSON {
	out := make([]strandedMatchJSON, len(list))
	for i, m := range list {
		out[i] = strandedMatchJSON{m.ID, m.Matchday, m.TeamA, m.TeamB, m.ScheduledAt}
	}
	return out
}

type matchdayDatesJSON struct {
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	SetNo    *int   `json:"setNo"`
}

type calendarPlanResponse struct {
	Windows []windowChangeJSON  `json:"windows"`
	Events  []seasonEventJSON   `json:"events"`
	Kept    []adminMatchdayJSON `json:"kept"`
	Applied bool                `json:"applied"`
	// The events differ from the stored ones, even if no window does.
	EventsChanged bool `json:"eventsChanged"`
}

func (req calendarRequestJSON) store() (store.CalendarRequest, error) {
	out := store.CalendarRequest{Start: strings.TrimSpace(req.Start), Matchdays: req.Matchdays, BaseWeeks: req.BaseWeeks, Events: []store.SeasonEvent{}, OverrideSets: req.OverrideSets}
	switch {
	case !isDay(out.Start):
		return out, BadRequest("Bitte gib den Start des ersten Spieltags als Datum an.").On("start")
	case out.Matchdays < 1 || out.Matchdays > maxMatchdayNo:
		return out, BadRequest("Zwischen 1 und " + strconv.Itoa(maxMatchdayNo) + " Spieltage.").On("matchdays")
	case out.BaseWeeks < 1 || out.BaseWeeks > 8:
		return out, BadRequest("Ein Spieltagsfenster dauert 1 bis 8 Wochen.").On("baseWeeks")
	case len(req.Events) > maxSeasonEvents:
		return out, BadRequest("Höchstens " + strconv.Itoa(maxSeasonEvents) + " Termine.").On("events")
	}
	for _, e := range req.Events {
		ev := store.SeasonEvent{Kind: e.Kind, Name: strings.TrimSpace(e.Name), DateFrom: strings.TrimSpace(e.DateFrom), DateTo: strings.TrimSpace(e.DateTo)}
		switch {
		case !ev.Kind.Valid():
			return out, BadRequest("Diese Terminart gibt es nicht.").On("events")
		case ev.Name == "" || utf8.RuneCountInString(ev.Name) > maxSeasonEventName:
			return out, BadRequest("Jeder Termin braucht einen Namen (höchstens " + strconv.Itoa(maxSeasonEventName) + " Zeichen).").On("events")
		case !isDay(ev.DateFrom) || !isDay(ev.DateTo) || ev.DateTo < ev.DateFrom:
			return out, BadRequest("„" + ev.Name + "“ braucht ein Start- und ein Enddatum, das Ende nicht vor dem Start.").On("events")
		}
		out.Events = append(out.Events, ev)
	}
	return out, nil
}

func calendarError(err error) error {
	var locked *store.CalendarLockedError
	var overrun *calendar.OverrunError
	var preseason *calendar.PreseasonError
	switch {
	case errors.As(err, &preseason):
		return BadRequest(fmt.Sprintf("„%s“ gehört vor die Saison und muss vor dem ersten Spieltag enden.", preseason.Event)).On("events")
	case errors.As(err, &overrun):
		return BadRequest(fmt.Sprintf("So geht der Kalender nicht auf: „%s“ beginnt, bevor Spieltag %d endet.", overrun.Event, overrun.Matchday))
	case errors.Is(err, calendar.ErrNotMonday):
		return BadRequest("Ein Spieltag beginnt immer an einem Montag.").On("start")
	case errors.Is(err, calendar.ErrBadPlan):
		return BadRequest("So geht der Kalender nicht auf. Prüf Start, Spieltage, Fensterlänge und Termine.")
	case errors.As(err, &locked):
		return Conflict(fmt.Sprintf("Spieltag %d hat schon begonnen oder würde in die Vergangenheit rücken. Sein Start bleibt, ein beendeter Spieltag bleibt ganz.", locked.No))
	}
	return matchdayError(err)
}

func dates(md store.MatchdaySettings) matchdayDatesJSON {
	return matchdayDatesJSON{md.DateFrom, md.DateTo, md.SetNo}
}

// adminLayOutCalendar previews (dryRun) or applies a season's calendar.
func (a *API) adminLayOutCalendar(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSeason(r)
	if err != nil {
		return err
	}
	var body struct {
		calendarRequestJSON
		DryRun bool `json:"dryRun"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	req, err := body.calendarRequestJSON.store()
	if err != nil {
		return err
	}
	var plan store.CalendarPlan
	if body.DryRun {
		plan, err = a.store.PlanSeasonCalendar(r.Context(), id, req, a.now())
	} else {
		plan, err = a.store.ApplySeasonCalendar(r.Context(), id, req, a.now(), &accountFrom(r).ID)
	}
	if err != nil {
		return calendarError(err)
	}
	out := calendarPlanResponse{Windows: make([]windowChangeJSON, len(plan.Windows)), Events: toSeasonEvents(plan.Events),
		Kept: make([]adminMatchdayJSON, len(plan.Kept)), Applied: !body.DryRun, EventsChanged: plan.EventsChanged}
	for i, c := range plan.Windows {
		wc := windowChangeJSON{No: c.No, Action: c.Action, To: dates(c.To), ReportBy: c.ReportBy, Weeks: c.Weeks,
			Extensions: c.Extensions, Started: c.Started, Matches: c.Matches, SuggestedSetNo: c.SuggestedSetNo, Stranded: toStranded(c.Stranded)}
		if c.From != nil {
			d := dates(*c.From)
			wc.From = &d
		}
		out.Windows[i] = wc
	}
	for i, md := range plan.Kept {
		out.Kept[i] = toAdminMatchday(md)
	}
	writeJSON(w, out)
	return nil
}
