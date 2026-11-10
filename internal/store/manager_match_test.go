package store

import (
	"context"
	"errors"
	"testing"
)

func TestManagerMatch(t *testing.T) {
	s := managerLeague(t)
	ctx := context.Background()

	m, err := s.ManagerMatch(ctx, 2, 11)
	if err != nil || !m.IsA || m.TeamA.Slug != "bears" || m.TeamB.Slug != "crows" || m.SeasonID != 2 ||
		m.MatchdayNo == nil || *m.MatchdayNo != 2 || !m.Published || !m.HasResult || m.IsLive {
		t.Fatalf("bears' match = %+v %v", m, err)
	}
	m, err = s.ManagerMatch(ctx, 1, 11)
	if err != nil || m.IsA || m.TeamB.ID != 1 {
		t.Fatalf("crows' match = %+v %v", m, err)
	}
	if m, err = s.ManagerMatch(ctx, 1, 12); err != nil || m.ScheduledAt != nil {
		t.Fatalf("undated match = %+v %v", m, err)
	}
	for _, c := range [][2]int64{{3, 11}, {1, 99}} {
		if _, err := s.ManagerMatch(ctx, c[0], c[1]); !errors.Is(err, ErrNoMatch) {
			t.Errorf("team %d match %d: %v, want ErrNoMatch", c[0], c[1], err)
		}
	}
}
