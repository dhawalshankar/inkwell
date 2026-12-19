package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"inkwell/internal/roster"
)

// Nonplaying observers of Season 4 duels (season-4.md §3): one per side and
// table, from the team's roster members, managers, roster deputies and the
// off-roster staff it designates (team_staff). Observing grants no playing,
// lineup or confirmation right: dachActor never reads team_staff, and an
// observer who isn't a roster player can't be named in a lineup.

var (
	ErrNoStaff        = errors.New("no such staff designation")
	ErrStaffName      = errors.New("staff name must be 1–60 printable characters")
	ErrStaffRole      = errors.New("staff role is neither staff nor deputy")
	ErrStaffRedundant = errors.New("account already serves the team as manager or deputy")
	// The person serves another team this season, so they could watch both
	// sides of a duel.
	ErrStakeholderConflict = errors.New("person serves another team this season")
	ErrObserverKey         = errors.New("malformed observer key")
	ErrObserverUnknown     = errors.New("not an observer of the team for this match")
	ErrObserverConflict    = errors.New("observer serves both teams of the match")
)

type StaffRole string

const (
	StaffRoleStaff  StaffRole = "staff"
	StaffRoleDeputy StaffRole = "deputy"
)

type TeamStaff struct {
	ID, TeamID, AccountID int64
	Role                  StaffRole
	Name                  string
	DesignatedAt          string
	DesignatedBy          *int64
}

const staffNameMax = 60

// cleanDisplayName collapses runs of whitespace and refuses control and
// format characters, which could hide or reorder text in rooms and
// overlays; "" when the name is unusable.
func cleanDisplayName(name string) string {
	if !utf8.ValidString(name) {
		return ""
	}
	for _, r := range name {
		if !unicode.IsSpace(r) && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return ""
		}
	}
	return strings.Join(strings.Fields(name), " ")
}

func normalizeStaffName(name string) (string, error) {
	clean := cleanDisplayName(name)
	if clean == "" || utf8.RuneCountInString(clean) > staffNameMax {
		return "", ErrStaffName
	}
	return clean, nil
}

// stakeholderTeams lists the teams of the season that the account serves
// at now as manager, active roster deputy, staff or, once player_accounts
// exists, as the verified account of a roster player.
func stakeholderTeams(ctx context.Context, q querier, seasonID, accountID int64, now time.Time) (map[int64]bool, error) {
	linked := ""
	if ok, err := stakeholderTable(ctx, q, "player_accounts"); err != nil {
		return nil, err
	} else if ok {
		linked = `
		UNION
		SELECT m.team_id FROM player_accounts pa
		JOIN roster_memberships m ON m.season_id = ?1 AND m.player_id = pa.player_id
		WHERE pa.account_id = ?2 AND pa.revoked_at IS NULL
		  AND m.joined_at <= ?3 AND (m.left_at IS NULL OR m.left_at > ?3)`
	}
	rows, err := q.QueryContext(ctx, `
		SELECT tm.team_id FROM team_managers tm
		JOIN account_roles r ON r.account_id = tm.account_id AND r.role = 'manager'
		JOIN season_teams st ON st.team_id = tm.team_id AND st.season_id = ?1
		WHERE tm.account_id = ?2
		UNION
		SELECT d.team_id FROM team_deputies d
		JOIN roster_memberships m ON m.season_id = d.season_id AND m.team_id = d.team_id AND m.player_id = d.player_id
		WHERE d.season_id = ?1 AND d.account_id = ?2 AND d.revoked_at IS NULL
		  AND m.joined_at <= ?3 AND (m.left_at IS NULL OR m.left_at > ?3)
		UNION
		SELECT team_id FROM team_staff WHERE season_id = ?1 AND account_id = ?2 AND revoked_at IS NULL`+linked,
		seasonID, accountID, stamp(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var team int64
		if err := rows.Scan(&team); err != nil {
			return nil, err
		}
		out[team] = true
	}
	return out, rows.Err()
}

// DesignateStaff names the account an off-roster observer of the team,
// replacing its earlier designation there. The manager (or an admin)
// designates, as for deputies; by nil is the system.
func (s *Store) DesignateStaff(ctx context.Context, seasonID, teamID, accountID int64, role StaffRole, name string, by *int64, now time.Time) (int64, error) {
	if role != StaffRoleStaff && role != StaffRoleDeputy {
		return 0, ErrStaffRole
	}
	clean, err := normalizeStaffName(name)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if err := dachSeason(ctx, tx, seasonID); err != nil {
			return err
		}
		if err := dachRosterReady(ctx, tx); err != nil {
			return err
		}
		team, err := dachTeamEntry(ctx, tx, seasonID, teamID)
		if err != nil {
			return err
		}
		if err := authorizeDACH(ctx, tx, by, seasonID, teamID, now, roster.Actor.CanAppointDeputies); err != nil {
			return err
		}
		var disabled bool
		err = tx.QueryRowContext(ctx, "SELECT disabled_at IS NOT NULL FROM accounts WHERE id = ?", accountID).Scan(&disabled)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoAccount
		}
		if err != nil {
			return err
		}
		if disabled {
			return ErrAccountDisabled
		}
		serves, err := stakeholderTeams(ctx, tx, seasonID, accountID, now)
		if err != nil {
			return err
		}
		for t := range serves {
			if t != teamID {
				return ErrStakeholderConflict
			}
		}
		var staff bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM team_staff
			WHERE season_id = ? AND team_id = ? AND account_id = ? AND revoked_at IS NULL)`,
			seasonID, teamID, accountID).Scan(&staff); err != nil {
			return err
		}
		if serves[teamID] && !staff {
			return ErrStaffRedundant
		}
		if _, err := tx.ExecContext(ctx, `UPDATE team_staff SET revoked_at = ?, revoked_by = ?
			WHERE season_id = ? AND team_id = ? AND account_id = ? AND revoked_at IS NULL`,
			stamp(now), by, seasonID, teamID, accountID); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO team_staff (season_id, team_id, account_id, role, display_name, designated_at, designated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, seasonID, teamID, accountID, string(role), clean, stamp(now), by)
		if err != nil {
			return err
		}
		if id, err = r.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "staff.designate", team.name, map[string]any{"account": accountID, "role": role, "name": clean})
	})
	return id, err
}

func (s *Store) RevokeStaff(ctx context.Context, seasonID, teamID, accountID int64, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := dachSeason(ctx, tx, seasonID); err != nil {
			return err
		}
		team, err := dachTeamEntry(ctx, tx, seasonID, teamID)
		if err != nil {
			return err
		}
		if err := authorizeDACH(ctx, tx, by, seasonID, teamID, now, roster.Actor.CanAppointDeputies); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, `UPDATE team_staff SET revoked_at = ?, revoked_by = ?
			WHERE season_id = ? AND team_id = ? AND account_id = ? AND revoked_at IS NULL`,
			stamp(now), by, seasonID, teamID, accountID)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNoStaff
		}
		return audit(ctx, tx, by, "staff.revoke", team.name, map[string]any{"account": accountID})
	})
}

// TeamStaff lists the team's standing designations of enabled accounts.
func (s *Store) TeamStaff(ctx context.Context, seasonID, teamID int64) ([]TeamStaff, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT st.id, st.team_id, st.account_id, st.role, st.display_name, st.designated_at, st.designated_by
		FROM team_staff st JOIN accounts a ON a.id = st.account_id
		WHERE st.season_id = ? AND st.team_id = ? AND st.revoked_at IS NULL AND a.disabled_at IS NULL
		ORDER BY st.designated_at, st.id`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamStaff{}
	for rows.Next() {
		var st TeamStaff
		if err := rows.Scan(&st.ID, &st.TeamID, &st.AccountID, &st.Role, &st.Name, &st.DesignatedAt, &st.DesignatedBy); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

type ObserverKind string

const (
	ObserverRoster  ObserverKind = "roster"
	ObserverManager ObserverKind = "manager"
	ObserverDeputy  ObserverKind = "deputy"
	ObserverStaff   ObserverKind = "staff"
)

// Observer is one person who may watch a table for a team. A roster player
// is keyed by player ("player:12") even when a deputy grant ties an account
// to them, so the same person never appears twice; anyone else by account
// ("account:7"). Name is a player or display name, never an email.
type Observer struct {
	Key       string
	TeamID    int64
	Name      string
	PlayerID  *int64
	AccountID *int64
	Kinds     []ObserverKind
}

// DuelObservers is who may observe for each team of a dach2027 match at a
// moment. Conflicts are the people who serve both teams; they are left out
// of A and B.
type DuelObservers struct {
	A, B      []Observer
	Conflicts []Observer
}

func playerKey(id int64) string  { return "player:" + strconv.FormatInt(id, 10) }
func accountKey(id int64) string { return "account:" + strconv.FormatInt(id, 10) }

// ParseObserverKey splits a key into exactly one of a player or an account.
func ParseObserverKey(key string) (player, account *int64, err error) {
	kind, raw, ok := strings.Cut(key, ":")
	if !ok {
		return nil, nil, ErrObserverKey
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return nil, nil, ErrObserverKey
	}
	switch kind {
	case "player":
		return &id, nil, nil
	case "account":
		return nil, &id, nil
	}
	return nil, nil, ErrObserverKey
}

type observerSet struct {
	byKey     map[string]*Observer
	byAccount map[int64]string
}

func (o *observerSet) add(teamID int64, kind ObserverKind, player, account *int64, name string) {
	key := ""
	if player != nil {
		key = playerKey(*player)
	} else {
		key = accountKey(*account)
	}
	// A deputy grant ties the account to a player: whatever the account
	// already appeared as merges into the player.
	if account != nil {
		if old, ok := o.byAccount[*account]; ok && old != key {
			if player == nil {
				key = old
			} else {
				prev := o.byKey[old]
				delete(o.byKey, old)
				o.merge(key, teamID, player, name, prev.Kinds...)
				for acc, k := range o.byAccount {
					if k == old {
						o.byAccount[acc] = key
					}
				}
			}
		}
		o.byAccount[*account] = key
	}
	ob := o.merge(key, teamID, player, name, kind)
	if account != nil && ob.AccountID == nil {
		ob.AccountID = account
	}
}

func (o *observerSet) merge(key string, teamID int64, player *int64, name string, kinds ...ObserverKind) *Observer {
	ob, ok := o.byKey[key]
	if !ok {
		ob = &Observer{Key: key, TeamID: teamID}
		o.byKey[key] = ob
	}
	if player != nil {
		ob.PlayerID = player
		ob.Name = name
	} else if ob.Name == "" {
		ob.Name = name
	}
	for _, k := range kinds {
		if !slices.Contains(ob.Kinds, k) {
			ob.Kinds = append(ob.Kinds, k)
		}
	}
	return ob
}

var kindOrder = []ObserverKind{ObserverRoster, ObserverManager, ObserverDeputy, ObserverStaff}

// list leaves out whoever has no usable name, such as a manager account
// without one: a room would otherwise show a blank or fall back to the email.
// They still count for conflicts.
func (o *observerSet) list() []Observer {
	out := make([]Observer, 0, len(o.byKey))
	for _, ob := range o.byKey {
		if ob.Name == "" {
			continue
		}
		slices.SortFunc(ob.Kinds, func(a, b ObserverKind) int {
			return slices.Index(kindOrder, a) - slices.Index(kindOrder, b)
		})
		out = append(out, *ob)
	}
	slices.SortFunc(out, func(a, b Observer) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func teamObservers(ctx context.Context, q querier, seasonID, teamID int64, at time.Time) (*observerSet, error) {
	set := &observerSet{byKey: map[string]*Observer{}, byAccount: map[int64]string{}}
	now := stamp(at)
	type row struct {
		kind    ObserverKind
		player  *int64
		account *int64
		name    string
	}
	var found []row
	scan := func(kind ObserverKind, query string, args ...any) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r := row{kind: kind}
			if err := rows.Scan(&r.player, &r.account, &r.name); err != nil {
				return err
			}
			found = append(found, r)
		}
		return rows.Err()
	}
	if err := scan(ObserverRoster, `SELECT m.player_id, NULL, p.name FROM roster_memberships m JOIN players p ON p.id = m.player_id
		WHERE m.season_id = ?1 AND m.team_id = ?2 AND m.joined_at <= ?3 AND (m.left_at IS NULL OR m.left_at > ?3)`,
		seasonID, teamID, now); err != nil {
		return nil, err
	}
	if err := scan(ObserverManager, `SELECT NULL, a.id, a.name FROM team_managers tm
		JOIN accounts a ON a.id = tm.account_id AND a.disabled_at IS NULL
		JOIN account_roles r ON r.account_id = a.id AND r.role = 'manager'
		JOIN season_teams st ON st.team_id = tm.team_id AND st.season_id = ?
		WHERE tm.team_id = ?`, seasonID, teamID); err != nil {
		return nil, err
	}
	if err := scan(ObserverDeputy, `SELECT d.player_id, a.id, p.name FROM team_deputies d
		JOIN accounts a ON a.id = d.account_id AND a.disabled_at IS NULL
		JOIN players p ON p.id = d.player_id
		JOIN roster_memberships m ON m.season_id = d.season_id AND m.team_id = d.team_id AND m.player_id = d.player_id
		WHERE d.season_id = ?1 AND d.team_id = ?2 AND d.revoked_at IS NULL
		  AND m.joined_at <= ?3 AND (m.left_at IS NULL OR m.left_at > ?3)`, seasonID, teamID, now); err != nil {
		return nil, err
	}
	if err := scan(ObserverStaff, `SELECT NULL, a.id, st.display_name FROM team_staff st
		JOIN accounts a ON a.id = st.account_id AND a.disabled_at IS NULL
		WHERE st.season_id = ? AND st.team_id = ? AND st.revoked_at IS NULL`, seasonID, teamID); err != nil {
		return nil, err
	}
	for _, r := range found {
		if r.kind == ObserverManager {
			r.name = cleanDisplayName(r.name)
		}
		set.add(teamID, r.kind, r.player, r.account, r.name)
	}
	links, err := linkedPlayers(ctx, q)
	if err != nil {
		return nil, err
	}
	accounts := slices.Sorted(maps.Keys(set.byAccount))
	for _, acc := range accounts {
		key := set.byAccount[acc]
		l, ok := links[acc]
		if !ok || key == playerKey(l.id) {
			continue
		}
		set.add(teamID, set.byKey[key].Kinds[0], &l.id, &acc, l.name)
	}
	return set, nil
}

type linkedPlayer struct {
	id   int64
	name string
}

func stakeholderTable(ctx context.Context, q querier, name string) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)", name).Scan(&ok)
	return ok, err
}

// linkedPlayers maps accounts to the player an admin verified as theirs
// (player_accounts), so that a manager or staff account who is also a
// player is one person; empty before that table exists.
func linkedPlayers(ctx context.Context, q querier) (map[int64]linkedPlayer, error) {
	out := map[int64]linkedPlayer{}
	if ok, err := stakeholderTable(ctx, q, "player_accounts"); err != nil || !ok {
		return out, err
	}
	rows, err := q.QueryContext(ctx, `SELECT pa.account_id, p.id, p.name FROM player_accounts pa JOIN players p ON p.id = pa.player_id
		WHERE pa.revoked_at IS NULL AND pa.account_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var acc int64
		var l linkedPlayer
		if err := rows.Scan(&acc, &l.id, &l.name); err != nil {
			return nil, err
		}
		out[acc] = l
	}
	return out, rows.Err()
}

func duelObservers(ctx context.Context, q querier, matchID int64, at time.Time) (DuelObservers, int64, int64, error) {
	var out DuelObservers
	var seasonID, teamA, teamB int64
	err := q.QueryRowContext(ctx, `SELECT season_id, team_a, team_b FROM matches WHERE id = ? AND competition_format = 'dach2027'`,
		matchID).Scan(&seasonID, &teamA, &teamB)
	if errors.Is(err, sql.ErrNoRows) {
		return out, 0, 0, ErrNotDuel
	}
	if err != nil {
		return out, 0, 0, err
	}
	if err := dachRosterReady(ctx, q); err != nil {
		return out, 0, 0, err
	}
	a, err := teamObservers(ctx, q, seasonID, teamA, at)
	if err != nil {
		return out, 0, 0, err
	}
	b, err := teamObservers(ctx, q, seasonID, teamB, at)
	if err != nil {
		return out, 0, 0, err
	}
	both := map[string]bool{}
	for key := range a.byKey {
		if _, ok := b.byKey[key]; ok {
			both[key] = true
		}
	}
	for acc, key := range a.byAccount {
		if other, ok := b.byAccount[acc]; ok {
			both[key], both[other] = true, true
		}
	}
	for _, ob := range append(a.list(), b.list()...) {
		switch {
		case both[ob.Key]:
			out.Conflicts = append(out.Conflicts, ob)
		case ob.TeamID == teamA:
			out.A = append(out.A, ob)
		default:
			out.B = append(out.B, ob)
		}
	}
	return out, teamA, teamB, nil
}

// DuelObservers lists who may observe for each team of the duel at at.
func (s *Store) DuelObservers(ctx context.Context, matchID int64, at time.Time) (DuelObservers, error) {
	out, _, _, err := duelObservers(ctx, s.db, matchID, at)
	return out, err
}

// CheckDuelObserver is the observer key names for teamID in the duel at
// at: ErrObserverConflict for someone serving both teams, else
// ErrObserverUnknown unless the team may send them. The room keeps one
// person from playing and observing, or observing two tables, in one round.
func (s *Store) CheckDuelObserver(ctx context.Context, matchID, teamID int64, key string, at time.Time) (Observer, error) {
	return checkDuelObserver(ctx, s.db, matchID, teamID, key, at)
}

func checkDuelObserver(ctx context.Context, q querier, matchID, teamID int64, key string, at time.Time) (Observer, error) {
	if _, _, err := ParseObserverKey(key); err != nil {
		return Observer{}, err
	}
	obs, teamA, teamB, err := duelObservers(ctx, q, matchID, at)
	if err != nil {
		return Observer{}, err
	}
	var list []Observer
	switch teamID {
	case teamA:
		list = obs.A
	case teamB:
		list = obs.B
	default:
		return Observer{}, ErrNotInMatch
	}
	if slices.ContainsFunc(obs.Conflicts, func(o Observer) bool { return o.Key == key }) {
		return Observer{}, ErrObserverConflict
	}
	i := slices.IndexFunc(list, func(o Observer) bool { return o.Key == key })
	if i < 0 {
		return Observer{}, fmt.Errorf("%w: %s", ErrObserverUnknown, key)
	}
	return list[i], nil
}
