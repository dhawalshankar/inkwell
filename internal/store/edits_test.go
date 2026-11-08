package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestAdminEditsListEditedMatches(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	var match, season int64
	var slugs string
	err := s.db.QueryRow(`SELECT m.id, m.season_id, (SELECT group_concat(p.slug) FROM pairings pr
			JOIN players p ON p.id IN (pr.player_a, pr.player_b) WHERE pr.match_id = m.id)
		FROM matches m WHERE m.stage = 'regular' AND EXISTS (SELECT 1 FROM pairings WHERE match_id = m.id) ORDER BY m.id LIMIT 1`).
		Scan(&match, &season, &slugs)
	if err != nil {
		t.Fatal(err)
	}
	var division int
	if err := s.db.QueryRow(`SELECT st.division FROM matches m JOIN season_teams st ON st.season_id = m.season_id AND st.team_id = m.team_a
		WHERE m.id = ?`, match).Scan(&division); err != nil {
		t.Fatal(err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE matches SET source_id = 'match:x', edited_at = '2026-11-08T10:00:00Z' WHERE id = ?;
			UPDATE matches SET source_id = NULL, edited_at = '2026-11-08T10:00:00Z'
				WHERE id = (SELECT max(id) FROM matches WHERE season_id = ?1 AND id <> ?2)`, match, season)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	e, err := s.AdminEdits(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(e.Matches); got != fmt.Sprintf("map[%d:[match:x ]]", season) {
		t.Errorf("matches = %s", got)
	}
	if !e.MatchDivisions[season][division] {
		t.Errorf("divisions = %v, want %d among them", e.MatchDivisions, division)
	}
	want := strings.Split(slugs, ",")
	got := slices.Sorted(maps.Keys(e.MatchPlayers[season]))
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("players = %v, want %v among them", got, want)
		}
	}
}
