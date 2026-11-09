package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestAdminOverview(t *testing.T) {
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}

	// No season yet: only the photo list can have entries.
	rec := get(t, a, "/api/admin/overview", c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"season":null,"teamsWithoutLogo":[],"shortRosters":[],"minRoster":5,"matchdaysWithoutDates":[],"resultsMissing":[],"unpublished":[],"openMessages":[],"unpaidFees":[],"feeDueOn":null}`+"\n" {
		t.Fatalf("empty overview = %s", got)
	}

	exec(t, s, `INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1), (2, 'Saison 4', '2027-09-01', 0);
		INSERT INTO teams (id, slug, name, logo_path) VALUES (1, 'a', 'Alpha', 'uploads/teams/a.png'), (2, 'b', 'Beta', NULL), (3, 'c', 'Gamma', NULL);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 2), (2, 3, 1);
		INSERT INTO players (id, slug, name, image_path) VALUES
			(1, 'p1', 'Zoe', 'private/players/1.png'), (2, 'p2', 'anna', 'private/players/2.png'),
			(3, 'p3', 'Ben', 'private/players/3.png'), (4, 'p4', 'Cem', NULL), (5, 'p5', 'Dana', NULL);
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1), (1, 4, 1), (1, 5, 1), (2, 1, 3);
		INSERT INTO matchdays (season_id, no, date_from, date_to) VALUES (1, 1, '2026-09-01', '2026-09-07'), (1, 2, NULL, NULL), (2, 1, NULL, NULL);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, scheduled_at, has_result, published, is_live) VALUES
			(1, 1, 1, 1, 2, NULL, 0, 0, 0), (2, 1, 1, 2, 1, '2026-09-03T18:00:00Z', 1, 0, 0),
			(3, 1, 2, 1, 2, '2026-09-20T18:00:00+02:00', 0, 0, 0), (4, 1, 1, 1, 2, '2026-09-02T18:00:00Z', 1, 1, 0),
			(5, 1, 1, 2, 1, '2026-09-02T18:00:00Z', 0, 1, 1);
		INSERT INTO contact_messages (id, created_at, topic, name, email, message, handled_at) VALUES
			(1, '2026-09-02T10:00:00Z', 'team', 'Lena', 'lena@example.org', 'Wir möchten mitspielen.', NULL),
			(2, '2026-09-01T10:00:00Z', 'press', 'Max', 'max@example.org', 'Eine Frage zur Liga.', '2026-09-03T10:00:00Z');
		INSERT INTO team_billing (season_id, team_id, status, updated_at) VALUES (1, 1, 'paid', '2026-08-20T10:00:00Z')`)
	a.now = func() time.Time { return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC) }

	got := decode[adminOverviewResponse](t, get(t, a, "/api/admin/overview", c...).Body.Bytes())
	want := adminOverviewResponse{
		TeamsWithoutLogo:      []namedJSON{{2, "b", "Beta"}},
		ShortRosters:          []shortRosterJSON{{namedJSON{2, "b", "Beta"}, 0}},
		MinRoster:             5,
		MatchdaysWithoutDates: []int{2},
		ResultsMissing:        []openMatchJSON{{1, "Alpha", "Beta", 1, "regular"}},
		Unpublished:           []openMatchJSON{{2, "Beta", "Alpha", 1, "regular"}},
		OpenMessages:          []openMessageJSON{{1, "Lena", "team"}},
		UnpaidFees:            []unpaidFeeJSON{{namedJSON{2, "b", "Beta"}, "open", true}},
		FeeDueOn:              new("2026-09-01"),
	}
	if got.Season == nil || got.Season.ID != 1 {
		t.Fatalf("season = %+v, want the current one", got.Season)
	}
	got.Season = nil
	if g, w := mustJSON(t, got), mustJSON(t, want); g != w {
		t.Fatalf("overview =\n%s\nwant\n%s", g, w)
	}

	// Another season by ?season=.
	got = decode[adminOverviewResponse](t, get(t, a, "/api/admin/overview?season=2", c...).Body.Bytes())
	if got.Season.ID != 2 || len(got.TeamsWithoutLogo) != 1 || got.ShortRosters[0].Players != 1 || len(got.MatchdaysWithoutDates) != 1 {
		t.Fatalf("season 2 overview = %+v", got)
	}
	wantStatus(t, get(t, a, "/api/admin/overview?season=9", c...), http.StatusNotFound, "not_found")
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
