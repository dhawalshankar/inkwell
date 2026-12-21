package store

import (
	"context"
	"errors"
)

var (
	ErrSeasonTeamsPublished = errors.New("the season's teams come from a published transition")
	ErrTeamInTransition     = errors.New("team is part of a league transition")
)

// lockedByTransition refuses changes to a season's teams once a transition
// into it is published: its divisions are that transition's result. Called
// inside the write transaction, so it sees a publication that won the race.
func lockedByTransition(ctx context.Context, q querier, seasonID int64) error {
	var published bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM league_transitions
		WHERE to_season_id = ? AND published_at IS NOT NULL)`, seasonID).Scan(&published); err != nil {
		return err
	}
	if published {
		return ErrSeasonTeamsPublished
	}
	return nil
}

// inTransition is whether a transition holds the team in its frozen tables,
// qualifier ranking or a tie result, none of which may lose it.
func inTransition(ctx context.Context, q querier, teamID int64) (bool, error) {
	var in bool
	err := q.QueryRowContext(ctx, `SELECT
		EXISTS (SELECT 1 FROM transition_qualifier_places WHERE team_id = ?1)
		OR EXISTS (SELECT 1 FROM transition_ties WHERE ?1 IN (winner_team_id, no_show_team_id))
		OR EXISTS (SELECT 1 FROM league_transitions lt, json_tree(lt.standings) j WHERE j.key = 'teamId' AND j.value = ?1)`,
		teamID).Scan(&in)
	return in, err
}
