package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/draft"
)

type casterLinkResp struct {
	ID        int64   `json:"id"`
	Label     *string `json:"label"`
	CreatedAt string  `json:"createdAt"`
	ExpiresAt string  `json:"expiresAt"`
}

type briefingResp struct {
	Match struct {
		ID          int64   `json:"id"`
		Stage       string  `json:"stage"`
		Matchday    *string `json:"matchday"`
		Division    *int    `json:"division"`
		ScheduledAt *string `json:"scheduledAt"`
		StreamURL   *string `json:"streamUrl"`
		Phase       string  `json:"phase"`
	} `json:"match"`
	Teams []struct {
		Side     string   `json:"side"`
		Slug     string   `json:"slug"`
		Name     string   `json:"name"`
		LogoURL  *string  `json:"logoUrl"`
		Division *int     `json:"division"`
		Rank     *int     `json:"rank"`
		Points   *int     `json:"points"`
		Form     []string `json:"form"`
		Roster   []struct {
			Slug  string `json:"slug"`
			Name  string `json:"name"`
			Role  string `json:"role"`
			Elo   *int   `json:"elo"`
			Games int    `json:"games"`
			Wins  int    `json:"wins"`
		} `json:"roster"`
		Inks []struct {
			Combo string `json:"combo"`
			Games int    `json:"games"`
		} `json:"inks"`
		LastMatches []struct {
			MatchID      int64       `json:"matchId"`
			Date         *string     `json:"date"`
			Opponent     teamRefJSON `json:"opponent"`
			ScoreFor     int         `json:"scoreFor"`
			ScoreAgainst int         `json:"scoreAgainst"`
		} `json:"lastMatches"`
	} `json:"teams"`
	HeadToHead []struct {
		MatchID int64   `json:"matchId"`
		Date    *string `json:"date"`
		Season  string  `json:"season"`
		ScoreA  int     `json:"scoreA"`
		ScoreB  int     `json:"scoreB"`
	} `json:"headToHead"`
	Decks []struct {
		Side   string       `json:"side"`
		Table  *int         `json:"table"`
		Player *teamRefJSON `json:"player"`
		Inks   []string     `json:"inks"`
		Deck   *string      `json:"deckUrl"`
	} `json:"decks"`
	Streamer *struct {
		Name string `json:"name"`
	} `json:"streamer"`
	CoStreamer *string `json:"coStreamer"`
}

type casterFixture struct {
	roomFixture
	streamer, otherStreamer []string
}

// casterAPI is roomAPI's match 1, streamed on ltd1 by sam@example.org with a
// co-streamer; kim@example.org streams nothing.
func casterAPI(t *testing.T) casterFixture {
	t.Helper()
	f := roomAPI(t, "regular")
	sam, samSession := loggedIn(t, f.s, "sam@example.org", "streamer")
	kim, kimSession := loggedIn(t, f.s, "kim@example.org", "streamer")
	exec(t, f.s, fmt.Sprintf(`
		INSERT INTO streamers (id, account_id, slug, name, created_at) VALUES
			(901, %d, 'sam', 'Sam Streamt', '2026-11-01T00:00:00Z'), (902, %d, 'kim', 'Kim', '2026-11-01T00:00:00Z');
		INSERT INTO streams (match_id, streamer_id, co_streamer, channel, claimed_at) VALUES (1, 901, 'Co Caster', 'ltd1', '2026-11-02T00:00:00Z');`,
		sam.ID, kim.ID))
	at(f.a, roomKickoff.Add(-3*time.Hour))
	return casterFixture{roomFixture: f, streamer: cookieOf(samSession), otherStreamer: cookieOf(kimSession)}
}

const casterLinks = "/api/streamer/matches/1/caster-links"

func createCasterLink(t *testing.T, f casterFixture, body string) (casterLinkResp, string) {
	t.Helper()
	rec := post(t, f.a, casterLinks, body, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[struct {
		Link casterLinkResp `json:"link"`
		URL  string         `json:"url"`
	}](t, rec.Body.Bytes())
	token, ok := strings.CutPrefix(got.URL, "https://liga.example/caster#")
	if !ok || len(token) < 20 {
		t.Fatalf("url %q", got.URL)
	}
	return got.Link, token
}

func briefing(t *testing.T, f casterFixture, token string) (briefingResp, string) {
	t.Helper()
	rec := post(t, f.a, "/api/caster", `{"token":"`+token+`"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("ETag") != "" {
		t.Errorf("caster headers %v", rec.Header())
	}
	return decode[briefingResp](t, rec.Body.Bytes()), rec.Body.String()
}

func TestCasterLinks(t *testing.T) {
	f := casterAPI(t)
	wantStatus(t, post(t, f.a, casterLinks, `{}`), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, post(t, f.a, casterLinks, `{}`, f.ma...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, casterLinks, `{}`, f.otherStreamer...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, casterLinks, f.otherStreamer...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, "/api/streamer/matches/99/caster-links", `{}`, f.admin...), http.StatusNotFound, "not_found")
	rec := post(t, f.a, casterLinks, `{"label":"`+strings.Repeat("x", 101)+`"}`, f.streamer...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"label"`) {
		t.Errorf("label error %s", rec.Body)
	}

	link, token := createCasterLink(t, f, `{"label":" Kommentar Nord "}`)
	if deref(link.Label) != "Kommentar Nord" || link.ExpiresAt != "2026-11-18T18:30:00Z" || link.CreatedAt != "2026-11-16T15:30:00Z" {
		t.Fatalf("link %+v", link)
	}
	if e := hasAudit(t, f.s, "caster_link.create"); e == nil || (e.Detail != nil && strings.Contains(*e.Detail, token)) {
		t.Fatalf("audit %+v", e)
	}
	for _, who := range [][]string{f.streamer, f.admin} {
		rec := get(t, f.a, casterLinks, who...)
		wantStatus(t, rec, http.StatusOK, "")
		if list := decode[[]casterLinkResp](t, rec.Body.Bytes()); len(list) != 1 || list[0].ID != link.ID {
			t.Fatalf("list %+v", list)
		}
		if strings.Contains(rec.Body.String(), token) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("list leaks the token or is cacheable: %s", rec.Body)
		}
	}

	b, _ := briefing(t, f, token)
	if b.Match.ID != 1 || b.Streamer == nil || b.Streamer.Name != "Sam Streamt" || deref(b.CoStreamer) != "Co Caster" {
		t.Fatalf("briefing %+v", b)
	}
	req := post(t, f.a, "/api/caster", `{"token":"`+token+`"}`, "Sec-Fetch-Site", "cross-site")
	wantStatus(t, req, http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, "/api/caster", `{"token":"nope"}`), http.StatusNotFound, "not_found")

	at(f.a, roomKickoff.Add(48*time.Hour))
	rec = post(t, f.a, "/api/caster", `{"token":"`+token+`"}`)
	wantStatus(t, rec, http.StatusNotFound, "not_found")
	if !strings.Contains(rec.Body.String(), "Dieser Link gilt nicht (mehr).") {
		t.Errorf("expired: %s", rec.Body)
	}
	wantStatus(t, post(t, f.a, casterLinks, `{}`, f.streamer...), http.StatusConflict, "conflict")
	at(f.a, roomKickoff.Add(-3*time.Hour))

	path := fmt.Sprintf("%s/%d/delete", casterLinks, link.ID)
	wantStatus(t, post(t, f.a, path, `{}`, f.otherStreamer...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, casterLinks+"/999/delete", `{}`, f.streamer...), http.StatusNotFound, "not_found")
	rec = post(t, f.a, path, `{}`, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if list := decode[[]casterLinkResp](t, rec.Body.Bytes()); len(list) != 0 {
		t.Fatalf("after delete %+v", list)
	}
	wantStatus(t, post(t, f.a, "/api/caster", `{"token":"`+token+`"}`), http.StatusNotFound, "not_found")
	if hasAudit(t, f.s, "caster_link.delete") == nil {
		t.Fatal("no caster_link.delete audit")
	}

	exec(t, f.s, "UPDATE matches SET scheduled_at = NULL WHERE id = 1")
	if link, _ := createCasterLink(t, f, `{}`); link.Label != nil || link.ExpiresAt != "2026-12-16T15:30:00Z" {
		t.Fatalf("undated link %+v", link)
	}
}

func TestCasterDecksFollowTheRevealRules(t *testing.T) {
	f := casterAPI(t)
	_, token := createCasterLink(t, f, `{}`)

	at(f.a, roomKickoff.Add(-40*time.Minute))
	b, body := briefing(t, f, token)
	if b.Match.Phase != draft.PhaseCheck || len(b.Decks) != 0 {
		t.Fatalf("at S-40: %s %+v", b.Match.Phase, b.Decks)
	}
	noneOf(t, "caster at S-40", body, "SECRET-", "amber")

	at(f.a, roomKickoff.Add(-25*time.Minute))
	b, body = briefing(t, f, token)
	if b.Match.Phase != draft.PhasePreparation || len(b.Decks) != 6 {
		t.Fatalf("at S-25: %s %+v", b.Match.Phase, b.Decks)
	}
	for _, d := range b.Decks {
		if d.Player != nil || d.Table != nil || d.Deck != nil || len(d.Inks) == 0 {
			t.Fatalf("at S-25 deck %+v", d)
		}
	}
	if d := b.Decks[0]; d.Side != "a" || strings.Join(d.Inks, ",") != "Amber,Steel" {
		t.Fatalf("first deck %+v", d)
	}
	noneOf(t, "caster at S-25", body, "SECRET-")

	f.toPlaying(t)
	b, body = briefing(t, f, token)
	if b.Match.Phase != draft.PhasePlaying || len(b.Decks) != 6 {
		t.Fatalf("seated: %s %+v", b.Match.Phase, b.Decks)
	}
	first := b.Decks[0]
	if first.Table == nil || *first.Table != 1 || first.Player == nil || first.Player.Slug != "p1" || first.Deck != nil {
		t.Fatalf("seated deck %+v", first)
	}
	noneOf(t, "caster seated", body, "SECRET-", "/deck/")

	exec(t, f.s, "UPDATE matches SET has_result = 1, is_live = 0, published = 1 WHERE id = 1")
	b, body = briefing(t, f, token)
	if b.Match.Phase != draft.PhaseFinished || deref(b.Decks[0].Deck) != "/deck/7101" {
		t.Fatalf("published: %s %+v", b.Match.Phase, b.Decks)
	}
	noneOf(t, "caster published", body, "SECRET-")

	exec(t, f.s, "UPDATE matches SET published = 0 WHERE id = 1")
	_, body = briefing(t, f, token)
	noneOf(t, "caster unpublished", body, "SECRET-", "/deck/", `"player":{`)
}

func TestStreamerBriefing(t *testing.T) {
	f := casterAPI(t)
	path := "/api/streamer/matches/1/briefing"
	wantStatus(t, get(t, f.a, path, f.otherStreamer...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, path, f.ma...), http.StatusForbidden, "forbidden")
	for _, who := range [][]string{f.streamer, f.admin} {
		rec := get(t, f.a, path, who...)
		wantStatus(t, rec, http.StatusOK, "")
		b := decode[briefingResp](t, rec.Body.Bytes())
		if rec.Header().Get("Cache-Control") != "no-store" || b.Match.ID != 1 || len(b.Teams) != 2 || b.Teams[0].Slug != "crows" ||
			deref(b.Match.Matchday) != "Spieltag 1" || len(b.Teams[0].Roster) != 3 {
			t.Fatalf("briefing %+v", b)
		}
	}
}

func TestCasterBriefingDemo(t *testing.T) {
	a, s, _, admin, _ := judgeAPI(t)
	rec := get(t, a, "/api/streamer/matches/127/briefing", admin...)
	wantStatus(t, rec, http.StatusOK, "")
	b := decode[briefingResp](t, rec.Body.Bytes())
	if b.Match.ID != 127 || len(b.Teams) != 2 || b.Teams[0].Side != "a" || b.Teams[1].Side != "b" || len(b.Decks) != 0 {
		t.Fatalf("briefing %+v", b)
	}
	for _, team := range b.Teams {
		rated := 0
		for _, p := range team.Roster {
			if p.Elo != nil {
				rated++
			}
		}
		if team.Rank == nil || team.Points == nil || len(team.Form) == 0 || len(team.Form) > 5 || len(team.Roster) == 0 ||
			rated == 0 || len(team.Inks) == 0 || len(team.LastMatches) == 0 || len(team.LastMatches) > 5 {
			t.Fatalf("team %+v", team)
		}
	}

	ctx := context.Background()
	matches, err := s.TeamMatches(ctx, b.Teams[0].Slug)
	if err != nil {
		t.Fatal(err)
	}
	var want []int64
	for _, m := range matches {
		if m.Final() && (m.TeamA.Slug == b.Teams[1].Slug || m.TeamB.Slug == b.Teams[1].Slug) {
			want = append([]int64{m.ID}, want...)
		}
	}
	var got []int64
	for _, h := range b.HeadToHead {
		got = append(got, h.MatchID)
		if h.Season == "" {
			t.Fatalf("head to head %+v", h)
		}
	}
	if len(want) == 0 || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("head to head %v, want %v", got, want)
	}

	rec = post(t, a, "/api/caster", `{"token":"inkwell-demo-caster"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if demo := decode[briefingResp](t, rec.Body.Bytes()); demo.Match.ID != 127 {
		t.Fatalf("demo caster link: %+v", demo.Match)
	}
}

func TestCasterLinksEndWhenTheStreamChangesHands(t *testing.T) {
	for _, change := range []struct {
		name string
		do   func(f casterFixture)
	}{
		{"release", func(f casterFixture) {
			wantStatus(t, post(t, f.a, "/api/streamer/matches/1/release", `{}`, f.streamer...), http.StatusOK, "")
		}},
		{"reassign", func(f casterFixture) {
			wantStatus(t, post(t, f.a, "/api/admin/streams/1", `{"streamerId":902,"channel":"ltd1"}`, f.admin...), http.StatusOK, "")
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			f := casterAPI(t)
			_, token := createCasterLink(t, f, `{}`)
			wantStatus(t, post(t, f.a, "/api/admin/streams/1", `{"streamerId":901,"channel":"ltd1","coStreamer":"Neu"}`, f.admin...), http.StatusOK, "")
			briefing(t, f, token)
			change.do(f)
			wantStatus(t, post(t, f.a, "/api/caster", `{"token":"`+token+`"}`), http.StatusNotFound, "not_found")
			if n := sqlString(t, f.s, "SELECT count(*) FROM caster_links"); n != "0" {
				t.Fatalf("links left: %s", n)
			}
		})
	}
}

func TestCasterLinksFollowAPostponedMatch(t *testing.T) {
	f := casterAPI(t)
	_, token := createCasterLink(t, f, `{}`)
	exec(t, f.s, "UPDATE matches SET scheduled_at = '2026-11-21T18:30:00Z' WHERE id = 1")
	at(f.a, roomKickoff.Add(3*24*time.Hour))
	briefing(t, f, token)
	list := decode[[]casterLinkResp](t, get(t, f.a, casterLinks, f.streamer...).Body.Bytes())
	if len(list) != 1 || list[0].ExpiresAt != "2026-11-23T18:30:00Z" {
		t.Fatalf("links = %+v", list)
	}
	exec(t, f.s, "UPDATE matches SET scheduled_at = '2026-11-16T18:30:00Z' WHERE id = 1")
	wantStatus(t, post(t, f.a, "/api/caster", `{"token":"`+token+`"}`), http.StatusNotFound, "not_found")
}
