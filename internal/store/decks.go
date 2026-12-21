package store

import (
	"context"
	"database/sql"

	"inkwell/internal/league"
)

type DeckMatch struct {
	ID          int64
	SeasonID    int64
	SeasonName  string
	Stage       string
	MatchdayNo  *int
	Division    int
	TeamA       league.Team
	TeamB       league.Team
	ScheduledAt *string
}

// Deck is a submitted deck. List is the text as submitted; decks.Parse reads it.
type Deck struct {
	ID    int64
	Name  *string
	Inks  string
	List  string
	Slot  int
	Owner Player
	Team  league.Team
	// Whether the deck is team A's.
	Home  bool
	Match DeckMatch
}

// DeckFilter narrows PublicDecks; nil fields don't filter.
type DeckFilter struct {
	ID     *int64
	Season *int64
	Match  *int64
	Player *string
}

// PublicDecks lists the decks of finished, published matches, newest match first,
// then team A's before team B's, by slot. Until deck submissions get their own
// reveal (Phase 3), the end of the match is the reveal. Of a dach2027 duel only
// the decks its current published result was played with are public: not a
// spare deck, and none while the result is reopened.
func (s *Store) PublicDecks(ctx context.Context, f DeckFilter) ([]Deck, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.name, d.inks, d.list, d.slot, d.team_id = m.team_a,
		       p.slug, p.name, p.nickname, t.slug, t.name, t.logo_path IS NOT NULL,
		       m.id, m.season_id, se.name, m.stage, md.no, sa.division,
		       ta.slug, ta.name, ta.logo_path IS NOT NULL, tb.slug, tb.name, tb.logo_path IS NOT NULL,
		       m.scheduled_at
		FROM deck_submissions d
		JOIN matches m ON m.id = d.match_id AND m.published AND m.has_result
		JOIN seasons se ON se.id = m.season_id
		JOIN players p ON p.id = d.player_id
		JOIN teams t ON t.id = d.team_id
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		LEFT JOIN matchdays md ON md.id = m.matchday_id
		WHERE (m.competition_format IS NOT 'dach2027' OR d.id IN (
		          SELECT t.deck_a FROM dach_result_tables t JOIN dach_results r ON r.id = t.result_id
		          WHERE r.match_id = m.id AND r.superseded_at IS NULL
		          UNION ALL
		          SELECT t.deck_b FROM dach_result_tables t JOIN dach_results r ON r.id = t.result_id
		          WHERE r.match_id = m.id AND r.superseded_at IS NULL))
		  AND (?1 IS NULL OR d.id = ?1) AND (?2 IS NULL OR m.season_id = ?2)
		  AND (?3 IS NULL OR m.id = ?3) AND (?4 IS NULL OR p.slug = ?4)
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at DESC, m.id DESC, d.team_id = m.team_a DESC, d.slot, d.id`,
		f.ID, f.Season, f.Match, f.Player)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deck{}
	for rows.Next() {
		var d Deck
		var slot sql.NullInt64
		m := &d.Match
		err := rows.Scan(&d.ID, &d.Name, &d.Inks, &d.List, &slot, &d.Home,
			&d.Owner.Slug, &d.Owner.Name, &d.Owner.Nickname, &d.Team.Slug, &d.Team.Name, &d.Team.HasLogo,
			&m.ID, &m.SeasonID, &m.SeasonName, &m.Stage, &m.MatchdayNo, &m.Division,
			&m.TeamA.Slug, &m.TeamA.Name, &m.TeamA.HasLogo, &m.TeamB.Slug, &m.TeamB.Name, &m.TeamB.HasLogo,
			&m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		d.Slot = int(slot.Int64)
		out = append(out, d)
	}
	return out, rows.Err()
}

// PublicDeck is nil if there is no such deck or it isn't public yet.
func (s *Store) PublicDeck(ctx context.Context, id int64) (*Deck, error) {
	list, err := s.PublicDecks(ctx, DeckFilter{ID: &id})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}
