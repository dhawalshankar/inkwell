package importer

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"inkwell/internal/store"
)

// Calendar import for /admin/spieltage: one season's matchdays from the
// original's calendar, without running the whole import.

// OriginalCalendar is one season of the original's calendar.
type OriginalCalendar struct {
	// The original's season number read, and every season its calendar has.
	Season  int
	Seasons []int
	// By number. Entries split over several calendar events are merged; SetNo
	// comes from the season's stats and is nil where they don't name a set.
	Matchdays []store.MatchdaySettings
}

// FetchCalendar reads /api/public/calendar-events and the season's
// /api/public/stats (for the sets). season 0 means the newest season in the
// calendar; for a season the calendar doesn't have, Matchdays is empty.
func FetchCalendar(ctx context.Context, src Source, season int) (*OriginalCalendar, error) {
	var c Calendar
	if err := src.JSON(ctx, "/api/public/calendar-events", &c); err != nil {
		return nil, fmt.Errorf("calendar: %w", err)
	}
	out := &OriginalCalendar{Season: season}
	byNo := map[int]*store.MatchdaySettings{}
	for _, e := range c.Events {
		no, ok := e.Spieltag.Int()
		if e.Type != "matchday" || e.Season == nil || !ok || no <= 0 {
			continue
		}
		if !slices.Contains(out.Seasons, *e.Season) {
			out.Seasons = append(out.Seasons, *e.Season)
		}
	}
	slices.Sort(out.Seasons)
	if len(out.Seasons) == 0 {
		return out, nil
	}
	if season == 0 {
		out.Season = out.Seasons[len(out.Seasons)-1]
	} else if !slices.Contains(out.Seasons, season) {
		return out, nil
	}
	for _, e := range c.Events {
		no, ok := e.Spieltag.Int()
		if e.Type != "matchday" || e.Season == nil || *e.Season != out.Season || !ok || no <= 0 {
			continue
		}
		from := dateOnly(e.Date)
		to := from
		if e.EndDate != nil && *e.EndDate != "" {
			to = dateOnly(*e.EndDate)
		}
		md := byNo[no]
		if md == nil {
			md = &store.MatchdaySettings{No: no, DateFrom: from, DateTo: to}
			byNo[no] = md
		}
		md.DateFrom, md.DateTo = min(md.DateFrom, from), max(md.DateTo, to)
	}

	var stats Stats
	if err := src.JSON(ctx, fmt.Sprintf("/api/public/stats?season=%d", out.Season), &stats); err != nil {
		return nil, fmt.Errorf("stats: %w", err)
	}
	sets := slices.SortedFunc(slices.Values(stats.AvailableSets), func(a, b SetSpieltage) int { return a.SetNumber - b.SetNumber })
	for _, set := range sets {
		for _, no := range set.Spieltage {
			// The lowest set wins where a matchday is listed under two, as in Map.
			if md := byNo[no]; md != nil && md.SetNo == nil {
				n := set.SetNumber
				md.SetNo = &n
			}
		}
	}

	for _, no := range slices.Sorted(maps.Keys(byNo)) {
		out.Matchdays = append(out.Matchdays, *byNo[no])
	}
	return out, nil
}
