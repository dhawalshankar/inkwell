package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type scheduleTestTeam struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Division int    `json:"division"`
}

type scheduleTestMatch struct {
	ID          int64            `json:"id"`
	Stage       string           `json:"stage"`
	StageLabel  *string          `json:"stageLabel"`
	MatchdayID  *int64           `json:"matchdayId"`
	MatchdayNo  *int             `json:"matchdayNo"`
	TeamA       scheduleTestTeam `json:"teamA"`
	TeamB       scheduleTestTeam `json:"teamB"`
	ScheduledAt *string          `json:"scheduledAt"`
	MatchDate   *string          `json:"matchDate"`
	StreamURL   *string          `json:"streamUrl"`
	Featured    bool             `json:"featured"`
	BlindMode   bool             `json:"blindMode"`
	Judge       *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"judge"`
	Streamer *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"streamer"`
	Imported bool `json:"imported"`
	Official bool `json:"official"`
	Games    int  `json:"games"`
	Decks    int  `json:"decks"`
}

type scheduleTestList struct {
	Season *struct {
		ID int64 `json:"id"`
	} `json:"season"`
	Seasons   []any               `json:"seasons"`
	Matchdays []map[string]any    `json:"matchdays"`
	Teams     []scheduleTestTeam  `json:"teams"`
	Matches   []scheduleTestMatch `json:"matches"`
	Judges    []map[string]any    `json:"judges"`
	Streamers []map[string]any    `json:"streamers"`
}

type scheduleTestPlan struct {
	Matches []struct {
		MatchdayNo int              `json:"matchdayNo"`
		TeamA      scheduleTestTeam `json:"teamA"`
		TeamB      scheduleTestTeam `json:"teamB"`
	} `json:"matches"`
	Unplaced []any `json:"unplaced"`
	Skipped  int   `json:"skipped"`
	Applied  bool  `json:"applied"`
}

// scheduleSeason is season 1 (current) with matchdays 1–3 (ids 11–13), Div 1
// with Alpha, Beta, Gamma, Delta (ids 1–4), Div 2 with Epsilon and the
// qualifier Quali, plus a judge account and a streamer profile (id 7).
func scheduleSeason(t *testing.T) (*API, []string, int64) {
	t.Helper()
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	judge, _ := loggedIn(t, s, "judge@example.org", "judge")
	exec(t, s, `INSERT INTO streamers (id, slug, name, created_at) VALUES (7, 'sina', 'Sina Stream', '2026-09-01T00:00:00Z');
		INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 3', 1), (2, 'Saison 2', 0);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
			(11, 1, 1, '2026-09-07', '2026-09-20'), (12, 1, 2, '2026-09-21', '2026-10-04'), (13, 1, 3, '2026-10-05', '2026-10-18');
		INSERT INTO teams (id, slug, name, sort_order) VALUES (1, 'alpha', 'Alpha', 1), (2, 'beta', 'Beta', 2), (3, 'gamma', 'Gamma', 3),
			(4, 'delta', 'Delta', 4), (5, 'epsilon', 'Epsilon', 0), (6, 'quali', 'Quali', 0);
		INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES
			(1, 1, 1, 0), (1, 2, 1, 0), (1, 3, 1, 0), (1, 4, 1, 0), (1, 5, 2, 0), (1, 6, 2, 1)`)
	return a, []string{"Cookie", cookie + "=" + session}, judge.ID
}

func TestAdminScheduleOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/schedule"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/schedule", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":1}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func TestAdminScheduleCreateEditDelete(t *testing.T) {
	a, c, judge := scheduleSeason(t)

	list := decode[scheduleTestList](t, get(t, a, "/api/admin/schedule", c...).Body.Bytes())
	if list.Season == nil || list.Season.ID != 1 || len(list.Seasons) != 2 || len(list.Matchdays) != 3 || len(list.Teams) != 5 ||
		len(list.Matches) != 0 || len(list.Judges) != 1 || len(list.Streamers) != 1 {
		t.Fatalf("empty schedule = %+v", list)
	}

	// The form's German local time is stored in UTC.
	rec := post(t, a, "/api/admin/schedule", `{"season":1,"matchday":11,"teamA":1,"teamB":2,"scheduledAt":"2026-09-10T19:30","streamUrl":"https://twitch.tv/liga","vodUrl":"","blindMode":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	m := decode[scheduleTestMatch](t, rec.Body.Bytes())
	if *m.ScheduledAt != "2026-09-10T17:30:00Z" || *m.MatchDate != "2026-09-10T19:30" || *m.MatchdayNo != 1 || m.TeamA.Name != "Alpha" ||
		*m.StreamURL != "https://twitch.tv/liga" || !m.BlindMode || m.Judge != nil || m.Imported {
		t.Fatalf("created = %+v", m)
	}

	for _, tc := range []struct {
		body, code, field, msg string
	}{
		{`{"season":1,"matchday":11,"teamA":2,"teamB":1}`, "conflict", "teamB", "Paarung"},
		{`{"season":1,"matchday":11,"teamA":1,"teamB":3}`, "conflict", "teamA", "Alpha spielt an diesem Spieltag schon"},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":5}`, "bad_request", "teamB", "Spielklasse"},
		{`{"season":1,"matchday":12,"teamA":5,"teamB":6}`, "bad_request", "teamB", "Quali"},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":1}`, "bad_request", "teamB", ""},
		{`{"season":1,"matchday":12,"teamA":1}`, "bad_request", "teamB", ""},
		{`{"season":1,"teamA":1,"teamB":3}`, "bad_request", "matchday", ""},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":3,"scheduledAt":"2026-09-10T19:30"}`, "bad_request", "scheduledAt", "Zeitraum"},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":3,"scheduledAt":"10.09.2026"}`, "bad_request", "scheduledAt", ""},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":3,"streamUrl":"http://twitch.tv/x"}`, "bad_request", "streamUrl", "https"},
		{`{"season":1,"matchday":12,"teamA":1,"teamB":3,"vodUrl":"youtube"}`, "bad_request", "vodUrl", "https"},
		{`{"season":2,"matchday":12,"teamA":1,"teamB":3}`, "bad_request", "matchday", ""},
		{`{"season":9,"matchday":12,"teamA":1,"teamB":3}`, "not_found", "", ""},
	} {
		rec := post(t, a, "/api/admin/schedule", tc.body, c...)
		body := rec.Body.String()
		if !strings.Contains(body, `"code":"`+tc.code+`"`) || tc.field != "" && !strings.Contains(body, `"field":"`+tc.field+`"`) || !strings.Contains(body, tc.msg) {
			t.Errorf("%s = %d %s, want %s on %q (%q)", tc.body, rec.Code, body, tc.code, tc.field, tc.msg)
		}
	}

	// An edit assigns the judge and moves the date; only judges can judge.
	path := fmt.Sprintf("/api/admin/schedule/%d", m.ID)
	rec = post(t, a, path, `{"season":1,"matchday":11,"teamA":2,"teamB":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	rec = post(t, a, path, fmt.Sprintf(`{"matchday":11,"teamA":2,"teamB":1,"scheduledAt":"2026-09-11T19:30:00+02:00","featured":true,"judge":%d}`, judge), c...)
	wantStatus(t, rec, http.StatusOK, "")
	m = decode[scheduleTestMatch](t, rec.Body.Bytes())
	if m.TeamA.Name != "Beta" || *m.ScheduledAt != "2026-09-11T17:30:00Z" || !m.Featured || m.BlindMode || m.StreamURL != nil ||
		m.Judge == nil || m.Judge.Name != "Name judge@example.org" {
		t.Fatalf("edited = %+v", m)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "match.update" || *e.Target != "Saison 3, Spieltag 1: Beta – Alpha" ||
		string(e.Detail) != `{"from":{"featured":false,"judge":"–","scheduledAt":"–"},"to":{"featured":true,"judge":"Name judge@example.org","scheduledAt":"2026-09-11T17:30:00Z"}}` {
		t.Fatalf("audit = %s %s %s", e.Action, *e.Target, e.Detail)
	}
	rec = post(t, a, path, `{"matchday":11,"teamA":2,"teamB":1,"judge":1}`, c...)
	if wantStatus(t, rec, http.StatusBadRequest, "bad_request"); !strings.Contains(rec.Body.String(), `"field":"judge"`) {
		t.Fatalf("admin as judge = %s", rec.Body)
	}
	wantStatus(t, post(t, a, "/api/admin/schedule/999", `{"matchday":11,"teamA":2,"teamB":1}`, c...), http.StatusNotFound, "not_found")

	// Results lock the teams and keep the match.
	exec(t, a.store, fmt.Sprintf(`INSERT INTO pairings (match_id, table_no) VALUES (%d, 1);
		INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES (%d, 1, 1, 1, 'a');
		INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (90, 1, 'final', 1, 2)`, m.ID, m.ID))
	rec = post(t, a, path, `{"matchday":11,"teamA":3,"teamB":1}`, c...)
	if wantStatus(t, rec, http.StatusConflict, "conflict"); !strings.Contains(rec.Body.String(), `"field":"teamA"`) {
		t.Fatalf("team change with games = %s", rec.Body)
	}
	wantStatus(t, post(t, a, path+"/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/schedule/90", `{"matchday":11,"teamA":1,"teamB":2}`, c...), http.StatusConflict, "conflict")

	list = decode[scheduleTestList](t, get(t, a, "/api/admin/schedule?season=1", c...).Body.Bytes())
	if len(list.Matches) != 2 || list.Matches[0].Games != 1 || list.Matches[1].Stage != "final" || *list.Matches[1].StageLabel != "Finale" ||
		list.Matches[1].MatchdayID != nil {
		t.Fatalf("list = %+v", list.Matches)
	}

	rec = post(t, a, "/api/admin/schedule", `{"season":1,"matchday":12,"teamA":3,"teamB":4}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	other := decode[scheduleTestMatch](t, rec.Body.Bytes())
	exec(t, a.store, fmt.Sprintf("UPDATE matches SET score_a = 6, score_b = 0 WHERE id = %d", other.ID))
	rec = post(t, a, fmt.Sprintf("/api/admin/schedule/%d/delete", other.ID), `{}`, c...)
	if wantStatus(t, rec, http.StatusConflict, "conflict"); !strings.Contains(rec.Body.String(), "schon ein Ergebnis") {
		t.Fatalf("delete with an official score = %s", rec.Body)
	}
	list = decode[scheduleTestList](t, get(t, a, "/api/admin/schedule?season=1", c...).Body.Bytes())
	if !list.Matches[1].Official || list.Matches[0].Official {
		t.Fatalf("official = %+v", list.Matches)
	}
	exec(t, a.store, fmt.Sprintf("UPDATE matches SET score_a = NULL, score_b = NULL WHERE id = %d", other.ID))
	if rec := post(t, a, fmt.Sprintf("/api/admin/schedule/%d/delete", other.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, get(t, a, "/api/admin/schedule?season=9", c...), http.StatusNotFound, "not_found")
}

func TestAdminScheduleGenerate(t *testing.T) {
	a, c, _ := scheduleSeason(t)
	rec := post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":1,"dryRun":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	plan := decode[scheduleTestPlan](t, rec.Body.Bytes())
	if len(plan.Matches) != 6 || plan.Applied || plan.Matches[0].MatchdayNo != 1 || plan.Matches[0].TeamA.Name != "Alpha" {
		t.Fatalf("dry run = %+v", plan)
	}
	if list := decode[scheduleTestList](t, get(t, a, "/api/admin/schedule", c...).Body.Bytes()); len(list.Matches) != 0 {
		t.Fatalf("dry run wrote %d matches", len(list.Matches))
	}

	plan = decode[scheduleTestPlan](t, post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":1}`, c...).Body.Bytes())
	if len(plan.Matches) != 6 || !plan.Applied {
		t.Fatalf("apply = %+v", plan)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "schedule.generate" || *e.Target != "Saison 3, Division 1" {
		t.Fatalf("audit = %s %s", e.Action, *e.Target)
	}
	plan = decode[scheduleTestPlan](t, post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":1}`, c...).Body.Bytes())
	if len(plan.Matches) != 0 || plan.Skipped != 6 || len(plan.Unplaced) != 0 {
		t.Fatalf("second run = %+v", plan)
	}

	// Div 2 has one team besides its qualifier.
	rec = post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":2,"dryRun":true}`, c...)
	if wantStatus(t, rec, http.StatusConflict, "conflict"); !strings.Contains(rec.Body.String(), `"field":"division"`) {
		t.Fatalf("too few teams = %s", rec.Body)
	}
	exec(t, a.store, `DELETE FROM matches; DELETE FROM matchdays WHERE id = 13`)
	rec = post(t, a, "/api/admin/schedule/generate", `{"season":1,"division":1,"dryRun":true}`, c...)
	if wantStatus(t, rec, http.StatusConflict, "conflict"); !strings.Contains(rec.Body.String(), "braucht 3 Spieltage, die Saison hat 2") {
		t.Fatalf("too few matchdays = %s", rec.Body)
	}
	wantStatus(t, post(t, a, "/api/admin/schedule/generate", `{"season":9,"division":1,"dryRun":true}`, c...), http.StatusNotFound, "not_found")
}

func scheduleStreamChannel(t *testing.T, a *API, c []string, matchID int64) (streamer string, channel *string) {
	t.Helper()
	list := decode[adminStreamsResp](t, get(t, a, "/api/admin/streams?season=1", c...).Body.Bytes())
	for _, s := range list.Streams {
		if s.MatchID == matchID {
			return s.Streamer.Slug, s.Channel
		}
	}
	return "", nil
}

func TestAdminScheduleStreamer(t *testing.T) {
	a, c, _ := scheduleSeason(t)
	list := decode[scheduleTestList](t, get(t, a, "/api/admin/schedule", c...).Body.Bytes())
	if len(list.Streamers) != 1 || list.Streamers[0]["id"] != float64(7) || list.Streamers[0]["name"] != "Sina Stream" {
		t.Fatalf("streamers = %v", list.Streamers)
	}
	rec := post(t, a, "/api/admin/schedule", `{"season":1,"matchday":11,"teamA":1,"teamB":2,"streamer":7}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	m := decode[scheduleTestMatch](t, rec.Body.Bytes())
	if m.Streamer == nil || m.Streamer.ID != 7 || m.Streamer.Name != "Sina Stream" {
		t.Fatalf("created = %+v", m.Streamer)
	}
	if slug, channel := scheduleStreamChannel(t, a, c, m.ID); slug != "sina" || channel != nil {
		t.Fatalf("stream = %s %v", slug, channel)
	}
	exec(t, a.store, fmt.Sprintf("UPDATE streams SET channel = 'ltd2' WHERE match_id = %d", m.ID))

	path := fmt.Sprintf("/api/admin/schedule/%d", m.ID)
	rec = post(t, a, path, `{"matchday":11,"teamA":1,"teamB":2,"streamer":99}`, c...)
	if wantStatus(t, rec, http.StatusBadRequest, "bad_request"); !strings.Contains(rec.Body.String(), `"field":"streamer"`) {
		t.Fatal(rec.Body)
	}
	exec(t, a.store, "INSERT INTO streamers (id, slug, name, created_at) VALUES (8, 'tom', 'Tom', '2026-09-01T00:00:00Z')")
	rec = post(t, a, path, `{"matchday":11,"teamA":1,"teamB":2,"streamer":8}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[scheduleTestMatch](t, rec.Body.Bytes()); m.Streamer == nil || m.Streamer.Name != "Tom" {
		t.Fatalf("reassigned = %+v", m.Streamer)
	}
	if slug, channel := scheduleStreamChannel(t, a, c, m.ID); slug != "tom" || channel == nil || *channel != "ltd2" {
		t.Fatalf("stream after reassigning = %s %v", slug, channel)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	actions := audit.Entries[0].Action + " " + audit.Entries[1].Action
	if !strings.Contains(actions, "stream.assign") || !strings.Contains(actions, "match.update") {
		t.Fatalf("audit = %s", actions)
	}
	rec = post(t, a, path, `{"matchday":11,"teamA":1,"teamB":2}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[scheduleTestMatch](t, rec.Body.Bytes()); m.Streamer != nil {
		t.Fatalf("unassigned = %+v", m.Streamer)
	}
	if slug, _ := scheduleStreamChannel(t, a, c, m.ID); slug != "" {
		t.Fatalf("stream left after unassigning: %s", slug)
	}
}
