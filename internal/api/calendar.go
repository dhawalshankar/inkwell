package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/store"
)

const (
	// Three tables of 40 minutes plus overtime, played in parallel over two games.
	matchDuration = 2 * time.Hour
	// Two rounds of 60 minutes plus extra turns.
	duelDuration = 3 * time.Hour
)

// calendar is an iCalendar feed of every dated match, or one team's with ?team=slug.
func (a *API) calendar(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	name := "Inkwell – Spielplan"
	team := r.URL.Query().Get("team")
	if team != "" {
		teamName, err := a.store.TeamName(ctx, team)
		if err != nil {
			return err
		}
		if teamName == "" {
			return NotFound("Unbekanntes Team")
		}
		name = "Inkwell – " + teamName
	}
	list, err := a.store.Matches(ctx, nil)
	if err != nil {
		return err
	}
	var cal icsWriter
	cal.line("BEGIN:VCALENDAR")
	cal.line("VERSION:2.0")
	cal.line("PRODID:-//Inkwell//Spielplan//DE")
	cal.line("CALSCALE:GREGORIAN")
	cal.line("METHOD:PUBLISH")
	cal.line("X-WR-CALNAME:" + icsText(name))
	cal.line("X-WR-TIMEZONE:Europe/Berlin")
	stamp := time.Now().UTC().Format("20060102T150405Z")
	for _, m := range list {
		if team != "" && m.TeamA.Slug != team && m.TeamB.Slug != team {
			continue
		}
		if m.ScheduledAt == nil {
			continue
		}
		start, err := time.Parse(time.RFC3339, *m.ScheduledAt)
		if err != nil {
			continue
		}
		length := matchDuration
		if m.IsDuel {
			length = duelDuration
		}
		summary := m.TeamA.Name + " – " + m.TeamB.Name
		if m.Final() {
			score := fmt.Sprintf("%d:%d", m.GamesA, m.GamesB)
			if note := m.DecisionNote(); note != "" {
				score += ", " + note
			}
			summary += " (" + score + ")"
		}
		cal.line("BEGIN:VEVENT")
		cal.line("UID:match-" + strconv.FormatInt(m.ID, 10) + "@inkwell")
		cal.line("DTSTAMP:" + stamp)
		cal.line("DTSTART:" + start.UTC().Format("20060102T150405Z"))
		cal.line("DTEND:" + start.Add(length).UTC().Format("20060102T150405Z"))
		cal.line("SUMMARY:" + icsText(summary))
		cal.line("DESCRIPTION:" + icsText(eventDescription(m)))
		cal.line("URL:" + a.publicURL + "/match/" + strconv.FormatInt(m.ID, 10))
		cal.line("END:VEVENT")
	}
	if team == "" {
		entries, err := a.store.CalendarEntries(ctx)
		if err != nil {
			return err
		}
		for _, e := range entries {
			a.calendarEntry(&cal, stamp, e)
		}
	}
	cal.line("END:VCALENDAR")

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="inkwell.ics"`)
	w.Write([]byte(cal.String()))
	return nil
}

// calendarEntry is an all-day event; DTEND is the day after the last (RFC 5545 3.6.1).
func (a *API) calendarEntry(cal *icsWriter, stamp string, e store.CalendarEntry) {
	start, err := time.Parse(time.DateOnly, e.StartsOn)
	if err != nil {
		return
	}
	end := start
	if e.EndsOn != nil {
		if t, err := time.Parse(time.DateOnly, *e.EndsOn); err == nil {
			end = t
		}
	}
	cal.line("BEGIN:VEVENT")
	cal.line("UID:calendar-" + strconv.FormatInt(e.ID, 10) + "@inkwell")
	cal.line("DTSTAMP:" + stamp)
	cal.line("DTSTART;VALUE=DATE:" + start.Format("20060102"))
	cal.line("DTEND;VALUE=DATE:" + end.AddDate(0, 0, 1).Format("20060102"))
	cal.line("SUMMARY:" + icsText(e.Title))
	if e.Location != nil {
		cal.line("LOCATION:" + icsText(*e.Location))
	}
	if e.URL != nil {
		link := *e.URL
		if strings.HasPrefix(link, "/") {
			link = a.publicURL + link
		}
		cal.line("URL:" + link)
	}
	cal.line("END:VEVENT")
}

func eventDescription(m store.MatchSummary) string {
	where := divisionLabel(m.Division)
	if l := stageLabel(m.Stage); l != nil {
		where = *l + ", " + where
	} else if m.MatchdayNo != nil {
		where = "Spieltag " + strconv.Itoa(*m.MatchdayNo) + ", " + where
	}
	if m.StreamURL != nil {
		where += "\nStream: " + *m.StreamURL
	}
	return where
}

// icsText escapes a TEXT value (RFC 5545 3.3.11).
func icsText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

// icsWriter writes CRLF-terminated content lines, folded at 75 octets without
// splitting a UTF-8 sequence (RFC 5545 3.1).
type icsWriter struct{ strings.Builder }

func (w *icsWriter) line(s string) {
	const limit = 75
	for width := limit; len(s) > width; width = limit - 1 {
		cut := width
		for cut > 0 && s[cut]&0xC0 == 0x80 {
			cut--
		}
		w.WriteString(s[:cut])
		w.WriteString("\r\n ")
		s = s[cut:]
	}
	w.WriteString(s)
	w.WriteString("\r\n")
}
