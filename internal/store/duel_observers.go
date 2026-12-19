package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"inkwell/internal/draft"
)

// duelRoomObservers is whom each team of r may send to watch a table at now
// (duelObservers), and the names of observers the room appointed who no
// longer qualify, so a lapsed appointment still shows who it was.
func duelRoomObservers(ctx context.Context, q querier, r *draft.DuelRoom, now time.Time) error {
	obs, _, _, err := duelObservers(ctx, q, r.Match.ID, now)
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	add := func(list []Observer, conflict bool) {
		for _, o := range list {
			ob := draft.DuelObserver{Key: o.Key, TeamID: o.TeamID, Name: o.Name, Conflict: conflict}
			for _, k := range o.Kinds {
				ob.Kinds = append(ob.Kinds, string(k))
			}
			r.Observers = append(r.Observers, ob)
			listed[o.Key] = true
		}
	}
	add(obs.A, false)
	add(obs.B, false)
	add(obs.Conflicts, true)
	for _, e := range r.Events {
		if e.Type != draft.EvObserver {
			continue
		}
		var p struct {
			Observer string `json:"observer"`
			Player   int64  `json:"player"`
		}
		if json.Unmarshal(e.Payload, &p) != nil {
			continue
		}
		key := p.Observer
		if key == "" && p.Player != 0 {
			key = playerKey(p.Player)
		}
		if key == "" || listed[key] {
			continue
		}
		listed[key] = true
		name, err := observerName(ctx, q, r.Match, key)
		if err != nil {
			return err
		}
		if r.ObserverNames == nil {
			r.ObserverNames = map[string]string{}
		}
		r.ObserverNames[key] = name
	}
	return nil
}

// observerName is a player's name, or an account's latest staff display
// name for either team, else its account name; never an email.
func observerName(ctx context.Context, q querier, m draft.Match, key string) (string, error) {
	player, account, err := ParseObserverKey(key)
	if err != nil {
		return "", nil
	}
	var name sql.NullString
	if player != nil {
		err = q.QueryRowContext(ctx, "SELECT name FROM players WHERE id = ?", *player).Scan(&name)
	} else {
		err = q.QueryRowContext(ctx, `SELECT coalesce(
			(SELECT display_name FROM team_staff WHERE account_id = ?1 AND season_id = ?2 AND team_id IN (?3, ?4)
			 ORDER BY id DESC LIMIT 1),
			(SELECT name FROM accounts WHERE id = ?1))`, *account, m.SeasonID, m.TeamA, m.TeamB).Scan(&name)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name.String, err
}
