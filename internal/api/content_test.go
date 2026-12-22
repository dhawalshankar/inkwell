package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// Saison 2 (current): matchday 1 complete, matchday 2 half played, a semifinal.
// Saison 1: one finished match and its final. Plus posts in every state.
const contentFixture = `
	INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
	INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'),
		(3, 'ducks', 'Puddle Ducks'), (4, 'owls', 'Night Owls');
	INSERT INTO season_teams (season_id, team_id, division) VALUES
		(2, 1, 1), (2, 2, 1), (2, 3, 2), (2, 4, 2), (1, 1, 1), (1, 2, 1);
	INSERT INTO players (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B'), (3, 'c', 'C'), (4, 'd', 'D');
	INSERT INTO matchdays (id, season_id, no, date_from, date_to, set_no) VALUES
		(1, 2, 1, '2026-09-07', '2026-09-20', 10), (2, 2, 2, '2026-09-21', '2026-10-04', 10), (3, 1, 1, NULL, NULL, NULL);
	INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, published, has_result, score_a, score_b) VALUES
		(1, 2, 1, 'regular', 1, 2, '2026-09-08T18:00:00Z', 1, 1, NULL, NULL),
		(2, 2, 1, 'regular', 3, 4, '2026-09-09T18:00:00Z', 1, 1, NULL, NULL),
		(3, 2, 2, 'regular', 2, 1, '2026-09-22T18:00:00Z', 1, 1, NULL, NULL),
		(4, 2, 2, 'regular', 4, 3, '2026-09-23T18:00:00Z', 0, 1, NULL, NULL),
		(5, 2, NULL, 'semi1', 1, 2, '2026-12-01T18:00:00Z', 1, 1, NULL, NULL),
		(6, 1, 3, 'regular', 1, 2, '2025-09-08T18:00:00Z', 1, 1, 0, 6),
		(7, 1, NULL, 'final', 2, 1, '2025-12-08T18:00:00Z', 1, 1, NULL, NULL);
	INSERT INTO pairings (match_id, table_no, player_a, player_b, ink_a, ink_b) VALUES
		(1, 1, 1, 2, 'amber_steel', 'emerald'), (1, 2, 1, 2, 'amber_steel', 'emerald'), (1, 3, 1, 2, NULL, NULL),
		(2, 1, 3, 4, 'ruby', 'sapphire'), (2, 2, 3, 4, NULL, NULL), (3, 1, 2, 1, NULL, NULL), (4, 1, 4, 3, NULL, NULL),
		(5, 1, 1, 2, NULL, NULL), (7, 1, 2, 1, NULL, NULL);
	INSERT INTO games (match_id, table_no, game_no, a_on_play, winner, overtime, awarded) VALUES
		-- Match 1: Crows 3:1 Bears, table 3 one drawn OT game.
		(1, 1, 1, 1, 'a', 0, 0), (1, 1, 2, 0, 'a', 0, 0), (1, 2, 1, 1, 'a', 0, 0), (1, 2, 2, 0, 'b', 0, 0),
		(1, 3, 1, 1, 'draw', 1, 0),
		-- Match 2: Ducks 0:4 Owls, the clearer win.
		(2, 1, 1, 1, 'b', 0, 0), (2, 1, 2, 0, 'b', 0, 0), (2, 2, 1, 1, 'b', 0, 0), (2, 2, 2, 0, 'b', 1, 0),
		-- Match 3: Bears 1:1 Crows.
		(3, 1, 1, 1, 'a', 0, 0), (3, 1, 2, 0, 'b', 0, 0),
		(4, 1, 1, 1, 'a', 0, 0),
		(5, 1, 1, 1, 'a', 0, 0),
		(7, 1, 1, 1, 'b', 0, 0), (7, 1, 2, 0, 'b', 0, 0); -- the final: Crows (team B) win 2:0
	INSERT INTO news (id, slug, title, body, season_id, published_at, pinned) VALUES
		(1, 'old', 'Alt', 'x', NULL, '2025-01-01T00:00:00Z', 0),
		(2, 'new', 'Neu', 'x', 2, '2026-09-01T00:00:00Z', 0),
		(3, 'pinned', 'Oben', 'x', NULL, '2024-01-01T00:00:00Z', 1),
		(4, 'later', 'Später', 'x', NULL, '2099-01-01T00:00:00Z', 0),
		(5, 'draft', 'Entwurf', 'x', NULL, NULL, 0),
		(6, 's1', 'Saison 1', 'x', 1, '2025-12-09T00:00:00Z', 0),
		(7, 'bad', 'Kaputt', 'x', NULL, 'gestern', 0);
`

func postSlugs(resp newsResponse) string {
	slugs := make([]string, len(resp.Posts))
	for i, p := range resp.Posts {
		slugs[i] = p.Slug
	}
	return strings.Join(slugs, ",")
}

func TestNews(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, contentFixture)
	rec := get(t, a, "/api/public/news")
	if rec.Header().Get("ETag") != "" {
		t.Errorf("news has an ETag; a scheduled post would stay hidden behind it")
	}
	resp := getJSON[newsResponse](t, a, "/api/public/news")
	if resp.Season == nil || *resp.Season != 2 || len(resp.SeasonOptions) != 2 {
		t.Fatalf("season = %v, options %v", resp.Season, resp.SeasonOptions)
	}
	if got := postSlugs(resp); got != "pinned,new,old" {
		t.Errorf("posts = %s, want pinned first, then newest, without scheduled, drafts and other seasons", got)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("items = %+v, want matchdays 2 and 1", resp.Items)
	}
	md2, md1 := resp.Items[0], resp.Items[1]
	if md2.Spieltag != "2" || md2.Scheduled != 2 || len(md2.Matches) != 1 || md2.Draws != 1 {
		t.Errorf("matchday 2 = %+v", md2)
	}
	if want := "Spieltag 2: Bramble Badgers und Soot Crows trennen sich 1:1"; md2.Headline != want {
		t.Errorf("headline = %q, want %q", md2.Headline, want)
	}
	if want := "Vom 2. Spieltag sind 1 von 2 Matches gespielt, in Division 1."; md2.Intro != want {
		t.Errorf("intro = %q, want %q", md2.Intro, want)
	}
	if want := "Spieltag 1: Night Owls gewinnt 4:0 gegen Puddle Ducks"; md1.Headline != want {
		t.Errorf("headline = %q, want %q", md1.Headline, want)
	}
	if want := "Am 1. Spieltag wurden 2 Matches in Division 1 und 2 gespielt. " +
		"Den deutlichsten Sieg holte Night Owls mit 4:0 gegen Puddle Ducks."; md1.Intro != want {
		t.Errorf("intro = %q, want %q", md1.Intro, want)
	}
	if md1.HeadlineMatchID != 2 || *md1.DateFrom != "2026-09-07" || *md1.SetNo != 10 {
		t.Errorf("matchday 1 = %+v", md1)
	}
	m := md1.Matches[0]
	if got := fmt.Sprintf("%s %d %d %s %s %s %s %d", m.TeamA, m.WinsA, m.WinsB, m.TeamB, m.Division, *m.MatchDate, m.SlugA, m.Overtime); got !=
		"Soot Crows 3 1 Bramble Badgers 1 2026-09-08T20:00 crows 1" {
		t.Errorf("match = %s", got)
	}

	old := getJSON[newsResponse](t, a, "/api/public/news?season=1")
	if got := postSlugs(old); got != "pinned,s1,old" {
		t.Errorf("Saison 1 posts = %s", got)
	}
	if len(old.Items) != 1 || old.Items[0].Headline != "Spieltag 1: Bramble Badgers gewinnt 6:0 gegen Soot Crows" ||
		!old.Items[0].Matches[0].Awarded {
		t.Errorf("Saison 1 items = %+v", old.Items)
	}
}

func TestNewsEmpty(t *testing.T) {
	a, _ := newTestAPI(t)
	resp := getJSON[newsResponse](t, a, "/api/public/news")
	if resp.Season != nil || resp.Items == nil || resp.Posts == nil || len(resp.Items) != 0 {
		t.Fatalf("news = %+v", resp)
	}
}

func TestRecapText(t *testing.T) {
	for _, c := range []struct {
		scores [][2]int
		want   string
	}{
		{[][2]int{{3, 3}}, "Spieltag 4: T0 und U0 trennen sich 3:3|Am 4. Spieltag wurde 1 Match in Division 1 gespielt."},
		{[][2]int{{3, 3}, {2, 2}}, "Spieltag 4: T0 und U0 trennen sich 3:3|" +
			"Am 4. Spieltag wurden 2 Matches in Division 1 gespielt. Alle endeten unentschieden."},
		// The first of two as clear wins.
		{[][2]int{{2, 4}, {4, 2}, {3, 3}, {3, 3}}, "Spieltag 4: U0 gewinnt 4:2 gegen T0|" +
			"Am 4. Spieltag wurden 4 Matches in Division 1 gespielt. Den deutlichsten Sieg holte U0 mit 4:2 gegen T0. " +
			"2 endeten unentschieden."},
	} {
		ms := scoredMatches(c.scores)
		h, intro, _ := recapText(4, len(ms), ms)
		if got := h + "|" + intro; got != c.want {
			t.Errorf("%v:\n got %s\nwant %s", c.scores, got, c.want)
		}
	}
	byGames := scoredMatches([][2]int{{2, 2}})
	byGames[0].DuelResult = store.DuelResult{IsDuel: true, DecidedBy: store.DachByGames, DuelWinner: "b", DuelGamesA: 4, DuelGamesB: 5}
	if h, _, _ := recapText(4, 1, byGames); h != "Spieltag 4: U0 gewinnt 2:2 gegen T0 (5:4 nach Spielen)" {
		t.Errorf("duel decided on games: %s", h)
	}
	if got := joinAnd([]string{"1", "2", "3"}); got != "1, 2 und 3" {
		t.Errorf("joinAnd = %q", got)
	}
}

func TestPage(t *testing.T) {
	a, s := newTestAPI(t)
	resp := getJSON[pageResponse](t, a, "/api/public/page/impressum")
	if resp.Title != "Impressum" || resp.Body != "" || resp.UpdatedAt != nil {
		t.Errorf("impressum = %+v, want the migration's empty page", resp)
	}
	exec(t, s, "UPDATE pages SET body = '# Hallo', updated_at = '2026-11-01T10:00:00Z' WHERE slug = 'regelwerk'")
	resp = getJSON[pageResponse](t, a, "/api/public/page/regelwerk")
	if resp.Body != "# Hallo" || *resp.UpdatedAt != "2026-11-01T10:00:00Z" {
		t.Errorf("regelwerk = %+v", resp)
	}
	if rec := get(t, a, "/api/public/page/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown page = %d", rec.Code)
	}
}

func TestRecap(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, contentFixture)
	cur := getJSON[recapResponse](t, a, "/api/public/recap")
	if *cur.Season != 2 || !cur.IsCurrent || cur.Complete {
		t.Errorf("current recap = %+v", cur)
	}
	tot := cur.Totals
	if got := fmt.Sprint(tot.Matches, tot.Scheduled, tot.Games, tot.OvertimeGames, tot.DrawnGames, tot.Players); got != "4 5 12 2 1 4" {
		t.Errorf("totals (matches scheduled games ot drawn players) = %s", got)
	}
	if len(cur.Divisions) != 2 || cur.Divisions[0].Leader.Slug != "crows" || cur.Divisions[0].Champion != nil ||
		cur.Divisions[1].Leader.Slug != "owls" || cur.Divisions[1].Leader.GameWins != 4 {
		t.Errorf("divisions = %+v", cur.Divisions)
	}
	if got := len(cur.Divisions[0].TopPlayers); got != 2 {
		t.Errorf("division 1 top players = %d, want A and B", got)
	}
	var wins []string
	for _, m := range cur.BiggestWins {
		wins = append(wins, fmt.Sprintf("%d:%d:%d", m.ID, m.WinsA, m.WinsB))
	}
	if got := strings.Join(wins, ","); got != "2:0:4,1:3:1,5:1:0" {
		t.Errorf("biggest wins = %s, want clearest first, no draws", got)
	}
	if cur.Inks.MostPlayed == nil || cur.Inks.MostPlayed.Combo != "amber_steel" || cur.Inks.Best != nil {
		t.Errorf("inks = %+v", cur.Inks)
	}

	old := getJSON[recapResponse](t, a, "/api/public/recap?season=1")
	d := old.Divisions[0]
	if !old.Complete || d.Champion == nil || d.Champion.Slug != "crows" || d.RunnerUp.Slug != "bears" || d.Third != nil {
		t.Errorf("Saison 1 = %+v, division %+v", old, d)
	}
	if len(old.BiggestWins) != 1 || old.BiggestWins[0].ID != 7 {
		t.Errorf("Saison 1 wins = %+v, want only the final (match 6 was awarded)", old.BiggestWins)
	}
}

func TestRecapEmpty(t *testing.T) {
	a, _ := newTestAPI(t)
	resp := getJSON[recapResponse](t, a, "/api/public/recap")
	if resp.Season != nil || resp.Complete || resp.Divisions == nil || resp.BiggestWins == nil {
		t.Fatalf("recap = %+v", resp)
	}
}

func scoredMatches(scores [][2]int) []store.MatchSummary {
	ms := make([]store.MatchSummary, len(scores))
	for i, sc := range scores {
		ms[i] = store.MatchSummary{ID: int64(i + 1), Division: 1, Published: true, HasResult: true, GamesA: sc[0], GamesB: sc[1],
			TeamA: league.Team{Name: fmt.Sprintf("T%d", i)}, TeamB: league.Team{Name: fmt.Sprintf("U%d", i)}}
	}
	return ms
}
