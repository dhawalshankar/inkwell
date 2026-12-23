package api

import (
	"context"
	"strings"
	"testing"

	"inkwell/internal/store"
)

// Season 4 is played in Liga 1 and Liga 2, the seasons before it in divisions.
func TestDivisionNamesPerSeason(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, `
		INSERT INTO accounts (id, email) VALUES (100, 'a@x.test'), (101, 'b@x.test');
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES
			(3, 'Saison 3', '2026-02-15', 0, 'legacy'), (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'bears', 'Bears');
		INSERT INTO account_roles (account_id, role) VALUES (100, 'manager'), (101, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 100, '2027-01-01T00:00:00Z'), (2, 101, '2027-01-01T00:00:00Z');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 1, 1), (3, 2, 1), (4, 1, 1), (4, 2, 1);
		INSERT INTO players (id, slug, name) VALUES (11, 'p11', 'P11'), (12, 'p12', 'P12'), (13, 'p13', 'P13'), (14, 'p14', 'P14'),
			(21, 'p21', 'P21'), (22, 'p22', 'P22'), (23, 'p23', 'P23'), (24, 'p24', 'P24');
		INSERT INTO rosters (season_id, player_id, team_id) SELECT 3, id, id / 10 FROM players;
		INSERT INTO roster_memberships (season_id, team_id, player_id, kind, joined_at, effective_matchday)
			SELECT 4, id / 10, id, 'initial', '2027-01-10T00:00:00Z', 1 FROM players;
		INSERT INTO matchdays (id, season_id, no) VALUES (31, 3, 1), (41, 4, 1);
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, published, has_result, score_a, score_b) VALUES
			(1, 3, 31, 'regular', 1, 2, '2026-02-16T19:00:00Z', 1, 1, 4, 2);
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(2, 4, 41, 'regular', 1, 2, '2027-02-16T19:00:00Z');`)
	if _, err := s.PublishDachResult(context.Background(), store.DachPublication{
		MatchID: 2, Source: store.DachFromRoom, SourceRevision: 1, ConfirmedA: ptrTo(int64(100)), ConfirmedB: ptrTo(int64(101)),
		Tables: []store.DachTable{dachBo3(1, 11, 21, "aa", "a"), dachBo3(2, 12, 22, "aa", "a"), dachBo3(3, 13, 23, "aa", "a"), dachBo3(4, 14, 24, "bb", "b")},
	}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/table/1?season=", "/api/public/postseason?season=", "/api/teams?season=", "/api/public/news?season=",
		"/api/public/recap?season=", "/api/public/elo?season=",
	} {
		for season, names := range map[string][2]string{"3": {"Division 1", "Liga 1"}, "4": {"Liga 1", "Division 1"}} {
			body := get(t, a, path+season).Body.String()
			if !strings.Contains(body, names[0]) || strings.Contains(body, names[1]) {
				t.Errorf("GET %s%s: want %q and no %q in\n%s", path, season, names[0], names[1], body)
			}
		}
	}
	for path, want := range map[string]string{
		"/api/public/match/1":                `"divisionLabel":"Division 1"`,
		"/api/public/match/2":                `"divisionLabel":"Liga 1"`,
		"/api/public/matches?season=current": `"dach2027":true`,
		"/api/player/p11":                    `"division":"Liga 1"`,
		"/calendar.ics":                      `Liga 1`,
	} {
		if body := get(t, a, path).Body.String(); !strings.Contains(body, want) {
			t.Errorf("GET %s: want %s in\n%s", path, want, body)
		}
	}
	_, session := loggedInAt(t, s, a.now(), "judge@example.org", "judge")
	if body := get(t, a, "/api/judge/matches", cookieOf(session)...).Body.String(); !strings.Contains(body, `"format":"dach2027"`) {
		t.Errorf("judge matches:\n%s", body)
	}
	// A team's history names each season's level its own way.
	if body := get(t, a, "/api/public/team/crows").Body.String(); !strings.Contains(body, `"division":"Division 1"`) || !strings.Contains(body, `"division":"Liga 1"`) {
		t.Errorf("team page:\n%s", body)
	}
}
