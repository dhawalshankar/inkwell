package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// resultFixture is one season with three teams: match 1 (A–B) on a matchday
// that has ended, match 2 a final (A–B) and match 3 (B–C) on a matchday still
// to come. A's roster is players 1–4 (4 a sub), B's 5–8, C's 9. Match 1 has a
// deck per team, match 2 one for A.
const resultFixture = `
	INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1), (2, 'Saison 2', '2025-09-01', 0);
	INSERT INTO teams (id, slug, name) VALUES (1, 'drachen', 'Drachen'), (2, 'eulen', 'Eulen'), (3, 'falken', 'Falken');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1);
	INSERT INTO players (id, slug, name) VALUES
		(1, 'ada', 'Ada'), (2, 'bo', 'Bo'), (3, 'cem', 'Cem'), (4, 'dana', 'Dana'),
		(5, 'eli', 'Eli'), (6, 'fe', 'Fe'), (7, 'gus', 'Gus'), (8, 'hal', 'Hal'), (9, 'ivo', 'Ivo');
	INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
		(1, 1, 1, 'captain'), (1, 2, 1, 'player'), (1, 3, 1, 'player'), (1, 4, 1, 'sub'),
		(1, 5, 2, 'captain'), (1, 6, 2, 'player'), (1, 7, 2, 'player'), (1, 8, 2, 'sub'), (1, 9, 3, 'captain');
	INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (1, 1, 1, '2026-09-07', '2026-09-20'), (2, 1, 2, '2099-01-01', '2099-01-14');
	INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
		(1, 1, 1, 'regular', 1, 2, '2026-09-10T17:30:00Z'),
		(2, 1, NULL, 'final', 1, 2, '2026-12-01T18:30:00Z'),
		(3, 1, 2, 'regular', 2, 3, '2099-01-05T18:30:00Z');
	INSERT INTO deck_submissions (id, match_id, team_id, slot, player_id, inks, list) VALUES
		(1, 1, 1, 1, 1, 'amber_steel', '4 X'), (2, 1, 2, 1, 5, 'ruby', '4 Y'), (3, 2, 1, 1, 1, 'amber', '4 Z');`

func resultSetup(t *testing.T) (*API, []string, int64) {
	t.Helper()
	a, s := newTestAPI(t)
	acc, session := loggedIn(t, s, "admin@example.org", "admin")
	exec(t, s, resultFixture)
	a.now = func() time.Time { return time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC) }
	return a, []string{"Cookie", cookie + "=" + session}, acc.ID
}

// A full result for match 1: 4:2 for A, table 3 with an overtime draw and a decided game.
const fullResult = `{"tables":[
	{"tableNo":1,"playerA":1,"playerB":5,"inkA":"steel_amber","inkB":"ruby","deckA":1,"deckB":2,
	 "games":[{"gameNo":1,"winner":"a","aOnPlay":true},{"gameNo":2,"winner":"a"}]},
	{"tableNo":2,"playerA":2,"playerB":6,"inkA":"emerald","inkB":"sapphire_amethyst",
	 "games":[{"gameNo":1,"winner":"b"},{"gameNo":2,"winner":"a","awarded":true}]},
	{"tableNo":3,"playerA":4,"playerB":8,"inkA":null,"inkB":null,
	 "games":[{"gameNo":1,"winner":"a","overtime":true},{"gameNo":2,"winner":"draw","overtime":true}]}
	],"scoreA":null,"scoreB":null,"complete":true}`

type resultJSONForTest struct {
	ID        int64 `json:"id"`
	Published bool  `json:"published"`
	HasResult bool  `json:"hasResult"`
	IsLive    bool  `json:"isLive"`
	Knockout  bool  `json:"knockout"`
	ScoreA    *int  `json:"scoreA"`
	ScoreB    *int  `json:"scoreB"`
	Imported  bool  `json:"imported"`
	TeamA     struct {
		Name    string `json:"name"`
		Players []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"players"`
	} `json:"teamA"`
	Tables []struct {
		TableNo int     `json:"tableNo"`
		PlayerA *int64  `json:"playerA"`
		InkA    *string `json:"inkA"`
		InkB    *string `json:"inkB"`
		DeckA   *int64  `json:"deckA"`
		Games   []struct {
			GameNo   int    `json:"gameNo"`
			Winner   string `json:"winner"`
			Overtime bool   `json:"overtime"`
			Awarded  bool   `json:"awarded"`
			AOnPlay  *bool  `json:"aOnPlay"`
		} `json:"games"`
	} `json:"tables"`
	Decks struct {
		A []struct {
			ID       int64  `json:"id"`
			PlayerID int64  `json:"playerId"`
			Inks     string `json:"inks"`
		} `json:"a"`
		B []struct {
			ID int64 `json:"id"`
		} `json:"b"`
	} `json:"decks"`
}

func TestAdminResultsOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/results"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/results/1", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/results/1/publish", `{"published":true}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

type resultListForTest struct {
	Status  string `json:"status"`
	Counts  struct{ Open, Unpublished, All int }
	Matches []struct {
		ID         int64   `json:"id"`
		Todo       *string `json:"todo"`
		GamesA     int     `json:"gamesA"`
		GamesB     int     `json:"gamesB"`
		StageLabel *string `json:"stageLabel"`
		MatchdayNo *int    `json:"matchdayNo"`
	} `json:"matches"`
}

func listIDs(l resultListForTest) string {
	ids := make([]string, len(l.Matches))
	for i, m := range l.Matches {
		ids[i] = fmt.Sprint(m.ID)
	}
	return strings.Join(ids, ",")
}

func TestAdminResultsList(t *testing.T) {
	a, c, _ := resultSetup(t)
	// Match 3 has a result but isn't published; 1 is open (its matchday has
	// ended); 2 is scheduled after now and not open yet.
	exec(t, a.store, `INSERT INTO pairings (match_id, table_no) VALUES (3, 1);
		INSERT INTO games (match_id, table_no, game_no, winner) VALUES (3, 1, 1, 'b'), (3, 1, 2, 'b');
		UPDATE matches SET has_result = 1 WHERE id = 3`)

	l := decode[resultListForTest](t, get(t, a, "/api/admin/results", c...).Body.Bytes())
	if l.Status != "alle" || listIDs(l) != "1,3,2" || l.Counts.Open != 1 || l.Counts.Unpublished != 1 || l.Counts.All != 3 {
		t.Fatalf("list = %+v", l)
	}
	if m := l.Matches[1]; *m.Todo != "unpublished" || m.GamesA != 0 || m.GamesB != 2 || *m.MatchdayNo != 2 {
		t.Fatalf("match 3 = %+v", m)
	}
	if m := l.Matches[2]; m.Todo != nil || *m.StageLabel != "Finale" {
		t.Fatalf("match 2 = %+v", m)
	}
	if l := decode[resultListForTest](t, get(t, a, "/api/admin/results?status=offen", c...).Body.Bytes()); listIDs(l) != "1" {
		t.Fatalf("offen = %s", listIDs(l))
	}
	if l := decode[resultListForTest](t, get(t, a, "/api/admin/results?season=1&status=unveroeffentlicht", c...).Body.Bytes()); listIDs(l) != "3" {
		t.Fatalf("unveroeffentlicht = %s", listIDs(l))
	}
	// Once the final's time has passed, it is open too, ordered by date.
	exec(t, a.store, "UPDATE matches SET scheduled_at = '2026-11-08T11:00:00Z' WHERE id = 2")
	if l := decode[resultListForTest](t, get(t, a, "/api/admin/results", c...).Body.Bytes()); listIDs(l) != "1,2,3" {
		t.Fatalf("after the final = %s", listIDs(l))
	}
	wantStatus(t, get(t, a, "/api/admin/results?status=fertig", c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, get(t, a, "/api/admin/results?season=9", c...), http.StatusNotFound, "not_found")
	if l := decode[resultListForTest](t, get(t, a, "/api/admin/results?season=2", c...).Body.Bytes()); len(l.Matches) != 0 {
		t.Fatalf("empty season = %+v", l)
	}
}

func TestAdminResultDetail(t *testing.T) {
	a, c, _ := resultSetup(t)
	m := decode[resultJSONForTest](t, get(t, a, "/api/admin/results/1", c...).Body.Bytes())
	if m.TeamA.Name != "Drachen" || len(m.TeamA.Players) != 4 || m.TeamA.Players[3].Name != "Dana" || m.TeamA.Players[3].Role != "sub" ||
		len(m.Tables) != 0 || m.Knockout || len(m.Decks.A) != 1 || m.Decks.A[0].Inks != "amber_steel" || m.Decks.A[0].PlayerID != 1 || len(m.Decks.B) != 1 {
		t.Fatalf("detail = %+v", m)
	}
	if m := decode[resultJSONForTest](t, get(t, a, "/api/admin/results/2", c...).Body.Bytes()); !m.Knockout {
		t.Fatalf("final = %+v", m)
	}
	wantStatus(t, get(t, a, "/api/admin/results/99", c...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, a, "/api/admin/results/x", c...), http.StatusNotFound, "not_found")
}

func TestAdminResultSaveThenPublish(t *testing.T) {
	a, c, admin := resultSetup(t)
	rec := post(t, a, "/api/admin/results/1", fullResult, c...)
	wantStatus(t, rec, http.StatusOK, "")
	m := decode[resultJSONForTest](t, rec.Body.Bytes())
	if !m.HasResult || m.Published || len(m.Tables) != 3 || *m.Tables[0].InkA != "amber_steel" || *m.Tables[1].InkB != "amethyst_sapphire" ||
		*m.Tables[0].DeckA != 1 || m.Tables[2].InkA != nil || len(m.Tables[2].Games) != 2 || m.Tables[2].Games[1].Winner != "draw" ||
		!*m.Tables[0].Games[0].AOnPlay || m.Tables[0].Games[1].AOnPlay != nil || !m.Tables[1].Games[1].Awarded {
		t.Fatalf("saved = %+v", m)
	}
	edited := sqlString(t, a.store, "SELECT edited_at FROM matches WHERE id = 1")
	recorded := sqlString(t, a.store, "SELECT min(recorded_at) || ' ' || count(*) FROM games WHERE match_id = 1 AND recorded_by = "+fmt.Sprint(admin))
	if edited == "" || !strings.HasSuffix(recorded, " 6") {
		t.Fatalf("edited_at %q, recorded %q", edited, recorded)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "match.result" || *e.Target != "Saison 3, Spieltag 1: Drachen – Eulen" ||
		string(e.Detail) != `{"from":{"complete":false,"score":"–","tables":0},"to":{"complete":true,"score":"4:1","tables":3}}` {
		t.Fatalf("audit = %s %s %s", e.Action, *e.Target, e.Detail)
	}

	// Not public before it's published.
	pub := getJSON[matchDetailResponse](t, a, "/api/public/match/1")
	if pub.ScoreA != nil || len(pub.Tables) != 0 || pub.Status != "pending" {
		t.Fatalf("public before publish = %+v", pub)
	}
	wantStatus(t, post(t, a, "/api/admin/results/1/publish", `{"published":true}`, c...), http.StatusOK, "")
	pub = getJSON[matchDetailResponse](t, a, "/api/public/match/1")
	if pub.ScoreA == nil || *pub.ScoreA != 4 || *pub.ScoreB != 1 || len(pub.Tables) != 3 || pub.Status != "finished" || pub.Tables[2].Games[1].Winner != "D" {
		t.Fatalf("public after publish = %+v", pub)
	}
	audit = decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	if e := audit.Entries[0]; e.Action != "match.publish" {
		t.Fatalf("audit = %s", e.Action)
	}
	// A published result stays complete until it's taken back.
	wantStatus(t, post(t, a, "/api/admin/results/1", strings.Replace(fullResult, `"complete":true`, `"complete":false`, 1), c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/results/1/publish", `{"published":false}`, c...), http.StatusOK, "")
	if pub := getJSON[matchDetailResponse](t, a, "/api/public/match/1"); pub.ScoreA != nil {
		t.Fatalf("public after unpublish = %+v", pub)
	}
}

func TestAdminResultSaveReplacesTables(t *testing.T) {
	a, c, _ := resultSetup(t)
	wantStatus(t, post(t, a, "/api/admin/results/1", fullResult, c...), http.StatusOK, "")
	rec := post(t, a, "/api/admin/results/1", `{"tables":[{"tableNo":2,"playerA":3,"playerB":7,"games":[{"gameNo":1,"winner":"b"}]}],"scoreA":3,"scoreB":3,"complete":false}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	m := decode[resultJSONForTest](t, rec.Body.Bytes())
	if len(m.Tables) != 1 || m.Tables[0].TableNo != 2 || *m.Tables[0].PlayerA != 3 || len(m.Tables[0].Games) != 1 || m.HasResult || *m.ScoreA != 3 {
		t.Fatalf("replaced = %+v", m)
	}
	if games := sqlString(t, a.store, "SELECT count(*) FROM games WHERE match_id = 1"); games != "1" {
		t.Fatalf("games = %s", games)
	}
	// An empty save clears the tables.
	rec = post(t, a, "/api/admin/results/1", `{"tables":[],"complete":false}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[resultJSONForTest](t, rec.Body.Bytes()); len(m.Tables) != 0 || m.ScoreA != nil {
		t.Fatalf("cleared = %+v", m)
	}
}

func TestAdminResultValidation(t *testing.T) {
	a, c, _ := resultSetup(t)
	table := func(no int, extra string) string {
		return fmt.Sprintf(`{"tableNo":%d,"playerA":%d,"playerB":%d,"games":[{"gameNo":1,"winner":"a"},{"gameNo":2,"winner":"b"}]%s}`, no, no, no+4, extra)
	}
	body := func(tables ...string) string { return `{"tables":[` + strings.Join(tables, ",") + `],"complete":true}` }
	for _, tc := range []struct {
		name, path, body, field string
	}{
		{"table number 0", "1", body(`{"tableNo":0,"games":[]}`), "tables.0.tableNo"},
		{"table twice", "1", body(table(1, ""), table(1, "")), "tables.1.tableNo"},
		{"decider in a regular match", "1", body(table(1, ""), table(2, ""), table(3, ""), `{"tableNo":4,"games":[{"gameNo":1,"winner":"a"}]}`), "tables.3.tableNo"},
		{"player of the other team", "1", body(`{"tableNo":1,"playerA":5,"games":[]}`), "tables.0.playerA"},
		{"player of another team", "1", body(`{"tableNo":1,"playerB":9,"games":[]}`), "tables.0.playerB"},
		{"player at two tables", "1", body(table(1, ""), `{"tableNo":2,"playerA":1,"games":[]}`), "tables.1.playerA"},
		{"unknown ink", "1", body(`{"tableNo":1,"inkA":"gold","games":[]}`), "tables.0.inkA"},
		{"three inks", "1", body(`{"tableNo":1,"inkB":"amber_ruby_steel","games":[]}`), "tables.0.inkB"},
		{"empty ink", "1", body(`{"tableNo":1,"inkB":"","games":[]}`), "tables.0.inkB"},
		{"deck of the other team", "1", body(`{"tableNo":1,"deckA":2,"games":[]}`), "tables.0.deckA"},
		{"deck of another match", "1", body(`{"tableNo":1,"deckA":3,"games":[]}`), "tables.0.deckA"},
		{"deck of another player", "1", body(`{"tableNo":1,"playerA":2,"deckA":1,"games":[]}`), "tables.0.deckA"},
		{"deck of another player on side B", "1", body(`{"tableNo":1,"playerB":6,"deckB":2,"games":[]}`), "tables.0.deckB"},
		{"game 2 without game 1", "1", body(`{"tableNo":1,"games":[{"gameNo":2,"winner":"a"}]}`), "tables.0.games.0.gameNo"},
		{"game 3", "1", body(`{"tableNo":1,"games":[{"gameNo":1,"winner":"a"},{"gameNo":2,"winner":"a"},{"gameNo":3,"winner":"a"}]}`), "tables.0.games.2.gameNo"},
		{"unknown winner", "1", body(`{"tableNo":1,"games":[{"gameNo":1,"winner":"x"}]}`), "tables.0.games.0.winner"},
		{"draw without overtime", "1", body(table(1, ""), `{"tableNo":2,"games":[{"gameNo":1,"winner":"a"},{"gameNo":2,"winner":"draw"}]}`), "tables.1.games.1.winner"},
		{"one score only", "1", `{"tables":[],"scoreA":3,"complete":true}`, "scoreB"},
		{"score too high", "1", `{"tables":[],"scoreA":100,"scoreB":0,"complete":true}`, "scoreA"},
		{"negative score", "1", `{"tables":[],"scoreA":3,"scoreB":-1,"complete":true}`, "scoreB"},
		{"decider while not level", "2", body(table(1, ""), table(2, ""), `{"tableNo":3,"games":[{"gameNo":1,"winner":"a"}]}`, `{"tableNo":4,"games":[{"gameNo":1,"winner":"b"}]}`), "tables.3.tableNo"},
		{"decider without table 3", "2", body(table(1, ""), table(2, ""), `{"tableNo":4,"games":[{"gameNo":1,"winner":"b"}]}`), "tables.2.tableNo"},
		{"decider with two games", "2", body(table(1, ""), table(2, ""), table(3, ""), `{"tableNo":4,"games":[{"gameNo":1,"winner":"draw","overtime":true},{"gameNo":2,"winner":"a"}]}`), "tables.3.games.1.gameNo"},
		{"second decider after a won one", "2", body(table(1, ""), table(2, ""), table(3, ""), `{"tableNo":4,"games":[{"gameNo":1,"winner":"a"}]}`, `{"tableNo":5,"games":[{"gameNo":1,"winner":"a"}]}`), "tables.4.tableNo"},
		{"knockout without a winner", "2", body(table(1, ""), table(2, ""), table(3, "")), "complete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(t, a, "/api/admin/results/"+tc.path, tc.body, c...)
			wantStatus(t, rec, http.StatusBadRequest, "bad_request")
			var e struct{ Error Error }
			if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Error.Field != tc.field || e.Error.Message == "" {
				t.Fatalf("error = %s, want field %s", rec.Body, tc.field)
			}
		})
	}
	wantStatus(t, post(t, a, "/api/admin/results/99", body(), c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/results/1", `{"tables":`, c...), http.StatusBadRequest, "bad_request")
}

func TestAdminResultDeciders(t *testing.T) {
	a, c, _ := resultSetup(t)
	level := `{"tableNo":1,"playerA":1,"playerB":5,"deckA":3,"games":[{"gameNo":1,"winner":"a"},{"gameNo":2,"winner":"b"}]},
		{"tableNo":2,"games":[{"gameNo":1,"winner":"a"},{"gameNo":2,"winner":"b"}]},
		{"tableNo":3,"games":[{"gameNo":1,"winner":"draw","overtime":true}]}`
	// Level after three tables: a decider, drawn, then another one that's won.
	rec := post(t, a, "/api/admin/results/2", `{"tables":[`+level+`,
		{"tableNo":4,"playerA":1,"playerB":6,"games":[{"gameNo":1,"winner":"draw","overtime":true}]},
		{"tableNo":5,"playerA":2,"playerB":5,"games":[{"gameNo":1,"winner":"b"}]}],"complete":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[resultJSONForTest](t, rec.Body.Bytes()); len(m.Tables) != 5 || !m.HasResult {
		t.Fatalf("deciders = %+v", m)
	}
	// An official score can settle a knockout match the games leave level.
	wantStatus(t, post(t, a, "/api/admin/results/2", `{"tables":[`+level+`],"scoreA":3,"scoreB":0,"complete":true}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/results/2", `{"tables":[`+level+`],"scoreA":2,"scoreB":2,"complete":true}`, c...), http.StatusBadRequest, "bad_request")
	// Unfinished, it may stay level.
	wantStatus(t, post(t, a, "/api/admin/results/2", `{"tables":[`+level+`],"complete":false}`, c...), http.StatusOK, "")
}

func TestAdminResultLivePublishReset(t *testing.T) {
	a, c, _ := resultSetup(t)
	// Publishing needs a result or the match running.
	wantStatus(t, post(t, a, "/api/admin/results/1/publish", `{"published":true}`, c...), http.StatusConflict, "conflict")
	rec := post(t, a, "/api/admin/results/1/live", `{"live":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[resultJSONForTest](t, rec.Body.Bytes()); !m.IsLive {
		t.Fatalf("live = %+v", m)
	}
	wantStatus(t, post(t, a, "/api/admin/results/1/publish", `{"published":true}`, c...), http.StatusOK, "")
	// While live, tables show as they are entered.
	wantStatus(t, post(t, a, "/api/admin/results/1", `{"tables":[{"tableNo":1,"playerA":1,"playerB":5,"games":[{"gameNo":1,"winner":"a"}]}],"complete":false}`, c...), http.StatusOK, "")
	if pub := getJSON[matchDetailResponse](t, a, "/api/public/match/1"); !pub.IsLive || len(pub.Tables) != 1 || *pub.ScoreA != 1 {
		t.Fatalf("public live = %+v", pub)
	}
	// Completing ends live; a match with a result can't go live.
	rec = post(t, a, "/api/admin/results/1", fullResult, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[resultJSONForTest](t, rec.Body.Bytes()); m.IsLive || !m.HasResult || !m.Published {
		t.Fatalf("completed = %+v", m)
	}
	wantStatus(t, post(t, a, "/api/admin/results/1/live", `{"live":true}`, c...), http.StatusConflict, "conflict")

	// Reset takes everything back.
	exec(t, a.store, "UPDATE matches SET edited_at = NULL WHERE id = 1")
	rec = post(t, a, "/api/admin/results/1/reset", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[resultJSONForTest](t, rec.Body.Bytes()); m.IsLive || m.HasResult || m.Published || len(m.Tables) != 0 || m.ScoreA != nil {
		t.Fatalf("reset = %+v", m)
	}
	if got := sqlString(t, a.store, "SELECT (edited_at IS NOT NULL) || ' ' || (SELECT count(*) FROM deck_submissions WHERE match_id = 1) FROM matches WHERE id = 1"); got != "1 2" {
		t.Fatalf("edited, decks = %s", got)
	}
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	actions := []string{}
	for _, e := range audit.Entries {
		actions = append(actions, e.Action)
	}
	if got := strings.Join(actions[:5], " "); got != "match.reset match.result match.result match.publish match.live" {
		t.Fatalf("audit = %s", got)
	}
	wantStatus(t, post(t, a, "/api/admin/results/1/live", `{"live":false}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/results/99/reset", `{}`, c...), http.StatusNotFound, "not_found")
}
