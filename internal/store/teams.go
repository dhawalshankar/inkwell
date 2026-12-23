package store

import (
	"cmp"
	"context"
	"database/sql"

	"inkwell/internal/league"
)

// TeamListing is a team with its division in one season; Division is nil if the
// team doesn't play that season.
type TeamListing struct {
	ID          int64
	Team        league.Team
	Short       *string
	LogoScale   float64
	Active      bool
	SortOrder   int
	Founded     *string
	Division    *int
	IsQualifier bool
	// Players on the season's roster.
	Players int
}

// Teams lists every team, with its division in the season (none if seasonID is nil),
// by division, then sort order and name; teams outside the season come last.
func (s *Store) Teams(ctx context.Context, seasonID *int64) ([]TeamListing, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name, t.logo_path IS NOT NULL, t.short, t.logo_scale, t.active, t.sort_order,
		       t.founded, st.division, COALESCE(st.is_qualifier, 0),
		       (SELECT COUNT(*) FROM `+seasonRosters+` r WHERE r.season_id = st.season_id AND r.team_id = t.id)
		FROM teams t
		LEFT JOIN season_teams st ON st.team_id = t.id AND st.season_id = ?
		ORDER BY st.division IS NULL, st.division, t.sort_order, t.name`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamListing{}
	for rows.Next() {
		var t TeamListing
		err := rows.Scan(&t.ID, &t.Team.Slug, &t.Team.Name, &t.Team.HasLogo, &t.Short, &t.LogoScale, &t.Active,
			&t.SortOrder, &t.Founded, &t.Division, &t.IsQualifier, &t.Players)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TeamSeason is one season a team played, newest first in TeamProfile.
type TeamSeason struct {
	Season      Season
	Division    int
	IsQualifier bool
}

type RosterEntry struct {
	Player Player
	Role   *string // players.role, the original's free-text role
	// "captain", "player" or "sub".
	RosterRole string
}

// TeamProfile is a team's public page; its Discord and links are empty until
// the team agreed to show them.
type TeamProfile struct {
	TeamListing
	Discord *string
	Links   TeamLinks
	Seasons []TeamSeason
	// The season whose rank and record stand for the team: the current one, or else
	// the latest, that it plays in a division. An entry for a relegation alone only
	// counts if there is no other. Nil without any season.
	Main *TeamSeason
	// The current season's roster, or Main's if the team isn't entered in it;
	// captains first.
	Roster       []RosterEntry
	RosterSeason *TeamSeason
}

func (p *TeamProfile) pickSeasons() {
	var current, division *TeamSeason
	for i := range p.Seasons {
		ts := &p.Seasons[i]
		if ts.Season.Current {
			current = ts
		}
		if !ts.IsQualifier && (division == nil || ts.Season.Current) {
			division = ts
		}
	}
	p.Main = cmp.Or(division, current, &p.Seasons[0])
	p.RosterSeason = cmp.Or(current, p.Main)
	// A team that isn't in the current season has no division.
	if current != nil {
		p.Division, p.IsQualifier = &p.Main.Division, p.Main.IsQualifier
	}
}

// TeamProfile is nil if no team has this slug.
func (s *Store) TeamProfile(ctx context.Context, slug string) (*TeamProfile, error) {
	p := &TeamProfile{Seasons: []TeamSeason{}, Roster: []RosterEntry{}}
	var consented bool
	err := s.db.QueryRowContext(ctx, `
		SELECT id, slug, name, logo_path IS NOT NULL, short, logo_scale, active, sort_order, founded,
		       publish_consent_at IS NOT NULL, discord, homepage, instagram, twitch, youtube, twitter_x
		FROM teams WHERE slug = ?`, slug).Scan(&p.ID, &p.Team.Slug, &p.Team.Name, &p.Team.HasLogo, &p.Short,
		&p.LogoScale, &p.Active, &p.SortOrder, &p.Founded, &consented, &p.Discord,
		&p.Links.Homepage, &p.Links.Instagram, &p.Links.Twitch, &p.Links.YouTube, &p.Links.TwitterX)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !consented {
		p.Discord, p.Links = nil, TeamLinks{}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.name, s.is_current, s.competition_format IS 'dach2027', s.playoff_divisions, s.direct_moves, st.division, st.is_qualifier
		FROM season_teams st JOIN seasons s ON s.id = st.season_id
		WHERE st.team_id = ?
		ORDER BY s.starts_on DESC, s.id DESC`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ts TeamSeason
		err := rows.Scan(&ts.Season.ID, &ts.Season.Name, &ts.Season.Current, &ts.Season.DACH, &ts.Season.Rules.PlayoffDivisions,
			&ts.Season.Rules.DirectMoves, &ts.Division, &ts.IsQualifier)
		if err != nil {
			return nil, err
		}
		p.Seasons = append(p.Seasons, ts)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(p.Seasons) == 0 {
		return p, nil
	}
	p.pickSeasons()

	roster, err := s.db.QueryContext(ctx, `
		SELECT pl.slug, pl.name, pl.nickname, `+shownPhoto+`, pl.role, r.role
		FROM `+seasonRosters+` r JOIN players pl ON pl.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ?
		ORDER BY r.role <> 'captain', r.role = 'sub', pl.name`, p.RosterSeason.Season.ID, p.ID)
	if err != nil {
		return nil, err
	}
	defer roster.Close()
	for roster.Next() {
		var e RosterEntry
		if err := roster.Scan(&e.Player.Slug, &e.Player.Name, &e.Player.Nickname, &e.Player.Photo, &e.Role, &e.RosterRole); err != nil {
			return nil, err
		}
		p.Roster = append(p.Roster, e)
	}
	p.Players = len(p.Roster)
	return p, roster.Err()
}

// TeamMatches lists a team's matches in every season by date; undated ones come last.
func (s *Store) TeamMatches(ctx context.Context, slug string) ([]MatchSummary, error) {
	rows, err := s.db.QueryContext(ctx, matchSummaryQuery+`
		WHERE ta.slug = ?1 OR tb.slug = ?1
		GROUP BY m.id
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at, m.id`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchSummary{}
	for rows.Next() {
		m, err := scanMatchSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Appearance is one side of one table of a finished, published match, as the
// player and team at that side saw it. Awarded games aren't counted, since they
// weren't played. Of a duel only the individual Bo3s played to an end are
// listed: neither conceded or forfeited tables nor the captains' Bo1.
type Appearance struct {
	MatchID     int64
	SeasonID    int64
	Stage       string
	MatchdayNo  *int
	ScheduledAt *string
	TableNo     int
	// The team's division in that season.
	Division int
	// The team is the match's team A.
	Home           bool
	Team           league.Team
	Opponent       league.Team
	Player         *Player
	OpponentPlayer *Player
	Ink            *string
	Won            int
	Lost           int
	Drawn          int
	// Games that went to overtime, drawn ones included.
	Overtime int
	Decider  bool
	// A duel's Bo3 that time ended without a winner. Won and Lost are the games
	// finished until then.
	TimedDraw bool
}

func (a Appearance) Games() int { return a.Won + a.Lost + a.Drawn }

// AppearanceFilter narrows Appearances; nil fields match everything.
type AppearanceFilter struct {
	Team   *string // slug
	Player *string // slug
	Season *int64
}

// Appearances lists the tables matching f, oldest first.
func (s *Store) Appearances(ctx context.Context, f AppearanceFilter) ([]Appearance, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH sides AS (
			SELECT m.id AS match_id, m.season_id, m.stage, m.matchday_id, m.scheduled_at, p.table_no, 'a' AS side,
			       m.team_a AS team_id, m.team_b AS opp_id, p.player_a AS player_id, p.player_b AS opp_player_id,
			       p.ink_a AS ink, NULL AS won, NULL AS lost, p.table_no > 3 AS decider, 0 AS timed_draw
			FROM matches m JOIN pairings p ON p.match_id = m.id
			WHERE m.published AND m.has_result
			UNION ALL
			SELECT m.id, m.season_id, m.stage, m.matchday_id, m.scheduled_at, p.table_no, 'b',
			       m.team_b, m.team_a, p.player_b, p.player_a, p.ink_b, NULL, NULL, p.table_no > 3, 0
			FROM matches m JOIN pairings p ON p.match_id = m.id
			WHERE m.published AND m.has_result
			UNION ALL
			SELECT m.id, m.season_id, m.stage, m.matchday_id, m.scheduled_at, d.table_no, side.name,
			       iif(side.name = 'a', m.team_a, m.team_b), iif(side.name = 'a', m.team_b, m.team_a),
			       iif(side.name = 'a', d.player_a, d.player_b), iif(side.name = 'a', d.player_b, d.player_a), deck.inks,
			       iif(side.name = 'a', d.games_a, d.games_b), iif(side.name = 'a', d.games_b, d.games_a), 0, d.outcome = 'draw'
			FROM matches m
			JOIN dach_results r ON r.match_id = m.id AND r.superseded_at IS NULL
			JOIN dach_result_tables d ON d.result_id = r.id AND d.kind = 'table' AND d.status = 'completed'
			JOIN (SELECT 'a' AS name UNION ALL SELECT 'b') side
			LEFT JOIN deck_submissions deck ON deck.id = iif(side.name = 'a', d.deck_a, d.deck_b)
			WHERE m.published AND m.competition_format = 'dach2027'
		)
		SELECT s.match_id, s.season_id, s.stage, md.no, s.scheduled_at, s.table_no, st.division, s.side = 'a',
		       t.slug, t.name, t.logo_path IS NOT NULL, o.slug, o.name, o.logo_path IS NOT NULL,
		       pl.slug, pl.name, pl.nickname, op.slug, op.name, op.nickname, s.ink,
		       COALESCE(s.won, COUNT(CASE WHEN NOT g.awarded AND g.winner = s.side THEN 1 END)),
		       COALESCE(s.lost, COUNT(CASE WHEN NOT g.awarded AND g.winner NOT IN (s.side, 'draw') THEN 1 END)),
		       COUNT(CASE WHEN NOT g.awarded AND g.winner = 'draw' THEN 1 END),
		       COUNT(CASE WHEN NOT g.awarded AND g.overtime THEN 1 END), s.decider, s.timed_draw
		FROM sides s
		JOIN teams t ON t.id = s.team_id
		JOIN teams o ON o.id = s.opp_id
		JOIN season_teams st ON st.season_id = s.season_id AND st.team_id = s.team_id
		LEFT JOIN matchdays md ON md.id = s.matchday_id
		LEFT JOIN players pl ON pl.id = s.player_id
		LEFT JOIN players op ON op.id = s.opp_player_id
		LEFT JOIN games g ON g.match_id = s.match_id AND g.table_no = s.table_no
		WHERE (?1 IS NULL OR t.slug = ?1) AND (?2 IS NULL OR pl.slug = ?2) AND (?3 IS NULL OR s.season_id = ?3)
		GROUP BY s.match_id, s.table_no, s.side
		ORDER BY s.scheduled_at IS NULL, s.scheduled_at, s.match_id, s.table_no`, f.Team, f.Player, f.Season)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Appearance{}
	for rows.Next() {
		var a Appearance
		var pSlug, pName, oSlug, oName sql.NullString
		var pNick, oNick *string
		err := rows.Scan(&a.MatchID, &a.SeasonID, &a.Stage, &a.MatchdayNo, &a.ScheduledAt, &a.TableNo, &a.Division, &a.Home,
			&a.Team.Slug, &a.Team.Name, &a.Team.HasLogo, &a.Opponent.Slug, &a.Opponent.Name, &a.Opponent.HasLogo,
			&pSlug, &pName, &pNick, &oSlug, &oName, &oNick, &a.Ink,
			&a.Won, &a.Lost, &a.Drawn, &a.Overtime, &a.Decider, &a.TimedDraw)
		if err != nil {
			return nil, err
		}
		if pSlug.Valid {
			a.Player = &Player{Slug: pSlug.String, Name: pName.String, Nickname: pNick}
		}
		if oSlug.Valid {
			a.OpponentPlayer = &Player{Slug: oSlug.String, Name: oName.String, Nickname: oNick}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
