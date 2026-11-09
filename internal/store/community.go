package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNoCommunityStore      = errors.New("no such store")
	ErrStoreInUse            = errors.New("store has events")
	ErrNoCommunityEvent      = errors.New("no such community event")
	ErrNoCommunityPlayer     = errors.New("no such community player")
	ErrCommunityNameTaken    = errors.New("another community player has this name")
	ErrCommunityPlayerErased = errors.New("community player is erased")
	ErrPlayerLinked          = errors.New("league player is linked to another community player")
	ErrDuplicateResult       = errors.New("a player appears twice in the results")
)

type CommunityStoreSettings struct {
	Name     string
	Address  *string
	City     string
	State    *string
	Lat, Lng *float64
	Website  *string
}

type CommunityStore struct {
	ID int64
	CommunityStoreSettings
}

type CommunityEventSettings struct {
	StoreID        int64
	Name           string
	StartsAt       string
	Category       string
	Format         *string
	Capacity       *int
	SignupURL      *string
	Counted        bool
	ExcludedReason *string
}

type CommunityEvent struct {
	ID int64
	CommunityEventSettings
}

type CommunityPlayer struct {
	ID         int64
	Name       string
	PlayerID   *int64
	PlayerSlug *string
	PlayerName *string
	Erased     bool
}

type CommunityResult struct {
	EventID  int64
	PlayerID int64
	Place    int
	Wins     int
	Losses   int
	Draws    int
	Points   *int
}

// MatchPoints are the result's points: as entered, else 3 per win and 1 per draw.
func (r CommunityResult) MatchPoints() int {
	if r.Points != nil {
		return *r.Points
	}
	return 3*r.Wins + r.Draws
}

// CommunityData is the whole community area: events by start, results by
// event and place, players by id.
type CommunityData struct {
	Stores  []CommunityStore
	Events  []CommunityEvent
	Players []CommunityPlayer
	Results []CommunityResult
}

// CommunitySeason is a Lorcana set's time in the shops, from its release to the next one's.
type CommunitySeason struct {
	SetNumber int
	Name      string
	StartsOn  string
}

func (s *Store) Community(ctx context.Context) (CommunityData, error) {
	var d CommunityData
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, address, city, state, lat, lng, website FROM stores ORDER BY id")
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var st CommunityStore
		if err := rows.Scan(&st.ID, &st.Name, &st.Address, &st.City, &st.State, &st.Lat, &st.Lng, &st.Website); err != nil {
			rows.Close()
			return d, err
		}
		d.Stores = append(d.Stores, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT id, store_id, name, starts_at, category, format, capacity, signup_url, counted, excluded_reason
		FROM community_events ORDER BY starts_at, id`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var e CommunityEvent
		if err := rows.Scan(&e.ID, &e.StoreID, &e.Name, &e.StartsAt, &e.Category, &e.Format, &e.Capacity, &e.SignupURL, &e.Counted, &e.ExcludedReason); err != nil {
			rows.Close()
			return d, err
		}
		d.Events = append(d.Events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT c.id, c.name, c.player_id, p.slug, p.name, c.erased_at IS NOT NULL
		FROM community_players c LEFT JOIN players p ON p.id = c.player_id ORDER BY c.id`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p CommunityPlayer
		if err := rows.Scan(&p.ID, &p.Name, &p.PlayerID, &p.PlayerSlug, &p.PlayerName, &p.Erased); err != nil {
			rows.Close()
			return d, err
		}
		d.Players = append(d.Players, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT event_id, player_id, place, wins, losses, draws, points
		FROM community_results ORDER BY event_id, place, player_id`)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var r CommunityResult
		if err := rows.Scan(&r.EventID, &r.PlayerID, &r.Place, &r.Wins, &r.Losses, &r.Draws, &r.Points); err != nil {
			return d, err
		}
		d.Results = append(d.Results, r)
	}
	return d, rows.Err()
}

// CommunitySeasons are the synced main sets with a release date, oldest first.
func (s *Store) CommunitySeasons(ctx context.Context) ([]CommunitySeason, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT CAST(code AS INTEGER), name, substr(released_at, 1, 10) FROM sets
		WHERE code GLOB '[0-9]*' AND code NOT GLOB '*[^0-9]*' AND released_at IS NOT NULL ORDER BY CAST(code AS INTEGER)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CommunitySeason{}
	for rows.Next() {
		var se CommunitySeason
		if err := rows.Scan(&se.SetNumber, &se.Name, &se.StartsOn); err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, rows.Err()
}

// CommunityNameKey is the name results are matched by: case and spacing ignored.
func CommunityNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// IsErasedName says whether a result line names an erased player, as the
// admin's results editor shows them.
func IsErasedName(name string) bool { return CommunityNameKey(name) == CommunityNameKey(ErasedName) }

func communityStoreTarget(ctx context.Context, tx *sql.Tx, id int64) (string, error) {
	var name, city string
	err := tx.QueryRowContext(ctx, "SELECT name, city FROM stores WHERE id = ?", id).Scan(&name, &city)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoCommunityStore
	}
	return name + " (" + city + ")", err
}

func floatText(f *float64) string {
	if f == nil {
		return "–"
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

func auditCommunityStore(st CommunityStoreSettings) map[string]any {
	return map[string]any{"name": st.Name, "address": dash(st.Address), "city": st.City, "state": dash(st.State),
		"lat": floatText(st.Lat), "lng": floatText(st.Lng), "website": dash(st.Website)}
}

func (s *Store) CreateCommunityStore(ctx context.Context, st CommunityStoreSettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO stores (name, address, city, state, lat, lng, website, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`,
			st.Name, st.Address, st.City, st.State, st.Lat, st.Lng, st.Website)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.store_create", st.Name+" ("+st.City+")", auditCommunityStore(st))
	})
	return id, err
}

func (s *Store) UpdateCommunityStore(ctx context.Context, id int64, st CommunityStoreSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var old CommunityStoreSettings
		err := tx.QueryRowContext(ctx, "SELECT name, address, city, state, lat, lng, website FROM stores WHERE id = ?", id).
			Scan(&old.Name, &old.Address, &old.City, &old.State, &old.Lat, &old.Lng, &old.Website)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoCommunityStore
		}
		if err != nil {
			return err
		}
		detail := changed(auditCommunityStore(old), auditCommunityStore(st))
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE stores SET name = ?, address = ?, city = ?, state = ?, lat = ?, lng = ?, website = ? WHERE id = ?",
			st.Name, st.Address, st.City, st.State, st.Lat, st.Lng, st.Website, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.store_update", st.Name+" ("+st.City+")", detail)
	})
}

func (s *Store) DeleteCommunityStore(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		target, err := communityStoreTarget(ctx, tx, id)
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM community_events WHERE store_id = ?)", id).Scan(&used); err != nil {
			return err
		}
		if used {
			return ErrStoreInUse
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM stores WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.store_delete", target, nil)
	})
}

// communityEventTarget names an event in the audit log by its name and German day.
func communityEventTarget(name, startsAt string) string {
	if t, err := time.Parse(time.RFC3339, startsAt); err == nil {
		return name + ", " + t.In(berlin).Format("02.01.2006")
	}
	return name
}

func intText(n *int) string {
	if n == nil {
		return "–"
	}
	return strconv.Itoa(*n)
}

func auditCommunityEvent(e CommunityEventSettings) map[string]any {
	return map[string]any{"store": strconv.FormatInt(e.StoreID, 10), "name": e.Name, "startsAt": e.StartsAt, "category": e.Category,
		"format": dash(e.Format), "capacity": intText(e.Capacity), "signupUrl": dash(e.SignupURL), "counted": e.Counted,
		"excludedReason": dash(e.ExcludedReason)}
}

const communityEventColumns = "store_id, name, starts_at, category, format, capacity, signup_url, counted, excluded_reason"

func scanCommunityEvent(row interface{ Scan(...any) error }) (CommunityEventSettings, error) {
	var e CommunityEventSettings
	err := row.Scan(&e.StoreID, &e.Name, &e.StartsAt, &e.Category, &e.Format, &e.Capacity, &e.SignupURL, &e.Counted, &e.ExcludedReason)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNoCommunityEvent
	}
	return e, err
}

func (s *Store) CreateCommunityEvent(ctx context.Context, e CommunityEventSettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := communityStoreTarget(ctx, tx, e.StoreID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO community_events ("+communityEventColumns+`, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`,
			e.StoreID, e.Name, e.StartsAt, e.Category, e.Format, e.Capacity, e.SignupURL, e.Counted, e.ExcludedReason)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.event_create", communityEventTarget(e.Name, e.StartsAt), auditCommunityEvent(e))
	})
	return id, err
}

func (s *Store) UpdateCommunityEvent(ctx context.Context, id int64, e CommunityEventSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := scanCommunityEvent(tx.QueryRowContext(ctx, "SELECT "+communityEventColumns+" FROM community_events WHERE id = ?", id))
		if err != nil {
			return err
		}
		if _, err := communityStoreTarget(ctx, tx, e.StoreID); err != nil {
			return err
		}
		detail := changed(auditCommunityEvent(old), auditCommunityEvent(e))
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE community_events SET store_id = ?, name = ?, starts_at = ?, category = ?, format = ?,
			capacity = ?, signup_url = ?, counted = ?, excluded_reason = ? WHERE id = ?`,
			e.StoreID, e.Name, e.StartsAt, e.Category, e.Format, e.Capacity, e.SignupURL, e.Counted, e.ExcludedReason, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.event_update", communityEventTarget(e.Name, e.StartsAt), detail)
	})
}

func (s *Store) DeleteCommunityEvent(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := scanCommunityEvent(tx.QueryRowContext(ctx, "SELECT "+communityEventColumns+" FROM community_events WHERE id = ?", id))
		if err != nil {
			return err
		}
		var results int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM community_results WHERE event_id = ?", id).Scan(&results); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM community_events WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.event_delete", communityEventTarget(old.Name, old.StartsAt), map[string]any{"results": results})
	})
}

// ResultEntry is one line of an event's results; Name finds the community
// player (a new one if nobody has it yet).
type ResultEntry struct {
	Name   string
	Place  int
	Wins   int
	Losses int
	Draws  int
	Points *int
}

// SetCommunityResults replaces an event's results. The results of erased
// players stay as they are, so the others' ratings don't change; an entry
// named ErasedName stands for them and is skipped. The audit entry has only
// their number: the names are personal data.
func (s *Store) SetCommunityResults(ctx context.Context, eventID int64, results []ResultEntry, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		ev, err := scanCommunityEvent(tx.QueryRowContext(ctx, "SELECT "+communityEventColumns+" FROM community_events WHERE id = ?", eventID))
		if err != nil {
			return err
		}
		var before, kept int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE p.erased_at IS NOT NULL)
			FROM community_results r JOIN community_players p ON p.id = r.player_id WHERE r.event_id = ?`, eventID).Scan(&before, &kept); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM community_results WHERE event_id = ?
			AND player_id NOT IN (SELECT id FROM community_players WHERE erased_at IS NOT NULL)`, eventID); err != nil {
			return err
		}
		added := 0
		seen := map[int64]bool{}
		for _, r := range results {
			if IsErasedName(r.Name) {
				continue
			}
			id, err := communityPlayerFor(ctx, tx, r.Name)
			if err != nil {
				return err
			}
			if seen[id] {
				return fmt.Errorf("%w: %s", ErrDuplicateResult, strings.Join(strings.Fields(r.Name), " "))
			}
			seen[id] = true
			if _, err := tx.ExecContext(ctx, `INSERT INTO community_results (event_id, player_id, place, wins, losses, draws, points)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, eventID, id, r.Place, r.Wins, r.Losses, r.Draws, r.Points); err != nil {
				return err
			}
			added++
		}
		return audit(ctx, tx, by, "community.results", communityEventTarget(ev.Name, ev.StartsAt),
			map[string]any{"from": before, "to": kept + added})
	})
}

func communityPlayerFor(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	name = strings.Join(strings.Fields(name), " ")
	key := CommunityNameKey(name)
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM community_players WHERE name_key = ?", key).Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO community_players (name, name_key, created_at)
		VALUES (?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`, name, key)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func communityPlayerTarget(id int64) string { return "Community-Spieler " + strconv.FormatInt(id, 10) }

// UpdateCommunityPlayer renames a community player and links them to the
// league player with playerSlug, or unlinks them (nil). A link is audited as
// an entry about the league player, so erasing them scrubs it.
func (s *Store) UpdateCommunityPlayer(ctx context.Context, id int64, name string, playerSlug *string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var oldName string
		var oldPlayer *int64
		var erased bool
		err := tx.QueryRowContext(ctx, "SELECT name, player_id, erased_at IS NOT NULL FROM community_players WHERE id = ?", id).
			Scan(&oldName, &oldPlayer, &erased)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoCommunityPlayer
		}
		if err != nil {
			return err
		}
		if erased {
			return ErrCommunityPlayerErased
		}
		var player *int64
		if playerSlug != nil {
			var pid int64
			var playerErased bool
			err := tx.QueryRowContext(ctx, "SELECT id, erased_at IS NOT NULL FROM players WHERE slug = ?", *playerSlug).Scan(&pid, &playerErased)
			if errors.Is(err, sql.ErrNoRows) || err == nil && playerErased {
				return ErrNoPlayer
			}
			if err != nil {
				return err
			}
			var other bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM community_players WHERE player_id = ? AND id <> ?)", pid, id).Scan(&other); err != nil {
				return err
			}
			if other {
				return ErrPlayerLinked
			}
			player = &pid
		}
		name = strings.Join(strings.Fields(name), " ")
		if name != oldName {
			var taken bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM community_players WHERE name_key = ? AND id <> ?)",
				CommunityNameKey(name), id).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return ErrCommunityNameTaken
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE community_players SET name = ?, name_key = ?, player_id = ? WHERE id = ?",
			name, CommunityNameKey(name), player, id); err != nil {
			return err
		}
		target := communityPlayerTarget(id)
		if name != oldName {
			if err := audit(ctx, tx, by, "community.player_rename", target, nil); err != nil {
				return err
			}
		}
		switch {
		case player != nil && (oldPlayer == nil || *oldPlayer != *player):
			if oldPlayer != nil {
				if err := auditPlayerEntry(ctx, tx, by, oldPlayer, "community.player_unlink", target, nil); err != nil {
					return err
				}
			}
			return auditPlayerEntry(ctx, tx, by, player, "community.player_link", target, map[string]any{"player": *playerSlug})
		case player == nil && oldPlayer != nil:
			return auditPlayerEntry(ctx, tx, by, oldPlayer, "community.player_unlink", target, nil)
		}
		return nil
	})
}

// eraseCommunityPlayers anonymises the community players matching where; their
// results stay, so the events' standings and the others' ratings don't change.
func eraseCommunityPlayers(ctx context.Context, tx *sql.Tx, where string, arg any) error {
	_, err := tx.ExecContext(ctx, `UPDATE community_players SET name = ?, name_key = 'geloescht-' || id, player_id = NULL,
		erased_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE `+where, ErasedName, arg)
	return err
}

func (s *Store) EraseCommunityPlayer(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var erased bool
		err := tx.QueryRowContext(ctx, "SELECT erased_at IS NOT NULL FROM community_players WHERE id = ?", id).Scan(&erased)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoCommunityPlayer
		}
		if err != nil {
			return err
		}
		if erased {
			return ErrCommunityPlayerErased
		}
		if err := eraseCommunityPlayers(ctx, tx, "id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "community.player_erase", communityPlayerTarget(id), nil)
	})
}
