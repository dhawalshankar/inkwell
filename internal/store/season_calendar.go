package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/calendar"
	"inkwell/internal/decks"
)

// A season's laid-out calendar (season-4.md §4): the dated events it is laid
// out around, and the matchday windows internal/calendar derives from them,
// previewed against the matchdays the season has before anything is written.

type SeasonEvent struct {
	ID       int64
	Kind     calendar.Kind
	Name     string
	DateFrom string
	DateTo   string
}

type CalendarExtension struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// CalendarRequest is a calendar to lay out: Matchdays windows of BaseWeeks
// weeks from Start (a Monday), extended by the events.
type CalendarRequest struct {
	Start     string
	Matchdays int
	BaseWeeks int
	Events    []SeasonEvent
	// Replace the set of a window not started yet with the one the calendar
	// picks; without it a set the matchday has stays.
	OverrideSets bool
}

// WindowChange is what laying out the calendar does to one matchday.
type WindowChange struct {
	No     int
	Action string // "create", "update" or "same"
	From   *MatchdaySettings
	To     MatchdaySettings
	// Report deadline and extensions as they will be.
	ReportBy   string
	Weeks      int
	Extensions []CalendarExtension
	// The window has started; its start can't move and, once ended, nothing
	// of it can change. Its set stays.
	Started bool
	Matches int
	// The set the calendar picks when it differs from the one the matchday
	// keeps (or, with OverrideSets, had).
	SuggestedSetNo *int
	// Matches whose agreed date the new dates would leave outside the window
	// and any makeup week after it. Applying is refused while there are any.
	Stranded []StrandedMatch
}

type CalendarPlan struct {
	Windows []WindowChange
	// By date, as they are stored.
	Events        []SeasonEvent
	EventsChanged bool
	// Matchdays numbered after the plan's last, which stay as they are.
	Kept []MatchdayAdmin
}

// CalendarLockedError refuses a layout that would move a started window's
// start or change a window that has ended.
type CalendarLockedError struct{ No int }

func (e *CalendarLockedError) Error() string {
	return fmt.Sprintf("matchday %d has started and can't move", e.No)
}

func (p CalendarPlan) stranded() []StrandedMatch {
	var out []StrandedMatch
	for _, w := range p.Windows {
		out = append(out, w.Stranded...)
	}
	return out
}

func sameSet(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func (s *Store) SeasonEvents(ctx context.Context, seasonID int64) ([]SeasonEvent, error) {
	if _, err := seasonName(ctx, s.db, seasonID); err != nil {
		return nil, err
	}
	return seasonEvents(ctx, s.db, seasonID)
}

func seasonEvents(ctx context.Context, q querier, seasonID int64) ([]SeasonEvent, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, kind, name, date_from, date_to FROM season_events WHERE season_id = ? ORDER BY date_from, date_to, id", seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SeasonEvent{}
	for rows.Next() {
		var e SeasonEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.Name, &e.DateFrom, &e.DateTo); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// seasonMakeups are the season's makeup weeks, in which its postponed regular
// matches may be dated outside their own matchday.
func seasonMakeups(ctx context.Context, q querier, seasonID int64) ([][2]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT date_from, date_to FROM season_events WHERE season_id = ? AND kind = 'makeup'", seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var r [2]string
		if err := rows.Scan(&r[0], &r[1]); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (req CalendarRequest) plan() (calendar.Plan, error) {
	start, err := calendar.Day(req.Start)
	if err != nil {
		return calendar.Plan{}, fmt.Errorf("%w: start %q", calendar.ErrBadPlan, req.Start)
	}
	p := calendar.Plan{Start: start, Matchdays: req.Matchdays, BaseWeeks: req.BaseWeeks}
	for _, e := range req.Events {
		from, err1 := calendar.Day(e.DateFrom)
		to, err2 := calendar.Day(e.DateTo)
		if err1 != nil || err2 != nil {
			return p, fmt.Errorf("%w: dates of %q", calendar.ErrBadPlan, e.Name)
		}
		p.Events = append(p.Events, calendar.Event{Kind: e.Kind, Name: e.Name, From: from, To: to})
	}
	return p, nil
}

func CalendarRequestOf(p calendar.Plan) CalendarRequest {
	req := CalendarRequest{Start: calendar.Format(p.Start), Matchdays: p.Matchdays, BaseWeeks: p.BaseWeeks, Events: []SeasonEvent{}}
	for _, e := range p.Events {
		req.Events = append(req.Events, SeasonEvent{Kind: e.Kind, Name: e.Name, DateFrom: calendar.Format(e.From), DateTo: calendar.Format(e.To)})
	}
	return req
}

// setAt is the highest-numbered main set released on or before day, the set a window
// starting that day is played with (Ligakonzept §4.1: a set released during
// a window waits for the next one; season-4.md: one released on the opening
// day counts for the whole window). Nil if no known set qualifies.
func setAt(ctx context.Context, q querier, day string) (*int, error) {
	rows, err := q.QueryContext(ctx, "SELECT code, released_at FROM sets WHERE released_at IS NOT NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var best *int
	for rows.Next() {
		var code, released string
		if err := rows.Scan(&code, &released); err != nil {
			return nil, err
		}
		on, ok := releaseDay(released)
		if !ok || on > day || !decks.MainSet(code) {
			continue
		}
		n, _ := strconv.Atoi(code) // MainSet validated the numeric code.
		if best == nil || n > *best {
			best = &n
		}
	}
	return best, rows.Err()
}

// releaseDay is the Europe/Berlin date of a set's release. A plain date is
// already that date; a timestamp without a zone is UTC, as SQLite writes them.
func releaseDay(released string) (string, bool) {
	if d, err := time.Parse(time.DateOnly, released); err == nil {
		return d.Format(time.DateOnly), true
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04Z07:00", "2006-01-02 15:04Z07:00"} {
		if t, err := time.Parse(layout, released); err == nil {
			return t.In(scheduleZone).Format(time.DateOnly), true
		}
	}
	return "", false
}

func planCalendar(ctx context.Context, q querier, seasonID int64, req CalendarRequest, today string) (CalendarPlan, error) {
	out := CalendarPlan{Windows: []WindowChange{}, Events: append([]SeasonEvent{}, req.Events...), Kept: []MatchdayAdmin{}}
	slices.SortStableFunc(out.Events, func(a, b SeasonEvent) int {
		return cmp.Or(cmp.Compare(a.DateFrom, b.DateFrom), cmp.Compare(a.DateTo, b.DateTo))
	})
	stored, err := seasonEvents(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	out.EventsChanged = !slices.EqualFunc(stored, out.Events, func(a, b SeasonEvent) bool {
		return a.Kind == b.Kind && a.Name == b.Name && a.DateFrom == b.DateFrom && a.DateTo == b.DateTo
	})
	p, err := req.plan()
	if err != nil {
		return out, err
	}
	windows, err := p.Windows()
	if err != nil {
		return out, err
	}
	existing, err := matchdaysAdmin(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	makeupsBefore, err := seasonMakeups(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	var makeupsAfter [][2]string
	for _, e := range out.Events {
		if e.Kind == calendar.KindMakeup {
			makeupsAfter = append(makeupsAfter, [2]string{e.DateFrom, e.DateTo})
		}
	}
	byNo := map[int]MatchdayAdmin{}
	all := []MatchdaySettings{}
	for _, e := range existing {
		byNo[e.No] = e
		if e.No > len(windows) {
			out.Kept = append(out.Kept, e)
			all = append(all, e.MatchdaySettings)
		}
	}
	for _, w := range windows {
		c := WindowChange{No: w.No, Action: "create", ReportBy: calendar.Format(w.ReportBy), Weeks: w.Weeks, Extensions: []CalendarExtension{}, Stranded: []StrandedMatch{}}
		for _, x := range w.Extensions {
			c.Extensions = append(c.Extensions, CalendarExtension{x.Name, calendar.Format(x.WeekFrom), calendar.Format(x.WeekTo)})
		}
		c.To = MatchdaySettings{No: w.No, DateFrom: calendar.Format(w.From), DateTo: calendar.Format(w.To)}
		e, ok := byNo[w.No]
		if ok {
			from := e.MatchdaySettings
			c.From, c.Action, c.Matches = &from, "update", e.Matches
			c.Started = from.DateFrom != "" && from.DateFrom <= today
		}
		if c.Started {
			c.To.SetNo = e.SetNo
			ended := e.DateTo != "" && e.DateTo < today
			if e.DateFrom != c.To.DateFrom || ended && e.DateTo != c.To.DateTo || !ended && c.To.DateTo < today {
				return out, &CalendarLockedError{No: w.No}
			}
		} else {
			// A window that hasn't started can't be moved to a start already past.
			if ok && c.To.DateFrom <= today {
				return out, &CalendarLockedError{No: w.No}
			}
			suggested, err := setAt(ctx, q, c.To.DateFrom)
			if err != nil {
				return out, err
			}
			c.To.SetNo = suggested
			if ok && e.SetNo != nil && !sameSet(e.SetNo, suggested) {
				if suggested != nil {
					c.SuggestedSetNo = suggested
				}
				if !req.OverrideSets || suggested == nil {
					c.To.SetNo = e.SetNo
				}
			}
		}
		// Moving a makeup week can strand a match whose window stays.
		if ok {
			if c.Stranded, err = strandedMatches(ctx, q, e.ID, e.MatchdaySettings, c.To, makeupsBefore, makeupsAfter); err != nil {
				return out, err
			}
		}
		if ok && sameMatchday(e.MatchdaySettings, c.To) && e.ReportBy == c.ReportBy && sameExtensions(e.Extensions, c.Extensions) {
			c.Action = "same"
		}
		all = append(all, c.To)
		out.Windows = append(out.Windows, c)
	}
	return out, checkCalendar(all)
}

func sameExtensions(a, b []CalendarExtension) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func today(now time.Time) string { return now.In(scheduleZone).Format(time.DateOnly) }

// PlanSeasonCalendar previews laying out the season's calendar on now: what
// each matchday becomes, nothing written.
func (s *Store) PlanSeasonCalendar(ctx context.Context, seasonID int64, req CalendarRequest, now time.Time) (CalendarPlan, error) {
	if _, err := seasonName(ctx, s.db, seasonID); err != nil {
		return CalendarPlan{}, err
	}
	return planCalendar(ctx, s.db, seasonID, req, today(now))
}

// ApplySeasonCalendar lays out the season's calendar: it replaces the
// season's events with the request's and creates or updates its first
// Matchdays matchdays as PlanSeasonCalendar previews. Pending date proposals
// of a window whose dates change are superseded.
func (s *Store) ApplySeasonCalendar(ctx context.Context, seasonID int64, req CalendarRequest, now time.Time, by *int64) (CalendarPlan, error) {
	var plan CalendarPlan
	err := s.Write(ctx, func(tx *sql.Tx) error {
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if plan, err = planCalendar(ctx, tx, seasonID, req, today(now)); err != nil {
			return err
		}
		if stranded := plan.stranded(); len(stranded) > 0 {
			return &StrandedError{Matches: stranded}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM season_events WHERE season_id = ?", seasonID); err != nil {
			return err
		}
		for _, e := range plan.Events {
			if _, err := tx.ExecContext(ctx, "INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES (?, ?, ?, ?, ?)",
				seasonID, e.Kind, e.Name, e.DateFrom, e.DateTo); err != nil {
				return err
			}
		}
		created, updated := 0, 0
		for _, c := range plan.Windows {
			ext, err := json.Marshal(c.Extensions)
			if err != nil {
				return err
			}
			switch c.Action {
			case "create":
				created++
				_, err = tx.ExecContext(ctx, `INSERT INTO matchdays (season_id, no, date_from, date_to, set_no, report_by, extended_by)
					VALUES (?, ?, ?, ?, ?, ?, ?)`, seasonID, c.No, c.To.DateFrom, c.To.DateTo, c.To.SetNo, c.ReportBy, string(ext))
			case "update":
				updated++
				_, err = tx.ExecContext(ctx, `UPDATE matchdays SET date_from = ?, date_to = ?, set_no = ?, report_by = ?, extended_by = ?,
					edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE season_id = ? AND no = ?`,
					c.To.DateFrom, c.To.DateTo, c.To.SetNo, c.ReportBy, string(ext), seasonID, c.No)
				if err == nil && (c.From.DateFrom != c.To.DateFrom || c.From.DateTo != c.To.DateTo) {
					err = supersedeProposals(ctx, tx, "m.matchday_id = (SELECT id FROM matchdays WHERE season_id = ? AND no = ?)", seasonID, c.No)
				}
			}
			if err != nil {
				return err
			}
		}
		if created+updated == 0 && !plan.EventsChanged {
			return nil
		}
		return audit(ctx, tx, by, "season.calendar", season, map[string]any{
			"start": req.Start, "matchdays": req.Matchdays, "baseWeeks": req.BaseWeeks,
			"events": len(plan.Events), "created": created, "updated": updated,
		})
	})
	return plan, err
}
