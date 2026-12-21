package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// The admin's matchdays (Phase 2 step 3): a season's calendar, edited one
// matchday at a time or imported as a whole list. Every change goes through
// Store.Write and is audited in the same transaction.

// MatchdaySettings is what an admin sets on a matchday. Dates are YYYY-MM-DD.
type MatchdaySettings struct {
	No       int
	DateFrom string
	DateTo   string
	SetNo    *int
}

// MatchdayAdmin is a matchday as the admin page lists it.
type MatchdayAdmin struct {
	ID int64
	MatchdaySettings
	// Imported from the original site; a later import run updates it until an
	// admin changes it.
	Imported bool
	// Matches on this matchday; one that has none can be deleted.
	Matches int
	// From a laid-out calendar (ApplySeasonCalendar): the reporting deadline
	// ("" if none) and the event weeks the window was extended by.
	ReportBy   string
	Extensions []CalendarExtension
}

// MatchdayChange is what an import does to one matchday.
type MatchdayChange struct {
	No     int
	Action string // "create", "update" or "same"
	From   *MatchdaySettings
	To     MatchdaySettings
}

var (
	ErrNoMatchday      = errors.New("no such matchday")
	ErrMatchdayNoTaken = errors.New("the season already has a matchday with this number")
	ErrMatchdayInUse   = errors.New("matchday has matches")
)

// CalendarError says why a season's matchdays don't fit together: two of them
// overlap, or their numbers run against their dates.
type CalendarError struct {
	A, B    int // matchday numbers, A < B
	Overlap bool
}

func (e *CalendarError) Error() string {
	if e.Overlap {
		return fmt.Sprintf("matchdays %d and %d overlap", e.A, e.B)
	}
	return fmt.Sprintf("matchday %d starts before matchday %d", e.B, e.A)
}

const matchdayAdminQuery = `
	SELECT md.id, md.no, coalesce(md.date_from, ''), coalesce(md.date_to, ''), md.set_no, md.source_id IS NOT NULL,
	       (SELECT count(*) FROM matches WHERE matchday_id = md.id), coalesce(md.report_by, ''), md.extended_by
	FROM matchdays md`

func scanMatchdayAdmin(row interface{ Scan(...any) error }) (MatchdayAdmin, error) {
	var md MatchdayAdmin
	var set sql.NullInt64
	var extended sql.NullString
	err := row.Scan(&md.ID, &md.No, &md.DateFrom, &md.DateTo, &set, &md.Imported, &md.Matches, &md.ReportBy, &extended)
	md.Extensions = []CalendarExtension{}
	if err == nil && extended.Valid {
		if err = json.Unmarshal([]byte(extended.String), &md.Extensions); err != nil {
			return md, fmt.Errorf("matchdays.extended_by of %d: %w", md.ID, err)
		}
	}
	if set.Valid {
		n := int(set.Int64)
		md.SetNo = &n
	}
	return md, err
}

func matchdaysAdmin(ctx context.Context, q querier, seasonID int64) ([]MatchdayAdmin, error) {
	rows, err := q.QueryContext(ctx, matchdayAdminQuery+" WHERE md.season_id = ? ORDER BY md.no", seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchdayAdmin{}
	for rows.Next() {
		md, err := scanMatchdayAdmin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, md)
	}
	return out, rows.Err()
}

// MatchdaysAdmin lists a season's matchdays by number.
func (s *Store) MatchdaysAdmin(ctx context.Context, seasonID int64) ([]MatchdayAdmin, error) {
	if _, err := seasonName(ctx, s.db, seasonID); err != nil {
		return nil, err
	}
	return matchdaysAdmin(ctx, s.db, seasonID)
}

func (s *Store) MatchdayAdmin(ctx context.Context, id int64) (MatchdayAdmin, int64, error) {
	var season int64
	err := s.db.QueryRowContext(ctx, "SELECT season_id FROM matchdays WHERE id = ?", id).Scan(&season)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchdayAdmin{}, 0, ErrNoMatchday
	}
	if err != nil {
		return MatchdayAdmin{}, 0, err
	}
	md, err := scanMatchdayAdmin(s.db.QueryRowContext(ctx, matchdayAdminQuery+" WHERE md.id = ?", id))
	return md, season, err
}

// SetNames maps the Lorcana sets with a plain number as code (the main sets)
// to their names, for the matchday form's set choice.
func (s *Store) SetNames(ctx context.Context) (map[int]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT code, name FROM sets")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var code, name string
		if err := rows.Scan(&code, &name); err != nil {
			return nil, err
		}
		if n, err := strconv.Atoi(code); err == nil && n > 0 {
			out[n] = name
		}
	}
	return out, rows.Err()
}

func seasonName(ctx context.Context, q querier, id int64) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, "SELECT name FROM seasons WHERE id = ?", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSeason
	}
	return name, err
}

// checkCalendar checks that a season's matchdays, as they would be after a
// change, don't overlap and run in the order of their numbers. Matchdays
// without dates (only imported ones can lack them) are left out.
func checkCalendar(mds []MatchdaySettings) error {
	dated := make([]MatchdaySettings, 0, len(mds))
	for _, md := range mds {
		if md.DateFrom != "" && md.DateTo != "" {
			dated = append(dated, md)
		}
	}
	slices.SortFunc(dated, func(a, b MatchdaySettings) int { return a.No - b.No })
	for i := 1; i < len(dated); i++ {
		a, b := dated[i-1], dated[i]
		switch {
		case b.DateFrom < a.DateFrom:
			return &CalendarError{A: a.No, B: b.No}
		case b.DateFrom <= a.DateTo:
			return &CalendarError{A: a.No, B: b.No, Overlap: true}
		}
	}
	return nil
}

func matchdayTarget(season string, no int) string {
	return season + ", Spieltag " + strconv.Itoa(no)
}

func auditMatchday(md MatchdaySettings) map[string]any {
	set := "–"
	if md.SetNo != nil {
		set = strconv.Itoa(*md.SetNo)
	}
	return map[string]any{"no": md.No, "dateFrom": md.DateFrom, "dateTo": md.DateTo, "setNo": set}
}

func sameMatchday(a, b MatchdaySettings) bool {
	return a.No == b.No && a.DateFrom == b.DateFrom && a.DateTo == b.DateTo &&
		(a.SetNo == nil) == (b.SetNo == nil) && (a.SetNo == nil || *a.SetNo == *b.SetNo)
}

// calendarWith is the season's calendar with id's matchday replaced by md
// (id 0 adds it), checked for clashing numbers and dates.
func calendarWith(existing []MatchdayAdmin, id int64, md MatchdaySettings) error {
	all := make([]MatchdaySettings, 0, len(existing)+1)
	for _, e := range existing {
		if e.ID == id {
			continue
		}
		if e.No == md.No {
			return ErrMatchdayNoTaken
		}
		all = append(all, e.MatchdaySettings)
	}
	return checkCalendar(append(all, md))
}

// CreateMatchday adds a matchday to a season.
func (s *Store) CreateMatchday(ctx context.Context, seasonID int64, md MatchdaySettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		existing, err := matchdaysAdmin(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if err := calendarWith(existing, 0, md); err != nil {
			return err
		}
		if dach, err := isDACHSeason(ctx, tx, seasonID); err != nil {
			return err
		} else if dach {
			if err := checkWeekWindow(md); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO matchdays (season_id, no, date_from, date_to, set_no) VALUES (?, ?, ?, ?, ?)",
			seasonID, md.No, md.DateFrom, md.DateTo, md.SetNo)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "matchday.create", matchdayTarget(season, md.No), auditMatchday(md))
	})
	return id, err
}

// UpdateMatchday replaces a matchday's number, dates and set. The audit entry
// keeps only what changed.
func (s *Store) UpdateMatchday(ctx context.Context, id int64, md MatchdaySettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var seasonID int64
		err := tx.QueryRowContext(ctx, "SELECT season_id FROM matchdays WHERE id = ?", id).Scan(&seasonID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoMatchday
		}
		if err != nil {
			return err
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		existing, err := matchdaysAdmin(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		var old MatchdaySettings
		laidOut := false
		for _, e := range existing {
			if e.ID == id {
				old, laidOut = e.MatchdaySettings, e.ReportBy != ""
			}
		}
		if err := calendarWith(existing, id, md); err != nil {
			return err
		}
		if sameMatchday(old, md) {
			return nil
		}
		if md.DateFrom != old.DateFrom || md.DateTo != old.DateTo {
			dach, err := isDACHSeason(ctx, tx, seasonID)
			if err != nil {
				return err
			}
			if dach || laidOut {
				if err := checkWeekWindow(md); err != nil {
					return err
				}
			}
			makeups, err := seasonMakeups(ctx, tx, seasonID)
			if err != nil {
				return err
			}
			stranded, err := strandedMatches(ctx, tx, id, old, md, makeups, makeups)
			if err != nil {
				return err
			}
			if len(stranded) > 0 {
				return &StrandedError{Matches: stranded}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE matchdays SET no = ?, date_from = ?, date_to = ?, set_no = ?,
			edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
			md.No, md.DateFrom, md.DateTo, md.SetNo, id); err != nil {
			return err
		}
		if md.DateFrom != old.DateFrom || md.DateTo != old.DateTo {
			if err := supersedeProposals(ctx, tx, "m.matchday_id = ?", id); err != nil {
				return err
			}
			// A laid-out window moved by hand keeps its deadline on its seventh
			// day; its extensions no longer describe it.
			if _, err := tx.ExecContext(ctx, `UPDATE matchdays SET report_by = date(date_from, '+6 days'), extended_by = NULL
				WHERE id = ? AND report_by IS NOT NULL`, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, by, "matchday.update", matchdayTarget(season, md.No), changed(auditMatchday(old), auditMatchday(md)))
	})
}

// changed is an audit detail with only the fields that differ, before and after.
func changed(before, after map[string]any) map[string]any {
	from, to := map[string]any{}, map[string]any{}
	for k, v := range after {
		if before[k] != v {
			from[k], to[k] = before[k], v
		}
	}
	return map[string]any{"from": from, "to": to}
}

// DeleteMatchday removes a matchday that has no matches yet.
func (s *Store) DeleteMatchday(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var seasonID int64
		err := tx.QueryRowContext(ctx, "SELECT season_id FROM matchdays WHERE id = ?", id).Scan(&seasonID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoMatchday
		}
		if err != nil {
			return err
		}
		md, err := scanMatchdayAdmin(tx.QueryRowContext(ctx, matchdayAdminQuery+" WHERE md.id = ?", id))
		if err != nil {
			return err
		}
		if md.Matches > 0 {
			return ErrMatchdayInUse
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM matchdays WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "matchday.delete", matchdayTarget(season, md.No), nil)
	})
}

// planImport works out what importing list into a season changes: a matchday
// whose number exists is updated, any other is created, and matchdays missing
// from the list stay as they are. A listed matchday without a set keeps the
// set it has.
func planImport(existing []MatchdayAdmin, list []MatchdaySettings) ([]MatchdayChange, error) {
	byNo := map[int]MatchdayAdmin{}
	for _, e := range existing {
		byNo[e.No] = e
	}
	after := map[int]MatchdaySettings{}
	for _, e := range existing {
		after[e.No] = e.MatchdaySettings
	}
	changes := make([]MatchdayChange, 0, len(list))
	for _, md := range list {
		c := MatchdayChange{No: md.No, Action: "create", To: md}
		if e, ok := byNo[md.No]; ok {
			from := e.MatchdaySettings
			if md.SetNo == nil {
				md.SetNo, c.To.SetNo = from.SetNo, from.SetNo
			}
			c.From, c.Action = &from, "update"
			if sameMatchday(from, md) {
				c.Action = "same"
			}
		}
		after[md.No] = md
		changes = append(changes, c)
	}
	all := make([]MatchdaySettings, 0, len(after))
	for _, md := range after {
		all = append(all, md)
	}
	return changes, checkCalendar(all)
}

// OriginalSeasonOf is the original site's number of a season the importer
// wrote (source_id "season:N"); ok is false for a season made here.
func (s *Store) OriginalSeasonOf(ctx context.Context, seasonID int64) (n int, ok bool, err error) {
	var src sql.NullString
	err = s.db.QueryRowContext(ctx, "SELECT source_id FROM seasons WHERE id = ?", seasonID).Scan(&src)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, ErrNoSeason
	}
	if err != nil || !src.Valid {
		return 0, false, err
	}
	_, scanErr := fmt.Sscanf(src.String, "season:%d", &n)
	return n, scanErr == nil, nil
}

// ImportMatchdays applies a season's calendar as the original site lists it
// for its season original (numbers unique, the caller checks). With dryRun
// nothing is written; the changes say what would happen.
//
// If the importer wrote the season from that same original season, matchdays
// created here, and listed ones without a source, get the importer's
// source_id ("matchday:N:no"), so a later import run updates them instead of
// clashing with their numbers.
func (s *Store) ImportMatchdays(ctx context.Context, seasonID int64, original int, list []MatchdaySettings, dryRun bool, by *int64) ([]MatchdayChange, error) {
	if dryRun {
		existing, err := s.MatchdaysAdmin(ctx, seasonID)
		if err != nil {
			return nil, err
		}
		return planImport(existing, list)
	}
	var changes []MatchdayChange
	err := s.Write(ctx, func(tx *sql.Tx) error {
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		var seasonSource sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT source_id FROM seasons WHERE id = ?", seasonID).Scan(&seasonSource); err != nil {
			return err
		}
		linked := seasonSource.String == fmt.Sprintf("season:%d", original)
		source := func(no int) any {
			if !linked {
				return nil
			}
			return fmt.Sprintf("matchday:%d:%d", original, no)
		}
		existing, err := matchdaysAdmin(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if changes, err = planImport(existing, list); err != nil {
			return err
		}
		created, updated := 0, 0
		for _, c := range changes {
			switch c.Action {
			case "create":
				created++
				_, err = tx.ExecContext(ctx, "INSERT INTO matchdays (season_id, no, date_from, date_to, set_no, source_id) VALUES (?, ?, ?, ?, ?, ?)",
					seasonID, c.No, c.To.DateFrom, c.To.DateTo, c.To.SetNo, source(c.No))
			case "update":
				updated++
				_, err = tx.ExecContext(ctx, "UPDATE matchdays SET date_from = ?, date_to = ?, set_no = ?, source_id = coalesce(source_id, ?) WHERE season_id = ? AND no = ?",
					c.To.DateFrom, c.To.DateTo, c.To.SetNo, source(c.No), seasonID, c.No)
				if err == nil {
					err = supersedeProposals(ctx, tx, "m.matchday_id = (SELECT id FROM matchdays WHERE season_id = ? AND no = ?)", seasonID, c.No)
				}
			}
			if err != nil {
				return err
			}
		}
		if created+updated == 0 {
			return nil
		}
		return audit(ctx, tx, by, "matchday.import", season, map[string]any{"original": original, "created": created, "updated": updated})
	})
	return changes, err
}
