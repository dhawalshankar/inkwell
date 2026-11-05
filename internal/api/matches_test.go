package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestMatchesListsEverySeasonLikeTheOriginal(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[matchesResponse](t, a, "/api/public/matches")
	seasons := map[int64]int{}
	for _, m := range resp.Matches {
		seasons[m.Season]++
	}
	if resp.Season != nil || seasons[1] == 0 || seasons[2] != 90 || len(resp.Matchdays) != 20 || *resp.CurrentSeason != 2 {
		t.Fatalf("season %v, matches per season %v, %d matchdays", resp.Season, seasons, len(resp.Matchdays))
	}
	if resp.Matches[0].Season != 1 || resp.Matches[len(resp.Matches)-1].Season != 2 {
		t.Errorf("matches aren't ordered by season")
	}
}

func TestMatchesOfASeason(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[matchesResponse](t, a, "/api/public/matches?season=current")
	if *resp.Season != 2 || len(resp.Matches) != 90 || len(resp.Matchdays) != 9 || resp.Matchdays[4].No != 5 ||
		*resp.Matchdays[4].DateFrom != "2026-11-02" || *resp.Matchdays[4].SetNo != 11 {
		t.Fatalf("season %v with %d matches and matchdays %+v", resp.Season, len(resp.Matches), resp.Matchdays)
	}
	byID := map[int64]matchListItem{}
	for _, m := range resp.Matches {
		byID[m.ID] = m
	}
	for _, tc := range []struct {
		id                   int64
		status               string
		hasResult            bool
		winsA, winsB, overtm int
	}{
		{106, "finished", true, 2, 3, 1},
		{111, "finished", true, 2, 2, 1},
		{157, "finished", true, 6, 0, 0},
		// Live: the games so far count, table 3 is still playing.
		{123, "live", false, 1, 4, 0},
		// Entered but not published: nothing of the result shows.
		{124, "pending", false, 0, 0, 0},
		{126, "scheduled", false, 0, 0, 0},
	} {
		m := byID[tc.id]
		if m.Status != tc.status || m.HasResult != tc.hasResult || m.WinsA != tc.winsA || m.WinsB != tc.winsB || m.Overtime != tc.overtm {
			t.Errorf("match %d = %s hasResult %v %d:%d with %d OT games, want %s %v %d:%d with %d",
				tc.id, m.Status, m.HasResult, m.WinsA, m.WinsB, m.Overtime, tc.status, tc.hasResult, tc.winsA, tc.winsB, tc.overtm)
		}
	}
	live := byID[123]
	if live.MatchDate == nil || *live.MatchDate != "2026-11-04T19:30" || *live.ScheduledAt != "2026-11-04T18:30:00Z" ||
		live.Spieltag != "5" || live.Division != "1" || live.DivisionNo != 1 || !live.IsLive || !live.Featured ||
		live.StreamURL == nil || live.IsPlayoff || live.StageLabel != nil || live.SlugA != "bernsteinbande" {
		t.Errorf("live match = %+v", live)
	}

	finals := getJSON[matchesResponse](t, a, "/api/public/matches?season=1")
	for _, m := range finals.Matches {
		if m.ID == 93 && (m.Spieltag != "Finale" || !m.IsPlayoff || *m.StageLabel != "Finale" || m.Deciders != 1 || m.MatchdayID == nil) {
			t.Errorf("final = %+v", m)
		}
		if m.ID == 100 && (m.Spieltag != "Quali-Relegation" || m.IsPlayoff || m.Division != "2") {
			t.Errorf("qualifier relegation = %+v", m)
		}
	}
}

func TestMatchesWithoutSeasons(t *testing.T) {
	a, _ := newTestAPI(t)
	for _, path := range []string{"/api/public/matches", "/api/public/matches?season=current"} {
		resp := getJSON[matchesResponse](t, a, path)
		if resp.Matches == nil || len(resp.Matches) != 0 || resp.Matchdays == nil || resp.SeasonOptions == nil {
			t.Errorf("GET %s = %+v", path, resp)
		}
	}
}

func TestMatchRecap(t *testing.T) {
	a := seededAPI(t)
	m := getJSON[matchDetailResponse](t, a, "/api/public/match/106")
	if m.Mode != "recap" || m.Status != "finished" || *m.ScoreA != 2 || *m.ScoreB != 3 || *m.Winner != "B" ||
		m.Division != "1" || m.DivisionLabel != "Division 1" || m.Spieltag != "2" || m.SeasonName != "Saison 2" ||
		m.Matchday.No != 2 || *m.MatchDate != "2026-09-21T20:30" || len(m.Tables) != 3 {
		t.Fatalf("match 106 = %+v", m)
	}
	t1, t3 := m.Tables[0], m.Tables[2]
	if t1.Tisch != 1 || t1.A.Wins != 2 || t1.B.Wins != 0 || *t1.A.InkLabel != "Amber / Amethyst" ||
		fmt.Sprint(t1.B.Inks) != "[Emerald Steel]" || t1.A.ImageURL != nil || *t1.A.PlayerSlug == "" {
		t.Errorf("table 1 = %+v", t1)
	}
	if len(t3.Games) != 1 || !t3.Games[0].Overtime || t3.Games[0].Winner != "B" || *t3.Games[0].OnPlay != "A" || !t3.HasResult {
		t.Errorf("table 3 = %+v, want one overtime game won by B, finished", t3)
	}

	draw := getJSON[matchDetailResponse](t, a, "/api/public/match/111")
	if *draw.Winner != "D" || draw.Tables[2].Games[0].Winner != "D" || draw.Tables[2].A.Wins != 0 || draw.Tables[2].B.Wins != 0 {
		t.Errorf("match 111 = %+v, want a draw with a drawn OT game", draw)
	}

	final := getJSON[matchDetailResponse](t, a, "/api/public/match/93")
	decider := final.Tables[3]
	if !final.IsPlayoff || *final.StageLabel != "Finale" || final.Deciders != 1 || *final.Winner != "B" ||
		!decider.IsDecider || decider.Tisch != 4 || !decider.HasResult || final.VodURL == nil {
		t.Errorf("final = %+v", final)
	}
}

func TestMatchForfeitsAndAwards(t *testing.T) {
	a := seededAPI(t)
	forfeit := getJSON[matchDetailResponse](t, a, "/api/public/match/18")
	t2 := forfeit.Tables[1]
	if t2.B.Player != nil || t2.B.Ink != nil || len(t2.B.Inks) != 0 || len(t2.Games) != 2 || !t2.Games[0].Awarded || forfeit.Awarded {
		t.Errorf("forfeited table = %+v", t2)
	}
	awarded := getJSON[matchDetailResponse](t, a, "/api/public/match/157")
	if !awarded.Awarded || *awarded.ScoreA != 6 || len(awarded.Tables) != 0 {
		t.Errorf("awarded match = %+v", awarded)
	}
}

func TestMatchBeforeItsResultIsPublished(t *testing.T) {
	a := seededAPI(t)
	live := getJSON[matchDetailResponse](t, a, "/api/public/match/123")
	if live.Mode != "live" || live.Winner != nil || *live.ScoreA != 1 || *live.ScoreB != 4 || live.Tables[2].HasResult || !live.Tables[1].HasResult {
		t.Errorf("live match = %+v", live)
	}
	for _, id := range []int{124, 126} {
		m := getJSON[matchDetailResponse](t, a, fmt.Sprintf("/api/public/match/%d", id))
		if m.Mode != "preview" || m.ScoreA != nil || m.Winner != nil || len(m.Tables) != 0 || m.Awarded {
			t.Errorf("match %d = %+v, want a preview without the result", id, m)
		}
	}
}

func TestMatchDecksAfterTheMatch(t *testing.T) {
	a := seededAPI(t)
	m := getJSON[matchDetailResponse](t, a, "/api/public/match/106")
	// Decks come by submission order, which isn't the table order.
	var slots []string
	for _, side := range []string{"a", "b"} {
		for _, d := range m.Decks[side] {
			slots = append(slots, fmt.Sprintf("%s%d %s %d", side, d.SlotIndex, *d.PlayerName, d.CardCount))
		}
	}
	if fmt.Sprint(slots) != "[a1 Smilla Werner 61 a2 Imke Schmitt 60 a3 Svea Krüger 60 b1 Hedda Werner 60 b2 Leon Schmitt 60 b3 Mira Hartmann 60]" {
		t.Errorf("decks = %v", slots)
	}
	if d := m.Decks["a"][0]; d.PlayerSlug == "" || len(d.Inks) != 2 || d.DeckID == 0 {
		t.Errorf("deck = %+v", d)
	}
	for _, id := range []int{123, 124} {
		if mm := getJSON[matchDetailResponse](t, a, fmt.Sprintf("/api/public/match/%d", id)); len(mm.Decks["a"])+len(mm.Decks["b"]) != 0 {
			t.Errorf("match %d (%s) shows decks %+v", id, mm.Status, mm.Decks)
		}
	}
}

func TestMatchRejectsBadIDs(t *testing.T) {
	a := seededAPI(t)
	for path, code := range map[string]int{
		"/api/public/match/999": http.StatusNotFound,
		"/api/public/match/x":   http.StatusBadRequest,
		"/api/public/match/0":   http.StatusBadRequest,
	} {
		if rec := get(t, a, path); rec.Code != code {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, code)
		}
	}
}

func TestCalendarFeed(t *testing.T) {
	a := seededAPI(t)
	rec := get(t, a, "/calendar.ics?team=bernsteinbande")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/calendar; charset=utf-8" || rec.Header().Get("ETag") == "" {
		t.Fatalf("GET = %d %v", rec.Code, rec.Header())
	}
	if !strings.HasPrefix(body, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(body, "END:VCALENDAR\r\n") ||
		strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatalf("not CRLF-delimited iCalendar:\n%s", body)
	}
	unfolded := strings.ReplaceAll(body, "\r\n ", "")
	for _, want := range []string{
		"X-WR-CALNAME:Inkwell – Bernsteinbande\r\n",
		"UID:match-123@inkwell\r\nDTSTAMP:",
		"DTSTART:20261104T183000Z\r\nDTEND:20261104T203000Z\r\n",
		"SUMMARY:Bernsteinbande – Die Wandelnden Laternen\r\n",
		`DESCRIPTION:Spieltag 5\, Division 1\nStream: https://twitch.example/inkwell` + "\r\n",
		"URL:https://liga.example/match/123\r\n",
	} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("feed lacks %q", want)
		}
	}
	if n := strings.Count(body, "BEGIN:VEVENT"); n < 10 || n > 25 {
		t.Errorf("%d events for one team", n)
	}
	if strings.Contains(body, "Tintenfische Köln – Glimmer Gang") {
		t.Error("feed has another team's match")
	}
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d octets: %q", len(line), line)
		}
	}

	all := get(t, a, "/calendar.ics").Body.String()
	if !strings.Contains(all, "X-WR-CALNAME:Inkwell – Spielplan") || !strings.Contains(strings.ReplaceAll(all, "\r\n ", ""), "(3:4)") {
		t.Error("full feed lacks its name or a final score")
	}
	if rec := get(t, a, "/calendar.ics?team=nope"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown team = %d", rec.Code)
	}
}

func TestICSFoldingKeepsUTF8Whole(t *testing.T) {
	var w icsWriter
	line := "SUMMARY:" + strings.Repeat("ä", 60)
	w.line(line)
	out := w.String()
	for _, part := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(part) > 75 {
			t.Errorf("part of %d octets", len(part))
		}
		if strings.ToValidUTF8(part, "?") != part {
			t.Errorf("part splits a character: %q", part)
		}
	}
	if strings.ReplaceAll(out, "\r\n ", "") != line+"\r\n" {
		t.Errorf("unfolds to %q", out)
	}
	if icsText("a,b;c\\d\ne") != `a\,b\;c\\d\ne` {
		t.Errorf("icsText = %q", icsText("a,b;c\\d\ne"))
	}
}

func TestMatchOnPlayIsNullWhenNotRecorded(t *testing.T) {
	a, s := seeded(t)
	exec(t, s, "UPDATE games SET a_on_play = NULL WHERE match_id = 106 AND table_no = 1 AND game_no = 1")
	m := getJSON[matchDetailResponse](t, a, "/api/public/match/106")
	g1, g2 := m.Tables[0].Games[0], m.Tables[0].Games[1]
	if g1.OnPlay != nil || g2.OnPlay == nil {
		t.Errorf("table 1 games = %+v, want onPlay null for game 1 only", m.Tables[0].Games)
	}
	if body := get(t, a, "/api/public/match/106").Body.String(); !strings.Contains(body, `"onPlay":null`) {
		t.Errorf("match 106 doesn't send onPlay null:\n%s", body)
	}
}
