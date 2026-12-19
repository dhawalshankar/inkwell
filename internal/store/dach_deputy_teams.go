package store

import (
	"context"
	"time"
)

// DeputyTeams are the teams of the dach2027 season whose deputy grant to the
// account counts at now (DACHActor), so a deputy without the manager role can
// find the rosters they may open.
func (s *Store) DeputyTeams(ctx context.Context, accountID, seasonID int64, now time.Time) ([]ManagedTeam, error) {
	if err := dachSeason(ctx, s.db, seasonID); err != nil {
		return nil, err
	}
	granted, err := s.managedTeams(ctx, `t.id IN (SELECT team_id FROM team_deputies
		WHERE account_id = ? AND season_id = ? AND revoked_at IS NULL)`, accountID, seasonID)
	if err != nil {
		return nil, err
	}
	out := []ManagedTeam{}
	for _, t := range granted {
		a, err := dachActor(ctx, s.db, accountID, seasonID, t.ID, now)
		if err != nil {
			return nil, err
		}
		if a.DeputyActive {
			out = append(out, t)
		}
	}
	return out, nil
}
