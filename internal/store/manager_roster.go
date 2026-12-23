package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A team's managers keep its roster for the current season (Phase 3 step 2).
// Regelwerk §1.2 (3) freezes it once the season runs; §1.2 (5) then lets the
// team change its captain once.

var (
	ErrRosterLocked      = errors.New("roster is locked for the running season")
	ErrRosterFull        = errors.New("roster is full")
	ErrOnRoster          = errors.New("player is on a roster this season")
	ErrCaptainChangeUsed = errors.New("team has already changed its captain this season")
	ErrCaptainStays      = errors.New("a locked roster changes its captain only by naming another")
)

// RosterPlayerData is what a manager sets on a player; the slug stays.
type RosterPlayerData struct {
	Name              string
	Nickname, Discord *string
}

type RosterMember struct {
	ID                int64
	Slug, Name        string
	Nickname, Discord *string
	ImagePath         *string
	PhotoConsent      bool
	Role              string
	// Has played or submitted a deck in the season.
	Played bool
}

// ManagerRoster is a team's roster in the current season; Season is nil
// without one, and Players is empty unless the team is entered.
type ManagerRoster struct {
	Season  *Season
	Entered bool
	Locked  bool
	// The first matchday's first day, when that is what locked the roster.
	LockedSince       *string
	CaptainChangeUsed bool
	Players           []RosterMember
}

type RosterCandidate struct {
	ID         int64
	Slug, Name string
	Nickname   *string
	// The team of the player's latest roster, if any.
	LastTeam *MatchTeam
}

const maxCandidates = 20

type rosterState struct {
	seasonID       int64
	season         string
	entered        bool
	locked         bool
	since          *string
	captainChanged bool
}

func currentRosterState(ctx context.Context, q querier, teamID int64, now time.Time) (rosterState, error) {
	var st rosterState
	var firstDay sql.NullString
	var hasResult bool
	err := q.QueryRowContext(ctx, `
		SELECT s.id, s.name, st.team_id IS NOT NULL, coalesce(st.captain_changed_at IS NOT NULL, 0),
		       (SELECT min(date_from) FROM matchdays WHERE season_id = s.id),
		       EXISTS (SELECT 1 FROM matches WHERE season_id = s.id AND has_result)
		FROM seasons s LEFT JOIN season_teams st ON st.season_id = s.id AND st.team_id = ?
		WHERE s.is_current`, teamID).Scan(&st.seasonID, &st.season, &st.entered, &st.captainChanged, &firstDay, &hasResult)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNoSeason
	}
	if err != nil {
		return st, err
	}
	today := now.In(scheduleZone).Format(time.DateOnly)
	if firstDay.Valid && today >= firstDay.String {
		st.locked, st.since = true, &firstDay.String
	}
	st.locked = st.locked || hasResult
	return st, nil
}

// writableRoster is the roster state for a write, which needs the team entered.
func writableRoster(ctx context.Context, tx *sql.Tx, teamID int64, now time.Time) (rosterState, error) {
	st, err := currentRosterState(ctx, tx, teamID, now)
	if err == nil && !st.entered {
		err = ErrTeamNotEntered
	}
	return st, err
}

func (s *Store) ManagerRoster(ctx context.Context, teamID int64, now time.Time) (ManagerRoster, error) {
	out := ManagerRoster{Players: []RosterMember{}}
	st, err := currentRosterState(ctx, s.db, teamID, now)
	if errors.Is(err, ErrNoSeason) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	season, _, err := s.CurrentSeason(ctx)
	if err != nil {
		return out, err
	}
	out.Season, out.Entered, out.Locked, out.LockedSince, out.CaptainChangeUsed = &season, st.entered, st.locked, st.since, st.captainChanged
	if !st.entered {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.slug, p.name, p.nickname, p.discord, p.image_path, EXISTS (SELECT 1 FROM player_photo_consents pc WHERE pc.player_id = p.id), r.role,
		       EXISTS (SELECT 1 FROM pairings pa JOIN matches m ON m.id = pa.match_id
		               WHERE m.season_id = r.season_id AND p.id IN (pa.player_a, pa.player_b))
		       OR EXISTS (SELECT 1 FROM deck_submissions d JOIN matches m ON m.id = d.match_id
		               WHERE m.season_id = r.season_id AND d.player_id = p.id)
		FROM rosters r JOIN players p ON p.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ? AND p.erased_at IS NULL
		ORDER BY CASE r.role WHEN 'captain' THEN 0 WHEN 'player' THEN 1 ELSE 2 END, lower(p.name), p.id`, st.seasonID, teamID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var m RosterMember
		if err := rows.Scan(&m.ID, &m.Slug, &m.Name, &m.Nickname, &m.Discord, &m.ImagePath, &m.PhotoConsent, &m.Role, &m.Played); err != nil {
			return out, err
		}
		out.Players = append(out.Players, m)
	}
	return out, rows.Err()
}

// RosterCandidates are players a manager may add: not erased, on no roster in
// the current season, and with q in their folded name or nickname.
func (s *Store) RosterCandidates(ctx context.Context, q string) ([]RosterCandidate, error) {
	return s.playerCandidates(ctx, q,
		`(SELECT r.team_id FROM rosters r JOIN seasons s ON s.id = r.season_id
		  WHERE r.player_id = pl.id ORDER BY coalesce(s.starts_on, '') DESC, s.id DESC LIMIT 1)`,
		`EXISTS (SELECT 1 FROM rosters r JOIN seasons s ON s.id = r.season_id WHERE r.player_id = pl.id AND s.is_current)`)
}

// playerCandidates searches players for q. lastTeam and taken are SQL
// expressions on players row pl; a player for whom taken holds is left out.
func (s *Store) playerCandidates(ctx context.Context, q, lastTeam, taken string, args ...any) ([]RosterCandidate, error) {
	needle := slugFold(q)
	out := []RosterCandidate{}
	if needle == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT pl.id, pl.slug, pl.name, pl.nickname, t.id, t.slug, t.name
		FROM players pl LEFT JOIN teams t ON t.id = `+lastTeam+`
		WHERE pl.erased_at IS NULL AND NOT `+taken+`
		ORDER BY lower(pl.name), pl.slug`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() && len(out) < maxCandidates {
		var c RosterCandidate
		var teamID sql.NullInt64
		var teamSlug, teamName sql.NullString
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Nickname, &teamID, &teamSlug, &teamName); err != nil {
			return nil, err
		}
		if !strings.Contains(slugFold(c.Name), needle) && (c.Nickname == nil || !strings.Contains(slugFold(*c.Nickname), needle)) {
			continue
		}
		if teamID.Valid {
			c.LastTeam = &MatchTeam{teamID.Int64, teamSlug.String, teamName.String}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func rosterSize(ctx context.Context, tx *sql.Tx, seasonID, teamID int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM rosters r JOIN players p ON p.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ? AND p.erased_at IS NULL`, seasonID, teamID).Scan(&n)
	return n, err
}

func joinRoster(ctx context.Context, tx *sql.Tx, st rosterState, teamID, playerID int64, role string, now time.Time, by *int64) error {
	n, err := rosterSize(ctx, tx, st.seasonID, teamID)
	if err != nil {
		return err
	}
	if n >= MaxRoster {
		return ErrRosterFull
	}
	return setRosterRole(ctx, tx, st, teamID, playerID, "", role, now, by)
}

// setRosterRole gives a player their role on the team, which before has
// oldRole ("" if they aren't on the roster). A new captain demotes the old one.
func setRosterRole(ctx context.Context, tx *sql.Tx, st rosterState, teamID, playerID int64, oldRole, role string, now time.Time, by *int64) error {
	if role == oldRole {
		return nil
	}
	if st.locked && oldRole == "captain" {
		return ErrCaptainStays
	}
	if role == "captain" {
		var captain int64
		err := tx.QueryRowContext(ctx, "SELECT player_id FROM rosters WHERE season_id = ? AND team_id = ? AND role = 'captain' AND player_id <> ?",
			st.seasonID, teamID, playerID).Scan(&captain)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			if st.locked {
				if st.captainChanged {
					return ErrCaptainChangeUsed
				}
				if _, err := tx.ExecContext(ctx, "UPDATE season_teams SET captain_changed_at = ? WHERE season_id = ? AND team_id = ?",
					stamp(now), st.seasonID, teamID); err != nil {
					return err
				}
			}
			if err := setRoster(ctx, tx, captain, st.seasonID, teamID, "player", by); err != nil {
				return err
			}
		}
	}
	return setRoster(ctx, tx, playerID, st.seasonID, teamID, role, by)
}

// CreateRosterPlayer adds a new player, with a slug made from their name, to
// the team's roster.
func (s *Store) CreateRosterPlayer(ctx context.Context, teamID int64, d RosterPlayerData, role string, now time.Time, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		st, err := writableRoster(ctx, tx, teamID, now)
		if err != nil {
			return err
		}
		if st.locked {
			return ErrRosterLocked
		}
		slug, err := freePlayerSlug(ctx, tx, playerSlug(d.Name))
		if err != nil {
			return err
		}
		if id, err = createPlayer(ctx, tx, PlayerSettings{slug, d.Name, d.Nickname, d.Discord}, by); err != nil {
			return err
		}
		return joinRoster(ctx, tx, st, teamID, id, role, now, by)
	})
	return id, err
}

// AddRosterPlayer puts an existing player on the team's roster.
func (s *Store) AddRosterPlayer(ctx context.Context, teamID, playerID int64, role string, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := writableRoster(ctx, tx, teamID, now)
		if err != nil {
			return err
		}
		if st.locked {
			return ErrRosterLocked
		}
		p, err := playerAdmin(ctx, tx, playerID, st.seasonID)
		switch {
		case err != nil:
			return err
		case p.Erased:
			return ErrPlayerErased
		case p.Roster != nil:
			return ErrOnRoster
		}
		return joinRoster(ctx, tx, st, teamID, playerID, role, now, by)
	})
}

func teamMember(ctx context.Context, tx *sql.Tx, st rosterState, teamID, playerID int64) (PlayerAdmin, error) {
	p, err := playerAdmin(ctx, tx, playerID, st.seasonID)
	if errors.Is(err, ErrNoPlayer) || (err == nil && (p.Roster == nil || p.Roster.TeamID != teamID || p.Erased)) {
		return p, ErrNoRoster
	}
	return p, err
}

// UpdateRosterPlayer changes a player's details and role on the team. Once
// the roster is locked, player and sub still swap, and the captain may be
// replaced once.
func (s *Store) UpdateRosterPlayer(ctx context.Context, teamID, playerID int64, d RosterPlayerData, role string, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := writableRoster(ctx, tx, teamID, now)
		if err != nil {
			return err
		}
		p, err := teamMember(ctx, tx, st, teamID, playerID)
		if err != nil {
			return err
		}
		if err := updatePlayer(ctx, tx, playerID, PlayerSettings{p.Slug, d.Name, d.Nickname, d.Discord}, by); err != nil {
			return err
		}
		return setRosterRole(ctx, tx, st, teamID, playerID, p.Roster.Role, role, now, by)
	})
}

// RemoveRosterPlayer takes a player off the team's roster before the lock.
func (s *Store) RemoveRosterPlayer(ctx context.Context, teamID, playerID int64, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := writableRoster(ctx, tx, teamID, now)
		if err != nil {
			return err
		}
		if _, err := teamMember(ctx, tx, st, teamID, playerID); err != nil {
			return err
		}
		if st.locked {
			return ErrRosterLocked
		}
		return removeRoster(ctx, tx, playerID, st.seasonID, by)
	})
}

// SetRosterPhoto is SetPlayerPhoto for a player on the team's current roster.
func (s *Store) SetRosterPhoto(ctx context.Context, teamID, playerID int64, path *string, now time.Time, by *int64) (old *string, err error) {
	err = s.Write(ctx, func(tx *sql.Tx) error {
		st, err := writableRoster(ctx, tx, teamID, now)
		if err != nil {
			return err
		}
		if _, err := teamMember(ctx, tx, st, teamID, playerID); err != nil {
			return err
		}
		old, err = setPlayerPhoto(ctx, tx, playerID, path, by)
		return err
	})
	return old, err
}

func freePlayerSlug(ctx context.Context, tx *sql.Tx, base string) (string, error) {
	slug := base
	for n := 2; ; n++ {
		err := playerSlugTaken(ctx, tx, slug, 0)
		if !errors.Is(err, ErrPlayerSlugTaken) {
			return slug, err
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}

var (
	slugLetters = strings.NewReplacer(
		"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
		"à", "a", "á", "a", "â", "a", "ã", "a", "å", "a",
		"ç", "c", "è", "e", "é", "e", "ê", "e", "ë", "e",
		"ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n",
		"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ø", "o",
		"ù", "u", "ú", "u", "û", "u", "ý", "y", "ÿ", "y",
	)
	slugGaps = regexp.MustCompile(`[^a-z0-9]+`)
)

// slugFold spells a name as web/src/lib/slug.ts does, without its length cap.
// Go has no Unicode normalisation here, so only common Latin letters lose
// their accents.
func slugFold(s string) string {
	return strings.Trim(slugGaps.ReplaceAllString(slugLetters.Replace(strings.ToLower(s)), "-"), "-")
}

// playerSlug leaves room for freePlayerSlug's "-n" within the API's 60 characters.
func playerSlug(name string) string {
	s := slugFold(name)
	if len(s) > 56 {
		s = strings.TrimRight(s[:56], "-")
	}
	if s == "" {
		return "spieler"
	}
	return s
}
