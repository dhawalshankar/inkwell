package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrNoCalendarEntry = errors.New("no such calendar entry")

// CalendarSettings is a calendar entry beside the matchdays. Days are
// YYYY-MM-DD; EndsOn nil is a single day.
type CalendarSettings struct {
	Title    string
	StartsOn string
	EndsOn   *string
	Kind     string
	Location *string
	URL      *string
}

type CalendarEntry struct {
	ID int64
	CalendarSettings
}

func (s *Store) CalendarEntries(ctx context.Context) ([]CalendarEntry, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, title, starts_on, ends_on, kind, location, url FROM calendar_events ORDER BY starts_on, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CalendarEntry{}
	for rows.Next() {
		var e CalendarEntry
		if err := rows.Scan(&e.ID, &e.Title, &e.StartsOn, &e.EndsOn, &e.Kind, &e.Location, &e.URL); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func auditCalendar(c CalendarSettings) map[string]any {
	return map[string]any{"title": c.Title, "startsOn": c.StartsOn, "endsOn": dash(c.EndsOn), "kind": c.Kind,
		"location": dash(c.Location), "url": dash(c.URL)}
}

func calendarEntry(ctx context.Context, tx *sql.Tx, id int64) (CalendarSettings, error) {
	var c CalendarSettings
	err := tx.QueryRowContext(ctx, "SELECT title, starts_on, ends_on, kind, location, url FROM calendar_events WHERE id = ?", id).
		Scan(&c.Title, &c.StartsOn, &c.EndsOn, &c.Kind, &c.Location, &c.URL)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoCalendarEntry
	}
	return c, err
}

func (s *Store) CreateCalendarEntry(ctx context.Context, c CalendarSettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO calendar_events (title, starts_on, ends_on, kind, location, url, created_at)
			VALUES (?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`, c.Title, c.StartsOn, c.EndsOn, c.Kind, c.Location, c.URL)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "calendar.create", c.Title, auditCalendar(c))
	})
	return id, err
}

func (s *Store) UpdateCalendarEntry(ctx context.Context, id int64, c CalendarSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := calendarEntry(ctx, tx, id)
		if err != nil {
			return err
		}
		detail := changed(auditCalendar(old), auditCalendar(c))
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE calendar_events SET title = ?, starts_on = ?, ends_on = ?, kind = ?, location = ?, url = ? WHERE id = ?",
			c.Title, c.StartsOn, c.EndsOn, c.Kind, c.Location, c.URL, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "calendar.update", c.Title, detail)
	})
}

func (s *Store) DeleteCalendarEntry(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := calendarEntry(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM calendar_events WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "calendar.delete", old.Title, nil)
	})
}
