package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const statsFixture = `
	INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 1', 1);
	INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'),
		(3, 'ducks', 'Puddle Ducks'), (4, 'owls', 'Night Owls');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 2), (1, 4, 2);
	INSERT INTO players (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B'), (3, 'c', 'C'), (4, 'd', 'D');
	INSERT INTO matchdays (id, season_id, no, set_no) VALUES (1, 1, 1, 10), (2, 1, 2, 11), (3, 1, 3, 11);
	INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, published, has_result, score_a, score_b) VALUES
		(1, 1, 1, 'regular', 1, 2, 1, 1, NULL, NULL),
		(2, 1, 2, 'regular', 3, 4, 1, 1, NULL, NULL),
		(3, 1, NULL, 'final', 1, 2, 1, 1, NULL, NULL),
		(4, 1, 3, 'regular', 1, 2, 0, 1, NULL, NULL),
		(5, 1, 2, 'regular', 2, 1, 1, 1, 0, 6);
	-- Match 1: one combo written in two orders; match 2's table 2 has no inks.
	INSERT INTO pairings (match_id, table_no, player_a, player_b, ink_a, ink_b) VALUES
		(1, 1, 1, 2, 'ruby_amethyst', 'amber_steel'),
		(1, 2, 1, 2, 'amethyst_ruby', 'amber_steel'),
		(2, 1, 3, 4, 'amber_steel', 'emerald'),
		(2, 2, 3, 4, NULL, NULL),
		(3, 1, 1, 2, 'emerald', 'amber_steel'),
		(4, 1, 1, 2, 'emerald', 'amber_steel');
	INSERT INTO games (match_id, table_no, game_no, a_on_play, winner, overtime, awarded) VALUES
		(1, 1, 1, 1, 'a', 0, 0), (1, 1, 2, 0, 'b', 1, 0),
		(1, 2, 1, 1, 'a', 0, 0), (1, 2, 2, 0, 'draw', 1, 0),
		(2, 1, 1, 1, 'b', 0, 0), (2, 1, 2, 0, 'b', 0, 1),
		(2, 2, 1, 1, 'a', 1, 0),
		(3, 1, 1, 1, 'a', 0, 0),
		(4, 1, 1, 1, 'a', 0, 0);
`

func comboList(resp statsResponse) string {
	var s []string
	for _, c := range resp.InkCombos {
		s = append(s, fmt.Sprintf("%s %d %d/%d/%d/%d %v", c.Combo, c.Decks, c.Games, c.Wins, c.Losses, c.Draws, c.Winrate))
	}
	return strings.Join(s, ", ")
}

func TestStats(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, statsFixture)
	resp := getJSON[statsResponse](t, a, "/api/public/stats")

	if resp.Division != "all" || resp.Spieltag != "all" || resp.Set != "all" || *resp.Season != 1 ||
		fmt.Sprint(resp.AvailableSpieltage) != "[1 2]" || fmt.Sprint(resp.Divisions) != "[1 2]" ||
		fmt.Sprint(resp.AvailableSets) != "[{10 Set 10 [1]} {11 Set 11 [2]}]" {
		t.Fatalf("header = %+v", resp)
	}
	// Matches 1, 2 and 5 (awarded without tables); the final and the unpublished
	// match are left out. Match 2 has a table without inks.
	if got := fmt.Sprintf("%+v", resp.Summary); got !=
		"{PublishedMatches:3 MatchesWithInks:1 MatchesWithoutInks:2 TotalSingleGames:6 OvertimeSingleGames:3 OvertimePercent:50 DrawnSingleGames:1 TimedDraws:0}" {
		t.Errorf("summary = %s", got)
	}
	want := "amber_steel 3 5/1/3/1 20, amethyst_ruby 2 4/2/1/1 50, emerald 1 1/1/0/0 100"
	if got := comboList(resp); got != want {
		t.Errorf("combos:\n got %s\nwant %s", got, want)
	}
	if resp.HighlightCombo != nil {
		t.Errorf("no combo has %d decks, highlight = %+v", highlightMinDecks, resp.HighlightCombo)
	}
	if got := fmt.Sprint(resp.OvertimeBySpieltag); got != "[{1 4 2 50} {2 2 1 50}]" {
		t.Errorf("overtime by matchday = %s", got)
	}
}

func TestStatsFilters(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, statsFixture)
	for _, tc := range []struct{ query, combos string }{
		{"division=2", "amber_steel 1 1/0/1/0 0, emerald 1 1/1/0/0 100"},
		{"spieltag=1", "amber_steel 2 4/1/2/1 25, amethyst_ruby 2 4/2/1/1 50"},
		{"set=11", "amber_steel 1 1/0/1/0 0, emerald 1 1/1/0/0 100"},
		{"set=10&division=2", ""},
		{"spieltag=3", ""}, // unpublished
	} {
		resp := getJSON[statsResponse](t, a, "/api/public/stats?"+tc.query)
		if got := comboList(resp); got != tc.combos {
			t.Errorf("%s: combos\n got %s\nwant %s", tc.query, got, tc.combos)
		}
		// The options stay the season's.
		if fmt.Sprint(resp.AvailableSpieltage) != "[1 2]" {
			t.Errorf("%s: matchdays = %v", tc.query, resp.AvailableSpieltage)
		}
	}
	resp := getJSON[statsResponse](t, a, "/api/public/stats?division=1&spieltag=1&set=10")
	if resp.Division != "1" || resp.Spieltag != "1" || resp.Set != float64(10) {
		t.Errorf("echo = %q %q %v", resp.Division, resp.Spieltag, resp.Set)
	}
	for _, q := range []string{"division=x", "spieltag=1.5", "set=eins"} {
		if rec := get(t, a, "/api/public/stats?"+q); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", q, rec.Code)
		}
	}
}

func TestStatsHighlight(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[statsResponse](t, a, "/api/public/stats")
	h := resp.HighlightCombo
	if h == nil {
		t.Fatal("no highlight on the seed")
	}
	for _, c := range resp.InkCombos {
		if c.Decks >= highlightMinDecks && c.Winrate > h.Winrate {
			t.Errorf("%s has %v %% over the highlight's %v %%", c.Combo, c.Winrate, h.Winrate)
		}
	}
	if h.Decks < highlightMinDecks {
		t.Errorf("highlight %+v has fewer than %d decks", h, highlightMinDecks)
	}
}

func TestStatsEmpty(t *testing.T) {
	a, _ := newTestAPI(t)
	resp := getJSON[statsResponse](t, a, "/api/public/stats")
	if resp.Season != nil || resp.InkCombos == nil || resp.AvailableSets == nil || resp.OvertimeBySpieltag == nil {
		t.Fatalf("empty = %+v", resp)
	}
}
