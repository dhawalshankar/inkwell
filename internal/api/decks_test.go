package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"inkwell/internal/cards"
)

func seededWithCards(t *testing.T) *API {
	t.Helper()
	a, s := seeded(t)
	if _, err := cards.Sync(context.Background(), s, cards.DirSource("../../testdata/lorcast")); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDecksListsFinishedMatchesOfTheSeason(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[decksResponse](t, a, "/api/public/decks")
	if *resp.Season != 2 || *resp.CurrentSeason != 2 || len(resp.SeasonOptions) != 2 {
		t.Fatalf("season %v of %v", resp.Season, resp.SeasonOptions)
	}
	matches := map[int64]int{}
	for _, d := range resp.Decks {
		matches[d.MatchID]++
		if d.Season != 2 || d.CardCount < 60 || len(d.Inks) != 2 || d.PlayerImage != nil || d.Spieltag == nil ||
			d.TeamSlug != d.SlugA && d.TeamSlug != d.SlugB {
			t.Fatalf("deck %+v", d)
		}
	}
	// Live (123), unpublished (124) and upcoming matches show none.
	if matches[123] != 0 || matches[124] != 0 || matches[106] != 6 || matches[18] != 0 {
		t.Errorf("decks per match %v", matches)
	}
	first, last := resp.Decks[0], resp.Decks[len(resp.Decks)-1]
	if *first.ScheduledAt < *last.ScheduledAt || *last.Spieltag != "1" {
		t.Errorf("not newest first: %v … %v", *first.ScheduledAt, *last.ScheduledAt)
	}

	s1 := getJSON[decksResponse](t, a, "/api/public/decks?season=1")
	knockouts := 0
	for _, d := range s1.Decks {
		if d.Stage != "regular" {
			knockouts++
			if d.Spieltag != nil || d.StageLabel == nil {
				t.Errorf("knockout deck %+v", d)
			}
		}
	}
	// Match 18 had a forfeited table, so one deck fewer.
	if *s1.Season != 1 || knockouts == 0 || s1.Decks[len(s1.Decks)-1].MatchID == 0 {
		t.Errorf("season 1: %d decks, %d from knockouts", len(s1.Decks), knockouts)
	}
	if rec := get(t, a, "/api/public/decks?season=9"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown season = %d", rec.Code)
	}
}

func TestDecksWithoutSeasons(t *testing.T) {
	a, _ := newTestAPI(t)
	resp := getJSON[decksResponse](t, a, "/api/public/decks")
	if resp.Season != nil || resp.Decks == nil || len(resp.Decks) != 0 {
		t.Errorf("decks = %+v", resp)
	}
	if st := getJSON[struct{ Enabled bool }](t, a, "/api/public/decklists-status"); !st.Enabled {
		t.Error("decklists aren't enabled")
	}
}

func deckOfMatch(t *testing.T, a *API, match int64, slot int) deckListItem {
	t.Helper()
	for _, d := range getJSON[decksResponse](t, a, "/api/public/decks").Decks {
		if d.MatchID == match && d.Slot == slot && d.TeamSlug == d.SlugA {
			return d
		}
	}
	t.Fatalf("no deck in slot %d of match %d", slot, match)
	return deckListItem{}
}

func TestDeckDetail(t *testing.T) {
	a := seededWithCards(t)
	item := deckOfMatch(t, a, 106, 1)
	d := getJSON[deckDetailResponse](t, a, fmt.Sprintf("/api/public/deck/%d", item.ID))
	if d.Player != item.Player || d.Match.ID != 106 || *d.Match.Spieltag != "2" || d.Match.Label != "Wunderkammer Kiel vs Nachtfalter · Spieltag 2" ||
		d.Match.SeasonName != "Saison 2" || d.Slot != 1 || d.PlayerImage != nil {
		t.Fatalf("deck %+v", d)
	}
	c := d.Counts
	if c.Total != 61 || c.Unknown != 1 || c.Inkable+c.Uninkable != 60 || c.ByType["Character"] == 0 || c.Distinct != len(cardsOf(d)) {
		t.Errorf("counts %+v", c)
	}
	var types []string
	for _, g := range d.Groups {
		types = append(types, fmt.Sprintf("%s:%d", g.Type, g.Count))
	}
	if !strings.HasPrefix(strings.Join(types, " "), "Character:") || !strings.HasSuffix(strings.Join(types, " "), "Unknown:1") {
		t.Errorf("groups %v", types)
	}
	unknown := d.Groups[len(d.Groups)-1].Cards[0]
	if unknown.Name != "Mysterious Card - Not Printed Yet" || unknown.CardID != nil || unknown.Cost != nil || unknown.ImageURL != nil {
		t.Errorf("unknown card %+v", unknown)
	}
	known := d.Groups[0].Cards[0]
	if known.CardID == nil || *known.ImageURL != "/media/cards/"+*known.CardID || known.Ink == nil || *known.Cost != 1 {
		t.Errorf("card %+v", known)
	}
	sum := 0
	for _, cc := range d.Curve {
		sum += cc.Count
	}
	if sum != 60 || d.Curve[0].Cost != 1 {
		t.Errorf("curve %v", d.Curve)
	}
}

func cardsOf(d deckDetailResponse) []deckCard {
	var out []deckCard
	for _, g := range d.Groups {
		out = append(out, g.Cards...)
	}
	return out
}

// Lines written loosely still find their card.
func TestDeckLinesMatchLoosely(t *testing.T) {
	a := seededWithCards(t)
	found := map[string]bool{}
	for _, item := range getJSON[decksResponse](t, a, "/api/public/decks").Decks {
		if !strings.Contains(item.Ink, "amber") && !strings.Contains(item.Ink, "ruby") {
			continue
		}
		for _, c := range cardsOf(getJSON[deckDetailResponse](t, a, fmt.Sprintf("/api/public/deck/%d", item.ID))) {
			if c.CardID != nil {
				found[c.Name] = true
			}
		}
		if found["Félix Madrigal - Fun-Loving Family Man"] && found["Li Shang - General’s Son"] {
			return
		}
	}
	t.Errorf("loose lines unresolved; found %v", found)
}

func TestDeckWithoutCardsSynced(t *testing.T) {
	a := seededAPI(t)
	item := deckOfMatch(t, a, 106, 2)
	d := getJSON[deckDetailResponse](t, a, fmt.Sprintf("/api/public/deck/%d", item.ID))
	if d.Counts.Total != 60 || d.Counts.Unknown != 60 || len(d.Groups) != 1 || d.Groups[0].Type != "Unknown" || len(d.Curve) != 0 {
		t.Errorf("deck without cards %+v", d.Counts)
	}
}

func TestDeckHiddenUntilTheMatchIsOver(t *testing.T) {
	a, s := seeded(t)
	exec(t, s, `UPDATE matches SET published = 0 WHERE id = 106`)
	for path, code := range map[string]int{
		"/api/public/deck/1":      http.StatusOK, // match 1, finished
		"/api/public/deck/0":      http.StatusBadRequest,
		"/api/public/deck/x":      http.StatusBadRequest,
		"/api/public/deck/999999": http.StatusNotFound,
	} {
		if rec := get(t, a, path); rec.Code != code {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, code)
		}
	}
	for _, d := range getJSON[decksResponse](t, a, "/api/public/decks").Decks {
		if d.MatchID == 106 {
			t.Fatal("deck of an unpublished match listed")
		}
	}
	// Smilla Werner played in 106; her page lists none of its decks now.
	for _, pd := range getJSON[playerDetailResponse](t, a, "/api/player/smilla-werner").PlayedDecks {
		if pd.MatchID == 106 || pd.MatchID == 123 || pd.MatchID == 124 {
			t.Errorf("player page lists the deck of match %d", pd.MatchID)
		}
	}
}

func TestPlayerPlayedDecks(t *testing.T) {
	a := seededAPI(t)
	p := getJSON[playerDetailResponse](t, a, "/api/player/anton-wolf")
	if len(p.PlayedDecks) == 0 {
		t.Fatal("no played decks")
	}
	d := p.PlayedDecks[0]
	if d.DeckID != d.SubmissionID || len(d.Inks) != 2 || !strings.Contains(d.MatchLabel, " vs ") || d.MatchDate == nil {
		t.Errorf("played deck %+v", d)
	}
	for i := 1; i < len(p.PlayedDecks); i++ {
		if *p.PlayedDecks[i].MatchDate > *p.PlayedDecks[i-1].MatchDate {
			t.Errorf("played decks aren't newest first")
		}
	}
}
