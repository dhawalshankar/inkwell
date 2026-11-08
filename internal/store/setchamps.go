package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Set Champs: the stores' Set Championships with their top 8, and a ranking
// that gives each top-8 place its points (set_champs_points).

var ErrNoSetChampsEvent = errors.New("no such set champs event")

type SetChampsPlacement struct {
	Place      int
	PlayerName string
	Gamertag   *string
	Wins       *int
	Losses     *int
	Draws      *int
}

type SetChampsEventSettings struct {
	SetNumber   int
	Name        string
	StoreName   *string
	City        *string
	Country     string
	Region      *string
	EventDate   string
	PlayerCount *int
	TopCutSize  *int
	EventURL    *string
	SourceID    *string
	// By place, ascending.
	Top8 []SetChampsPlacement
}

type SetChampsEvent struct {
	ID int64
	SetChampsEventSettings
}

// SetChampsEvents lists the events of a set (0: all sets), newest first.
func (s *Store) SetChampsEvents(ctx context.Context, set int) ([]SetChampsEvent, error) {
	return setChampsEvents(ctx, s.db, "WHERE ? = 0 OR set_number = ?", set, set)
}

func (s *Store) SetChampsEvent(ctx context.Context, id int64) (SetChampsEvent, error) {
	list, err := setChampsEvents(ctx, s.db, "WHERE id = ?", id)
	if err != nil {
		return SetChampsEvent{}, err
	}
	if len(list) == 0 {
		return SetChampsEvent{}, ErrNoSetChampsEvent
	}
	return list[0], nil
}

func setChampsEvents(ctx context.Context, q querier, where string, args ...any) ([]SetChampsEvent, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, set_number, name, store_name, city, country, region, event_date, player_count,
		top_cut_size, event_url, source_id FROM set_champs_events `+where+` ORDER BY event_date DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []SetChampsEvent{}
	byID := map[int64]int{}
	for rows.Next() {
		var e SetChampsEvent
		if err := rows.Scan(&e.ID, &e.SetNumber, &e.Name, &e.StoreName, &e.City, &e.Country, &e.Region, &e.EventDate,
			&e.PlayerCount, &e.TopCutSize, &e.EventURL, &e.SourceID); err != nil {
			rows.Close()
			return nil, err
		}
		e.Top8 = []SetChampsPlacement{}
		byID[e.ID] = len(out)
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	rows, err = q.QueryContext(ctx, `SELECT event_id, place, player_name, gamertag, wins, losses, draws FROM set_champs_top8
		WHERE event_id IN (SELECT id FROM set_champs_events `+where+`) ORDER BY event_id, place`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p SetChampsPlacement
		if err := rows.Scan(&id, &p.Place, &p.PlayerName, &p.Gamertag, &p.Wins, &p.Losses, &p.Draws); err != nil {
			return nil, err
		}
		if i, ok := byID[id]; ok {
			out[i].Top8 = append(out[i].Top8, p)
		}
	}
	return out, rows.Err()
}

// SetChampsSets is every set number with an event, highest first.
func (s *Store) SetChampsSets(ctx context.Context) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT set_number FROM set_champs_events ORDER BY set_number DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SetChampsPoints is the points of places 1 to 8 (index 0 is place 1).
func (s *Store) SetChampsPoints(ctx context.Context) ([8]int, error) {
	var out [8]int
	rows, err := s.db.QueryContext(ctx, "SELECT place, points FROM set_champs_points")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var place, points int
		if err := rows.Scan(&place, &points); err != nil {
			return out, err
		}
		out[place-1] = points
	}
	return out, rows.Err()
}

func (s *Store) SaveSetChampsPoints(ctx context.Context, points [8]int, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		before, after := map[string]any{}, map[string]any{}
		for i, p := range points {
			var old int
			err := tx.QueryRowContext(ctx, "SELECT points FROM set_champs_points WHERE place = ?", i+1).Scan(&old)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			key := strconv.Itoa(i + 1)
			before[key], after[key] = old, p
			if _, err := tx.ExecContext(ctx, `INSERT INTO set_champs_points (place, points) VALUES (?, ?)
				ON CONFLICT (place) DO UPDATE SET points = excluded.points`, i+1, p); err != nil {
				return err
			}
		}
		detail := changed(before, after)
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		return audit(ctx, tx, by, "set_champs.points", "Punkte", detail)
	})
}

func setChampsTarget(e SetChampsEventSettings) string { return e.Name + " (" + e.EventDate + ")" }

func insertSetChampsEvent(ctx context.Context, tx *sql.Tx, e SetChampsEventSettings, now time.Time) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO set_champs_events (set_number, name, store_name, city, country, region, event_date,
		player_count, top_cut_size, event_url, source_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		e.SetNumber, e.Name, e.StoreName, e.City, e.Country, e.Region, e.EventDate, e.PlayerCount, e.TopCutSize, e.EventURL, e.SourceID,
		stamp(now)).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, writeTop8(ctx, tx, id, e.Top8)
}

func updateSetChampsEvent(ctx context.Context, tx *sql.Tx, id int64, e SetChampsEventSettings, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE set_champs_events SET set_number = ?, name = ?, store_name = ?, city = ?, country = ?,
		region = ?, event_date = ?, player_count = ?, top_cut_size = ?, event_url = ?, source_id = coalesce(?, source_id), updated_at = ?
		WHERE id = ?`, e.SetNumber, e.Name, e.StoreName, e.City, e.Country, e.Region, e.EventDate, e.PlayerCount, e.TopCutSize,
		e.EventURL, e.SourceID, stamp(now), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err == nil {
			err = ErrNoSetChampsEvent
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM set_champs_top8 WHERE event_id = ?", id); err != nil {
		return err
	}
	return writeTop8(ctx, tx, id, e.Top8)
}

func writeTop8(ctx context.Context, tx *sql.Tx, id int64, top8 []SetChampsPlacement) error {
	for _, p := range top8 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO set_champs_top8 (event_id, place, player_name, gamertag, wins, losses, draws)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, p.Place, p.PlayerName, p.Gamertag, p.Wins, p.Losses, p.Draws); err != nil {
			return err
		}
	}
	return nil
}

func auditSetChampsEvent(e SetChampsEventSettings) map[string]any {
	return map[string]any{"set": e.SetNumber, "name": e.Name, "date": e.EventDate, "store": deref(e.StoreName), "top8": len(e.Top8)}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func (s *Store) CreateSetChampsEvent(ctx context.Context, e SetChampsEventSettings, by *int64, now time.Time) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = insertSetChampsEvent(ctx, tx, e, now); err != nil {
			return err
		}
		return audit(ctx, tx, by, "set_champs.create", setChampsTarget(e), auditSetChampsEvent(e))
	})
	return id, err
}

func (s *Store) UpdateSetChampsEvent(ctx context.Context, id int64, e SetChampsEventSettings, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := setChampsEvents(ctx, tx, "WHERE id = ?", id)
		if err != nil {
			return err
		}
		if len(old) == 0 {
			return ErrNoSetChampsEvent
		}
		if sameSetChampsEvent(old[0].SetChampsEventSettings, e) {
			return nil
		}
		if err := updateSetChampsEvent(ctx, tx, id, e, now); err != nil {
			return err
		}
		detail := changed(auditSetChampsEvent(old[0].SetChampsEventSettings), auditSetChampsEvent(e))
		if !slices.EqualFunc(old[0].Top8, e.Top8, samePlacement) {
			detail["top8Changed"] = true
		}
		return audit(ctx, tx, by, "set_champs.update", setChampsTarget(e), detail)
	})
}

func (s *Store) DeleteSetChampsEvent(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := setChampsEvents(ctx, tx, "WHERE id = ?", id)
		if err != nil {
			return err
		}
		if len(old) == 0 {
			return ErrNoSetChampsEvent
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM set_champs_events WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "set_champs.delete", setChampsTarget(old[0].SetChampsEventSettings), nil)
	})
}

func orEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func eq[T comparable](a, b *T) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func samePlacement(a, b SetChampsPlacement) bool {
	return a.Place == b.Place && a.PlayerName == b.PlayerName && eq(a.Gamertag, b.Gamertag) && eq(a.Wins, b.Wins) &&
		eq(a.Losses, b.Losses) && eq(a.Draws, b.Draws)
}

func sameSetChampsEvent(a, b SetChampsEventSettings) bool {
	return a.SetNumber == b.SetNumber && a.Name == b.Name && eq(a.StoreName, b.StoreName) && eq(a.City, b.City) &&
		a.Country == b.Country && eq(a.Region, b.Region) && a.EventDate == b.EventDate && eq(a.PlayerCount, b.PlayerCount) &&
		eq(a.TopCutSize, b.TopCutSize) && eq(a.EventURL, b.EventURL) && (b.SourceID == nil || eq(a.SourceID, b.SourceID)) &&
		slices.EqualFunc(a.Top8, b.Top8, samePlacement)
}

// Import actions per pasted event.
const (
	ImportCreate = "create"
	ImportUpdate = "update"
	ImportSame   = "same"
)

type SetChampsImportItem struct {
	Action string
	// The existing event an update or same refers to.
	ID     *int64
	Event  SetChampsEventSettings
	Before *SetChampsEventSettings
}

var errDryRun = errors.New("dry run")

// ImportSetChampsEvents matches each event to a stored one by its source id,
// else by name, date and store, and creates or replaces it. With dryRun
// nothing is written; the items say what would happen.
func (s *Store) ImportSetChampsEvents(ctx context.Context, events []SetChampsEventSettings, dryRun bool, by *int64, now time.Time) ([]SetChampsImportItem, error) {
	var items []SetChampsImportItem
	err := s.Write(ctx, func(tx *sql.Tx) error {
		items = nil
		created, updated := 0, 0
		for _, e := range events {
			item := SetChampsImportItem{Action: ImportCreate, Event: e}
			var match []SetChampsEvent
			var err error
			if e.SourceID != nil {
				match, err = setChampsEvents(ctx, tx, "WHERE source_id = ?", *e.SourceID)
			}
			if err == nil && len(match) == 0 {
				match, err = setChampsEvents(ctx, tx, "WHERE name = ? AND event_date = ? AND coalesce(store_name, '') = ?",
					e.Name, e.EventDate, orEmpty(e.StoreName))
			}
			if err != nil {
				return err
			}
			if len(match) > 0 {
				old := match[0]
				item.ID, item.Before = &old.ID, &old.SetChampsEventSettings
				item.Action = ImportUpdate
				if sameSetChampsEvent(old.SetChampsEventSettings, e) {
					item.Action = ImportSame
				}
			}
			items = append(items, item)
			switch {
			case dryRun || item.Action == ImportSame:
			case item.Action == ImportCreate:
				if _, err := insertSetChampsEvent(ctx, tx, e, now); err != nil {
					return err
				}
				created++
			default:
				if err := updateSetChampsEvent(ctx, tx, *item.ID, e, now); err != nil {
					return err
				}
				updated++
			}
		}
		if dryRun {
			return errDryRun
		}
		if created+updated == 0 {
			return nil
		}
		return audit(ctx, tx, by, "set_champs.import", "Import", map[string]any{"created": created, "updated": updated, "unchanged": len(events) - created - updated})
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return items, err
}

type SetChampsRankRow struct {
	Key       string
	Name      string
	Gamertag  *string
	Events    int
	Top8      int
	Wins      int
	BestPlace int
	Points    int
	Rank      int
}

// SetChampsPlayerKey tells players apart across events: by gamertag where
// the event published one, else by name (events publish "First L.").
func SetChampsPlayerKey(p SetChampsPlacement) string {
	if p.Gamertag != nil && strings.TrimSpace(*p.Gamertag) != "" {
		return "tag:" + strings.ToLower(strings.Join(strings.Fields(*p.Gamertag), " "))
	}
	return "name:" + strings.ToLower(strings.Join(strings.Fields(p.PlayerName), " "))
}

// RankSetChamps adds up each player's points over the events (newest first,
// so a player shows under their latest name). Players level on points, first
// places, top-8 finishes and best place share a rank.
func RankSetChamps(events []SetChampsEvent, points [8]int) []SetChampsRankRow {
	byKey := map[string]*SetChampsRankRow{}
	var order []string
	for _, e := range events {
		for _, p := range e.Top8 {
			key := SetChampsPlayerKey(p)
			r := byKey[key]
			if r == nil {
				r = &SetChampsRankRow{Key: key, Name: p.PlayerName, Gamertag: p.Gamertag, BestPlace: p.Place}
				byKey[key] = r
				order = append(order, key)
			}
			r.Events++
			r.Top8++
			if p.Place == 1 {
				r.Wins++
			}
			r.BestPlace = min(r.BestPlace, p.Place)
			if p.Place >= 1 && p.Place <= 8 {
				r.Points += points[p.Place-1]
			}
		}
	}
	out := make([]SetChampsRankRow, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	compare := func(a, b SetChampsRankRow) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(b.Wins, a.Wins), cmp.Compare(b.Top8, a.Top8), cmp.Compare(a.BestPlace, b.BestPlace))
	}
	slices.SortStableFunc(out, func(a, b SetChampsRankRow) int {
		return cmp.Or(compare(a, b), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	for i := range out {
		if i > 0 && compare(out[i-1], out[i]) == 0 {
			out[i].Rank = out[i-1].Rank
		} else {
			out[i].Rank = i + 1
		}
	}
	return out
}
