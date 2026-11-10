package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"inkwell/internal/draft"
	"inkwell/internal/store"
)

var roomKickoff = time.Date(2026, 11, 16, 18, 30, 0, 0, time.UTC)

type roomFixture struct {
	a                        *API
	s                        *store.Store
	admin, judge, ma, mb     []string
	otherJudge, plainAccount []string
}

func cookieOf(session string) []string { return []string{"Cookie", cookie + "=" + session} }

// roomAPI: match 1 (crows v bears) at roomKickoff with decks 7101-7103 and
// 7201-7203, judged by judge@example.org.
func roomAPI(t *testing.T, stage string) roomFixture {
	t.Helper()
	a, s := newTestAPI(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	judge, judgeSession := loggedIn(t, s, "judge@example.org", "judge")
	_, other := loggedIn(t, s, "other-judge@example.org", "judge")
	ma, maSession := loggedIn(t, s, "crows@example.org", "manager")
	mb, mbSession := loggedIn(t, s, "bears@example.org", "manager")
	_, plain := loggedIn(t, s, "fan@example.org")
	matchday := "1"
	if stage != "regular" {
		matchday = "NULL"
	}
	exec(t, s, fmt.Sprintf(`
		INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 3', 1);
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'bears', 'Bears');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES (1, 1, 1, '2026-11-16', '2026-11-29');
		INSERT INTO players (id, slug, name) VALUES (1, 'p1', 'Pia Eins'), (2, 'p2', 'Pia Zwei'), (3, 'p3', 'Pia Drei'),
			(4, 'p4', 'Bo Vier'), (5, 'p5', 'Bo Fuenf'), (6, 'p6', 'Bo Sechs');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (1, 1, 1, 'player'), (1, 2, 1, 'player'), (1, 3, 1, 'player'),
			(1, 4, 2, 'player'), (1, 5, 2, 'player'), (1, 6, 2, 'player');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, %d, '2026-11-01T00:00:00Z'), (2, %d, '2026-11-01T00:00:00Z');
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, judge_id)
			VALUES (1, 1, %s, '%s', 1, 2, '2026-11-16T18:30:00Z', %d);
		INSERT INTO deck_submissions (id, match_id, team_id, slot, player_id, inks, list, submitted_at) VALUES
			(7101, 1, 1, 1, 1, 'amber_steel', '4 SECRET-A1', '2026-11-16T16:30:00Z'),
			(7102, 1, 1, 2, 2, 'ruby_sapphire', '4 SECRET-A2', '2026-11-16T16:30:00Z'),
			(7103, 1, 1, 3, 3, 'emerald', '4 SECRET-A3', '2026-11-16T16:30:00Z'),
			(7201, 1, 2, 1, 4, 'amethyst', '4 SECRET-B1', '2026-11-16T16:30:00Z'),
			(7202, 1, 2, 2, 5, 'ruby_steel', '4 SECRET-B2', '2026-11-16T16:30:00Z'),
			(7203, 1, 2, 3, 6, 'emerald_sapphire', '4 SECRET-B3', '2026-11-16T16:30:00Z');`,
		ma.ID, mb.ID, matchday, stage, judge.ID))
	return roomFixture{a: a, s: s, admin: cookieOf(admin), judge: cookieOf(judgeSession), ma: cookieOf(maSession),
		mb: cookieOf(mbSession), otherJudge: cookieOf(other), plainAccount: cookieOf(plain)}
}

func roomView(t *testing.T, a *API, who []string) draft.View {
	t.Helper()
	rec := get(t, a, "/api/room/1", who...)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[draft.View](t, rec.Body.Bytes())
}

func roomPost(t *testing.T, f roomFixture, who []string, path, body string) draft.View {
	t.Helper()
	rec := post(t, f.a, "/api/room/1"+path, body, who...)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[draft.View](t, rec.Body.Bytes())
}

func (f roomFixture) approveAll(t *testing.T) {
	t.Helper()
	at(f.a, roomKickoff.Add(-50*time.Minute))
	for _, id := range []int{7101, 7102, 7103, 7201, 7202, 7203} {
		roomPost(t, f, f.judge, fmt.Sprintf("/decks/%d/approve", id), `{}`)
	}
}

func (f roomFixture) toPickStart(t *testing.T) {
	t.Helper()
	f.approveAll(t)
	at(f.a, roomKickoff.Add(-5*time.Minute))
	old := draft.Roll
	t.Cleanup(func() { draft.Roll = old })
	rolls := []int{17, 3}
	draft.Roll = func() int { v := rolls[0]; rolls = rolls[1:]; return v }
	roomPost(t, f, f.ma, "/roll", `{}`)
	roomPost(t, f, f.mb, "/roll", ``)
}

func (f roomFixture) toPlaying(t *testing.T) {
	t.Helper()
	f.toPickStart(t)
	roomPost(t, f, f.ma, "/pick", `{"round":"start","deck":7101}`)
	roomPost(t, f, f.mb, "/pick", `{"round":"start","deck":7201}`)
	roomPost(t, f, f.ma, "/pick", `{"round":"counter","deck":7102}`)
	roomPost(t, f, f.mb, "/pick", `{"round":"counter","deck":7202}`)
	at(f.a, roomKickoff)
}

func TestRoomViewers(t *testing.T) {
	f := roomAPI(t, "regular")
	at(f.a, roomKickoff.Add(-50*time.Minute))
	rec := get(t, f.a, "/api/room/1")
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
	for _, c := range []struct {
		who        []string
		role, side string
	}{
		{nil, draft.RoleSpectator, ""}, {f.plainAccount, draft.RoleSpectator, ""}, {f.otherJudge, draft.RoleSpectator, ""},
		{f.ma, draft.RoleTeam, "a"}, {f.mb, draft.RoleTeam, "b"}, {f.judge, draft.RoleJudge, ""}, {f.admin, draft.RoleAdmin, ""},
	} {
		v := roomView(t, f.a, c.who)
		side := ""
		if v.Viewer.Side != nil {
			side = *v.Viewer.Side
		}
		if v.Viewer.Role != c.role || side != c.side || v.Phase != draft.PhaseCheck {
			t.Errorf("%v: viewer %+v in %s, want %s %s", c.who, v.Viewer, v.Phase, c.role, c.side)
		}
	}
	wantStatus(t, get(t, f.a, "/api/room/99"), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/room/x"), http.StatusNotFound, "not_found")
}

func TestRoomFlowOverHTTP(t *testing.T) {
	f := roomAPI(t, "regular")
	at(f.a, roomKickoff.Add(-2*time.Hour))
	wantStatus(t, post(t, f.a, "/api/room/1/open", `{}`), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, post(t, f.a, "/api/room/1/open", `{}`, f.ma...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, "/api/room/1/decks/7101/approve", `{}`, f.judge...), http.StatusConflict, "conflict")
	at(f.a, roomKickoff.Add(-50*time.Minute))
	wantStatus(t, post(t, f.a, "/api/room/1/decks/7101/reject", `{"reason":""}`, f.judge...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, "/api/room/1/decks/9999/approve", `{}`, f.judge...), http.StatusBadRequest, "bad_request")
	v := roomPost(t, f, f.judge, "/decks/7101/reject", `{"reason":"Zu wenige Karten"}`)
	if v.Viewer.Role != draft.RoleJudge || v.Decks.A[0].Status != draft.StatusRejected {
		t.Errorf("reject answers %+v", v.Decks.A[0])
	}
	f.toPickStart(t)
	v = roomPost(t, f, f.ma, "/pick", `{"round":"start","deck":7101}`)
	if v.Viewer.Role != draft.RoleTeam || v.Picks.A.Deck == nil {
		t.Errorf("the picking team's view: %+v", v.Picks)
	}
	wantStatus(t, post(t, f.a, "/api/room/1/pick", `{"round":"start","deck":7201}`, f.admin...), http.StatusBadRequest, "bad_request")
	roomPost(t, f, f.admin, "/pick", `{"round":"start","deck":7201,"team":"b"}`)
	roomPost(t, f, f.ma, "/pick", `{"round":"counter","deck":7102}`)
	v = roomPost(t, f, f.mb, "/pick", `{"round":"counter","deck":7202}`)
	if v.Phase != draft.PhasePlaying || len(v.Tables) != 3 {
		t.Fatalf("after the picks: %s, %d tables", v.Phase, len(v.Tables))
	}
	at(f.a, roomKickoff)
	for _, g := range []string{`{"table":1,"game":1,"winner":"a"}`, `{"table":1,"game":2,"winner":"b"}`, `{"table":2,"game":1,"winner":"a"}`,
		`{"table":2,"game":2,"winner":"a"}`, `{"table":3,"game":1,"winner":"draw","overtime":true}`} {
		roomPost(t, f, f.mb, "/games", g)
	}
	wantStatus(t, post(t, f.a, "/api/room/1/games", `{"table":1,"game":1,"winner":"b"}`, f.ma...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, "/api/room/1/games/void", `{"table":3,"game":1}`, f.ma...), http.StatusForbidden, "forbidden")
	roomPost(t, f, f.judge, "/games/void", `{"table":3,"game":1}`)
	roomPost(t, f, f.ma, "/games", `{"table":3,"game":1,"winner":"draw","overtime":true}`)
	v = roomPost(t, f, f.ma, "/tables/3/end", ``)
	if v.Phase != draft.PhaseReview {
		t.Fatalf("after table 3 ended: %s", v.Phase)
	}
	v = roomPost(t, f, f.judge, "/finish", `{}`)
	if v.Phase != draft.PhaseFinished || v.Score != (draft.ScoreJSON{A: 3, B: 1}) {
		t.Errorf("finished: %s %+v", v.Phase, v.Score)
	}
	match := getJSON[matchDetailResponse](t, f.a, "/api/public/match/1")
	if match.Mode != "recap" || *match.ScoreA != 3 || *match.ScoreB != 1 {
		t.Errorf("public match after the room: %s %v:%v", match.Mode, *match.ScoreA, *match.ScoreB)
	}
	wantStatus(t, post(t, f.a, "/api/room/1/reset", `{}`, f.judge...), http.StatusForbidden, "forbidden")
	v = roomPost(t, f, f.admin, "/reset", `{}`)
	if v.Phase != draft.PhasePreparation || len(v.Tables) != 0 {
		t.Errorf("after reset: %s, %d tables", v.Phase, len(v.Tables))
	}
}

func TestRoomNothingHiddenLeaks(t *testing.T) {
	f := roomAPI(t, "regular")
	listsA := []string{"SECRET-A1", "SECRET-A2", "SECRET-A3"}
	idsA := []string{"7101", "7102", "7103"}
	public := func(where string) {
		t.Helper()
		for _, path := range []string{"/api/room/1", "/api/public/match/1", "/api/public/matches"} {
			body := get(t, f.a, path).Body.String()
			noneOf(t, "a spectator ("+where+") at "+path, body, append(append(listsA, idsA...), "SECRET-B", "REASON-A")...)
		}
	}
	at(f.a, roomKickoff.Add(-50*time.Minute))
	roomPost(t, f, f.judge, "/decks/7101/reject", `{"reason":"REASON-A"}`)
	public("check")
	b := get(t, f.a, "/api/room/1", f.mb...).Body.String()
	noneOf(t, "team b in the check", b, append(append(listsA, idsA...), "REASON-A")...)
	wantStatus(t, get(t, f.a, "/api/room/1/decks/7101", f.mb...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/room/1/decks/7101/pdf", f.mb...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/room/1/decks/7101"), http.StatusNotFound, "not_found")
	if body := get(t, f.a, "/api/room/1/decks/7101", f.ma...).Body.String(); !strings.Contains(body, "SECRET-A1") {
		t.Errorf("team a can't read its own list: %s", body)
	}
	if body := get(t, f.a, "/api/room/1/decks/7101", f.judge...).Body.String(); !strings.Contains(body, "SECRET-A1") {
		t.Errorf("the judge can't read the list: %s", body)
	}
	at(f.a, roomKickoff.Add(-2*time.Hour))
	wantStatus(t, get(t, f.a, "/api/room/1/decks/7101", f.judge...), http.StatusNotFound, "not_found")

	f.toPickStart(t)
	roomPost(t, f, f.ma, "/pick", `{"round":"start","deck":7102}`)
	noneOf(t, "team b during a's hidden pick", get(t, f.a, "/api/room/1", f.mb...).Body.String(), append(listsA, idsA...)...)
	public("picks")
	roomPost(t, f, f.mb, "/pick", `{"round":"start","deck":7201}`)
	roomPost(t, f, f.ma, "/pick", `{"round":"counter","deck":7101}`)
	noneOf(t, "team b during a's hidden counter", get(t, f.a, "/api/room/1", f.mb...).Body.String(), append(listsA, idsA...)...)
	roomPost(t, f, f.mb, "/pick", `{"round":"counter","deck":7202}`)
	at(f.a, roomKickoff)
	roomPost(t, f, f.mb, "/games", `{"table":1,"game":1,"winner":"b"}`)
	public("live")
	match := getJSON[matchDetailResponse](t, f.a, "/api/public/match/1")
	if match.Mode != "live" || len(match.Tables) != 3 || *match.Tables[0].A.Player != "Pia Zwei" {
		t.Errorf("public live match: %s, tables %+v", match.Mode, match.Tables)
	}
}

func TestRoomLiveGamesDontCountInPublicTables(t *testing.T) {
	f := roomAPI(t, "regular")
	before := get(t, f.a, "/api/table/1?season=1").Body.String() + get(t, f.a, "/api/public/stats?season=1").Body.String() +
		get(t, f.a, "/api/public/elo?season=1").Body.String()
	f.toPlaying(t)
	roomPost(t, f, f.ma, "/games", `{"table":1,"game":1,"winner":"a"}`)
	roomPost(t, f, f.ma, "/games", `{"table":1,"game":2,"winner":"a"}`)
	after := get(t, f.a, "/api/table/1?season=1").Body.String() + get(t, f.a, "/api/public/stats?season=1").Body.String() +
		get(t, f.a, "/api/public/elo?season=1").Body.String()
	strip := func(s string) string {
		var out []string
		for _, part := range strings.Split(s, ",") {
			if !strings.Contains(part, "generatedAt") {
				out = append(out, part)
			}
		}
		return strings.Join(out, ",")
	}
	if strip(after) != strip(before) {
		t.Errorf("live games changed public tables:\n%s\n%s", before, after)
	}
}

func TestRoomChatAndWarnings(t *testing.T) {
	f := roomAPI(t, "regular")
	at(f.a, roomKickoff.Add(-20*time.Minute))
	wantStatus(t, get(t, f.a, "/api/room/1/chat"), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/room/1/chat", f.plainAccount...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, "/api/room/1/chat", `{"body":"hi"}`, f.plainAccount...), http.StatusForbidden, "forbidden")
	rec := post(t, f.a, "/api/room/1/chat", `{"body":"Wir sind bereit"}`, f.ma...)
	wantStatus(t, rec, http.StatusOK, "")
	msg := decode[chatMessageJSON](t, rec.Body.Bytes())
	if msg.Author.Team == nil || msg.Author.Team.Slug != "crows" || !msg.Mine {
		t.Errorf("team message %+v", msg)
	}
	rec = post(t, f.a, "/api/room/1/chat", `{"body":"Judge hier"}`, f.judge...)
	if m := decode[chatMessageJSON](t, rec.Body.Bytes()); m.Author.Team != nil {
		t.Errorf("judge message has team %+v", m.Author.Team)
	}
	chat := decode[chatJSON](t, get(t, f.a, "/api/room/1/chat", f.mb...).Body.Bytes())
	if len(chat.Messages) != 2 || !chat.CanWrite {
		t.Errorf("chat %+v", chat)
	}
	wantStatus(t, post(t, f.a, fmt.Sprintf("/api/room/1/chat/%d/delete", msg.ID), `{}`, f.judge...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, fmt.Sprintf("/api/room/1/chat/%d/delete", msg.ID), `{}`, f.admin...), http.StatusNoContent, "")

	wantStatus(t, get(t, f.a, "/api/room/1/warnings", f.ma...), http.StatusForbidden, "forbidden")
	form := decode[roomWarningFormJSON](t, get(t, f.a, "/api/room/1/warnings", f.judge...).Body.Bytes())
	if len(form.Categories) == 0 || len(form.Rosters.A) != 3 || form.Rosters.B[0].Name == "" {
		t.Fatalf("warning form %+v", form)
	}
	body := fmt.Sprintf(`{"team":"b","player":4,"category":%d,"note":"Kamera aus"}`, form.Categories[0].ID)
	wantStatus(t, post(t, f.a, "/api/room/1/warnings", body, f.ma...), http.StatusForbidden, "forbidden")
	v := roomPost(t, f, f.judge, "/warnings", body)
	if v.Warnings == nil || len(*v.Warnings) != 1 || (*v.Warnings)[0].Team != "b" {
		t.Errorf("warnings in the view: %+v", v.Warnings)
	}
	if spec := get(t, f.a, "/api/room/1").Body.String(); strings.Contains(spec, form.Categories[0].Name) || strings.Contains(spec, "Kamera aus") {
		t.Errorf("a spectator sees the warning: %s", spec)
	}
	wantStatus(t, post(t, f.a, "/api/room/1/warnings", `{"team":"b","player":1,"category":1}`, f.judge...), http.StatusBadRequest, "bad_request")
}

func TestReconstructDraftsEndpoint(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPlaying(t)
	exec(t, f.s, "DELETE FROM pairings WHERE match_id = 1")
	wantStatus(t, post(t, f.a, "/api/admin/reconstruct-drafts", `{}`, f.judge...), http.StatusForbidden, "forbidden")
	rec := post(t, f.a, "/api/admin/reconstruct-drafts", `{}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"rebuilt":[1],"skipped":[],"errors":[]}`+"\n" {
		t.Errorf("reconstruct = %s", got)
	}
	if v := roomView(t, f.a, nil); len(v.Tables) != 3 {
		t.Errorf("tables %d", len(v.Tables))
	}
	match := getJSON[matchDetailResponse](t, f.a, "/api/public/match/1")
	if len(match.Tables) != 3 {
		t.Errorf("public match has %d tables after the rebuild", len(match.Tables))
	}
	wantStatus(t, post(t, f.a, "/api/admin/reconstruct-drafts", `{"match":42}`, f.admin...), http.StatusNotFound, "not_found")
}

func TestManagerDecksShowTheJudgesCheck(t *testing.T) {
	f := roomAPI(t, "regular")
	at(f.a, roomKickoff.Add(-50*time.Minute))
	roomPost(t, f, f.judge, "/decks/7101/reject", `{"reason":"Illegal"}`)
	roomPost(t, f, f.judge, "/decks/7102/approve", `{}`)
	resp := decode[managerDecksJSON](t, get(t, f.a, "/api/manager/team/crows/matches/1/decks", f.ma...).Body.Bytes())
	own := resp.Own
	if !own[0].Rejected || own[0].Approved || own[0].Reason == nil || *own[0].Reason != "Illegal" || !own[1].Approved || own[2].Approved || own[2].Rejected {
		t.Errorf("own decks %+v", own)
	}
	at(f.a, roomKickoff.Add(-2*time.Hour))
	roomPost(t, f, f.judge, "/open", `{}`)
	resp = decode[managerDecksJSON](t, get(t, f.a, "/api/manager/team/crows/matches/1/decks", f.ma...).Body.Bytes())
	if resp.Editable != editableEmpty || !resp.Revealed {
		t.Errorf("open room: editable %s, revealed %v", resp.Editable, resp.Revealed)
	}
}

type sseEvent struct {
	name, id, data string
}

func readEvents(t *testing.T, body io.Reader) <-chan sseEvent {
	t.Helper()
	out := make(chan sseEvent, 16)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		var e sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if e.name != "" {
					out <- e
				}
				e = sseEvent{}
			case strings.HasPrefix(line, "event: "):
				e.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				e.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				e.data += strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return out
}

func next(t *testing.T, events <-chan sseEvent) sseEvent {
	t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			t.Fatal("stream ended")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
	}
	return sseEvent{}
}

func stream(t *testing.T, srv *httptest.Server, who []string, header ...string) (*http.Response, <-chan sseEvent) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/room/1/events", nil)
	for i := 0; i+1 < len(who); i += 2 {
		req.Header.Set(who[i], who[i+1])
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("events: %d %v", resp.StatusCode, resp.Header)
	}
	return resp, readEvents(t, resp.Body)
}

func TestRoomEventsPushPicksWithoutTheDeck(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPickStart(t)
	srv := httptest.NewServer(f.a)
	defer srv.Close()
	defer f.a.Close()
	_, bEvents := stream(t, srv, f.mb)
	_, specEvents := stream(t, srv, nil)
	first := next(t, bEvents)
	if first.name != "state" || first.id == "" {
		t.Fatalf("first event %+v", first)
	}
	next(t, specEvents)

	roomPost(t, f, f.ma, "/pick", `{"round":"start","deck":7101}`)
	e := next(t, bEvents)
	var v draft.View
	if err := json.Unmarshal([]byte(e.data), &v); err != nil {
		t.Fatal(err)
	}
	if e.name != "state" || e.id != fmt.Sprint(v.Seq) || v.Seq <= decode[draft.View](t, []byte(first.data)).Seq {
		t.Errorf("pushed %s id %s, seq %d", e.name, e.id, v.Seq)
	}
	if !v.Picks.A.Picked || v.Picks.A.Deck != nil || v.Viewer.Role != draft.RoleTeam {
		t.Errorf("team b's pushed picks %+v", v.Picks)
	}
	noneOf(t, "team b's stream", e.data, "7101", "7102", "7103", "SECRET-A")

	post(t, f.a, "/api/room/1/chat", `{"body":"Viel Glück"}`, f.ma...)
	if c := next(t, bEvents); c.name != "chat" || !strings.Contains(c.data, "Viel Glück") {
		t.Errorf("team b got %+v, want the chat message", c)
	}
	roomPost(t, f, f.mb, "/pick", `{"round":"start","deck":7201}`)
	spec := next(t, specEvents)
	if spec.name != "state" || strings.Contains(spec.data, "Viel Glück") {
		t.Errorf("the spectator got %+v, want the next state and no chat", spec)
	}
	post(t, f.a, "/api/room/1/chat", `{"body":"Nur für Teams"}`, f.judge...)
	roomPost(t, f, f.ma, "/pick", `{"round":"counter","deck":7102}`)
	if s := next(t, specEvents); s.name != "state" {
		t.Errorf("the spectator got %+v after a judge's message, want only the state", s)
	}

	_, again := stream(t, srv, f.mb, "Last-Event-ID", spec.id)
	if r := next(t, again); r.name != "state" || r.id == "" {
		t.Errorf("a stream resumed at %s got %+v first, want the current state", spec.id, r)
	}

	f.a.Close()
	select {
	case _, ok := <-bEvents:
		for ok {
			_, ok = <-bEvents
		}
	case <-time.After(5 * time.Second):
		t.Error("Close didn't end the stream")
	}
}

func noneOf(t *testing.T, who, body string, hidden ...string) {
	t.Helper()
	for _, h := range hidden {
		if strings.Contains(body, h) {
			t.Errorf("%s sees %q:\n%s", who, h, body)
		}
	}
}

func TestRoomStreamsFollowScheduleChangesAndViewerChecks(t *testing.T) {
	f := roomAPI(t, "regular")
	at(f.a, roomKickoff.Add(-50*time.Minute))
	old := sseViewerCheck
	sseViewerCheck = 100 * time.Millisecond
	t.Cleanup(func() { sseViewerCheck = old })
	srv := httptest.NewServer(f.a)
	defer srv.Close()
	defer f.a.Close()
	_, judge := stream(t, srv, f.judge)
	if v := decode[draft.View](t, []byte(next(t, judge).data)); v.Viewer.Role != draft.RoleJudge {
		t.Fatalf("judge stream starts as %s", v.Viewer.Role)
	}
	exec(t, f.s, "UPDATE matches SET judge_id = NULL WHERE id = 1")
	if v := decode[draft.View](t, []byte(next(t, judge).data)); v.Viewer.Role != draft.RoleSpectator {
		t.Errorf("after the judge was taken off the match the stream shows %s", v.Viewer.Role)
	}

	_, spec := stream(t, srv, nil)
	next(t, spec)
	body := `{"season":1,"matchday":1,"teamA":1,"teamB":2,"scheduledAt":"2026-11-17T18:30:00Z"}`
	wantStatus(t, post(t, f.a, "/api/admin/schedule/1", body, f.admin...), http.StatusOK, "")
	deadline := time.After(2 * time.Second)
	for {
		select {
		case e := <-spec:
			if v := decode[draft.View](t, []byte(e.data)); v.Gates.Start != nil && *v.Gates.Start == "2026-11-17T18:30:00Z" {
				return
			}
		case <-deadline:
			t.Fatal("the stream didn't get the new date")
		}
	}
}

func TestRoomHubCaps(t *testing.T) {
	loads := 0
	h := newRoomHub(func(_ context.Context, id int64) (draft.Room, error) {
		loads++
		return draft.Room{Match: draft.Match{ID: id, Stage: "regular"}}, nil
	}, time.Now)
	var subs []*roomSub
	for i := range maxIPStreams {
		sub, err := h.subscribe(1, "192.0.2.1")
		if err != nil {
			t.Fatalf("stream %d: %v", i, err)
		}
		subs = append(subs, sub)
	}
	if _, err := h.subscribe(2, "192.0.2.1"); err != errHubFull {
		t.Errorf("stream %d from one address: %v", maxIPStreams+1, err)
	}
	if len(h.rooms) != 1 {
		t.Errorf("a refused stream left %d rooms", len(h.rooms))
	}
	for n := len(subs); n < maxRoomStreams; n++ {
		if _, err := h.subscribe(1, fmt.Sprintf("198.51.100.%d", n)); err != nil {
			t.Fatalf("stream %d to room 1: %v", n, err)
		}
	}
	if _, err := h.subscribe(1, "203.0.113.1"); err != errHubFull {
		t.Errorf("stream %d to one room: %v", maxRoomStreams+1, err)
	}
	for n := 0; h.total < maxTotalStreams; n++ {
		if _, err := h.subscribe(int64(100+n/100), fmt.Sprintf("10.%d.%d.1", n/250, n%250)); err != nil {
			t.Fatalf("stream %d: %v", h.total, err)
		}
	}
	if _, err := h.subscribe(3, "203.0.113.2"); err != errHubFull || h.rooms[3] != nil {
		t.Errorf("stream %d in all: %v", maxTotalStreams+1, err)
	}
	h.unsubscribe(1, subs[0])
	if h.perIP["192.0.2.1"] != maxIPStreams-1 {
		t.Errorf("per address after unsubscribe: %d", h.perIP["192.0.2.1"])
	}
	h.Close()
	select {
	case <-h.done:
	default:
		t.Error("Close didn't signal the streams")
	}
	if _, err := h.subscribe(1, "203.0.113.3"); err != errHubFull {
		t.Errorf("subscribe after Close: %v", err)
	}
}

func TestRoomStoppedByAnAdmin(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPlaying(t)
	roomPost(t, f, f.ma, "/games", `{"table":1,"game":1,"winner":"a"}`)
	wantStatus(t, post(t, f.a, "/api/admin/results/1/live", `{"live":false}`, f.admin...), http.StatusOK, "")
	rec := post(t, f.a, "/api/room/1/games", `{"table":1,"game":2,"winner":"b"}`, f.mb...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "angehalten") {
		t.Errorf("message %s", rec.Body)
	}
	if v := roomView(t, f.a, nil); len(v.Tables) != 0 || !v.Stopped {
		t.Errorf("spectator of the stopped room: %d tables, stopped %v", len(v.Tables), v.Stopped)
	}
	wantStatus(t, post(t, f.a, "/api/room/1/finish", `{"award":"a"}`, f.judge...), http.StatusConflict, "conflict")
}

func TestRoomStreamsFollowKnockoutDates(t *testing.T) {
	f := roomAPI(t, "final")
	at(f.a, roomKickoff.Add(-50*time.Minute))
	srv := httptest.NewServer(f.a)
	defer srv.Close()
	defer f.a.Close()
	_, spec := stream(t, srv, nil)
	next(t, spec)
	wantStatus(t, post(t, f.a, "/api/admin/playoffs/1", `{"scheduledAt":"2026-11-17T19:30"}`, f.admin...), http.StatusOK, "")
	deadline := time.After(2 * time.Second)
	for {
		select {
		case e := <-spec:
			if v := decode[draft.View](t, []byte(e.data)); v.Gates.Start != nil && *v.Gates.Start == "2026-11-17T18:30:00Z" {
				return
			}
		case <-deadline:
			t.Fatal("the stream didn't get the knockout's new date")
		}
	}
}

func TestEditorRefusesTheSeatedRoomsGames(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPlaying(t)
	roomPost(t, f, f.ma, "/games", `{"table":1,"game":1,"winner":"a"}`)
	rec := get(t, f.a, "/api/admin/results/1", f.admin...)
	if !strings.Contains(rec.Body.String(), `"roomSeated":true`) {
		t.Fatalf("editor doesn't say the room holds the games: %s", rec.Body)
	}
	var m struct {
		Tables []json.RawMessage `json:"tables"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	body := `{"tables":[` + string(m.Tables[0]) + `],"complete":false}`
	rec = post(t, f.a, "/api/admin/results/1", body, f.admin...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Draft-Raum") {
		t.Errorf("message %s", rec.Body)
	}
}
