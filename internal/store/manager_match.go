package store

import (
	"context"
	"database/sql"
	"errors"

	"inkwell/internal/league"
)

var ErrNoMatch = errors.New("team doesn't play this match")

// matchFormatColumns read MatchRef.Format and MatchdayReportBy of matches m
// LEFT JOIN matchdays md.
const matchFormatColumns = "CASE WHEN m.competition_format = 'dach2027' THEN 'dach2027' ELSE '' END, nullif(md.report_by, '')"

type MatchTeam struct {
	ID   int64
	Slug string
	Name string
}

type MatchRef struct {
	ID           int64
	SeasonID     int64
	Stage        string
	MatchdayNo   *int
	MatchdayFrom *string
	MatchdayTo   *string
	TeamA, TeamB MatchTeam
	ScheduledAt  *string
	Published    bool
	HasResult    bool
	IsLive       bool
	IsA          bool
	// The format the match is pinned to, and its matchday's reporting day
	// (Ligakonzept §3.1, day 7), which scheduling goes by.
	Format           league.CompetitionFormat
	MatchdayReportBy *string
}

// ManagerMatch is a match the team plays, seen from the team's side.
func (s *Store) ManagerMatch(ctx context.Context, teamID, matchID int64) (MatchRef, error) {
	var m MatchRef
	err := s.db.QueryRowContext(ctx, `
		SELECT m.id, m.season_id, m.stage, md.no, md.date_from, md.date_to,
		       ta.id, ta.slug, ta.name, tb.id, tb.slug, tb.name,
		       m.scheduled_at, m.published, m.has_result, m.is_live, `+matchFormatColumns+`
		FROM matches m
		LEFT JOIN matchdays md ON md.id = m.matchday_id
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b
		WHERE m.id = ?1 AND ?2 IN (m.team_a, m.team_b)`, matchID, teamID).Scan(
		&m.ID, &m.SeasonID, &m.Stage, &m.MatchdayNo, &m.MatchdayFrom, &m.MatchdayTo,
		&m.TeamA.ID, &m.TeamA.Slug, &m.TeamA.Name, &m.TeamB.ID, &m.TeamB.Slug, &m.TeamB.Name,
		&m.ScheduledAt, &m.Published, &m.HasResult, &m.IsLive, &m.Format, &m.MatchdayReportBy)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchRef{}, ErrNoMatch
	}
	m.IsA = m.TeamA.ID == teamID
	return m, err
}
