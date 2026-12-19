package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Guards for changing a matchday's dates, by hand or by laying out the
// calendar: a date the teams already agreed must still fit, and a dach2027
// window stays whole Monday–Sunday weeks (Ligakonzept 2027 §3).

var ErrNotWeekWindow = errors.New("a dach2027 matchday runs from a Monday to a Sunday")

// StrandedMatch is a match whose agreed date a change would put outside its
// matchday, and outside any makeup week after it.
type StrandedMatch struct {
	ID          int64
	Matchday    int
	TeamA       string
	TeamB       string
	ScheduledAt string
}

type StrandedError struct{ Matches []StrandedMatch }

func (e *StrandedError) Error() string {
	return fmt.Sprintf("%d agreed match dates would fall outside their matchday", len(e.Matches))
}

// dayFits is whether a match on day fits a matchday from–to: inside it, or
// after it in a makeup week. A matchday without dates takes any day.
func dayFits(day, from, to string, makeups [][2]string) bool {
	if from == "" || to == "" || day >= from && day <= to {
		return true
	}
	for _, w := range makeups {
		if day > to && day >= w[0] && day <= w[1] {
			return true
		}
	}
	return false
}

// strandedMatches are the matchday's matches whose agreed date fits it as it
// is (before, with the makeup weeks stored) but not as it would be (after,
// with the makeup weeks then). A date that already didn't fit, as in seasons
// imported from the original, doesn't hold a change up.
func strandedMatches(ctx context.Context, q querier, matchdayID int64, before, after MatchdaySettings, makeupsBefore, makeupsAfter [][2]string) ([]StrandedMatch, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.id, ta.name, tb.name, m.scheduled_at FROM matches m
		JOIN teams ta ON ta.id = m.team_a JOIN teams tb ON tb.id = m.team_b
		WHERE m.matchday_id = ? AND m.scheduled_at IS NOT NULL ORDER BY m.scheduled_at, m.id`, matchdayID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StrandedMatch{}
	for rows.Next() {
		sm := StrandedMatch{Matchday: after.No}
		if err := rows.Scan(&sm.ID, &sm.TeamA, &sm.TeamB, &sm.ScheduledAt); err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339, sm.ScheduledAt)
		if err != nil {
			continue
		}
		day := at.In(scheduleZone).Format(time.DateOnly)
		if dayFits(day, before.DateFrom, before.DateTo, makeupsBefore) && !dayFits(day, after.DateFrom, after.DateTo, makeupsAfter) {
			out = append(out, sm)
		}
	}
	return out, rows.Err()
}

func isDACHSeason(ctx context.Context, q querier, seasonID int64) (bool, error) {
	var format string
	err := q.QueryRowContext(ctx, "SELECT competition_format FROM seasons WHERE id = ?", seasonID).Scan(&format)
	return format == "dach2027", err
}

// checkWeekWindow refuses dates that aren't whole Monday–Sunday weeks.
func checkWeekWindow(md MatchdaySettings) error {
	if md.DateFrom == "" || md.DateTo == "" {
		return nil
	}
	from, err1 := time.Parse(time.DateOnly, md.DateFrom)
	to, err2 := time.Parse(time.DateOnly, md.DateTo)
	if err1 != nil || err2 != nil || from.Weekday() != time.Monday || to.Weekday() != time.Sunday || to.Before(from) {
		return ErrNotWeekWindow
	}
	return nil
}
