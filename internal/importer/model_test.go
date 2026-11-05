package importer

import (
	"encoding/json"
	"testing"
)

func TestTextTakesStringsAndNumbers(t *testing.T) {
	var v struct {
		A, B, C, D Text
	}
	if err := json.Unmarshal([]byte(`{"A":"Division 1","B":2,"C":null,"D":"Finale"}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "Division 1" || v.B != "2" || v.C != "" || v.D != "Finale" {
		t.Fatalf("decoded %+v", v)
	}
	for _, tc := range []struct {
		t        Text
		n        int
		ok       bool
		division int
		divOK    bool
	}{
		{"Division 1", 0, false, 1, true},
		{"2", 2, true, 2, true},
		{"Finale", 0, false, 0, false},
		{"Halbfinale 1", 0, false, 0, false},
		{"", 0, false, 0, false},
	} {
		if n, ok := tc.t.Int(); n != tc.n || ok != tc.ok {
			t.Errorf("%q.Int() = %d, %v", tc.t, n, ok)
		}
		if n, ok := tc.t.DivisionNo(); n != tc.division || ok != tc.divOK {
			t.Errorf("%q.DivisionNo() = %d, %v", tc.t, n, ok)
		}
	}
}

func TestFlagTakesBoolsAndNumbers(t *testing.T) {
	var v []Flag
	if err := json.Unmarshal([]byte(`[1, 0, true, false, null]`), &v); err != nil {
		t.Fatal(err)
	}
	if !v[0] || v[1] || !v[2] || v[3] || v[4] {
		t.Errorf("decoded %v", v)
	}
}

func TestTeamRefInRecapAndPreview(t *testing.T) {
	var recap, preview MatchDetail
	if err := json.Unmarshal([]byte(`{"mode":"recap","teamA":{"name":"Bramble Badgers","slug":"bramble-badgers","logoSlug":"bramble-badger"},"teamB":{"name":"Paper Moths","slug":"paper-moths","logoSlug":null}}`), &recap); err != nil {
		t.Fatal(err)
	}
	if recap.TeamA.Name != "Bramble Badgers" || recap.TeamA.Slug != "bramble-badgers" || *recap.TeamA.LogoSlug != "bramble-badger" || recap.TeamB.LogoSlug != nil {
		t.Errorf("recap = %+v", recap)
	}
	if err := json.Unmarshal([]byte(`{"mode":"preview","teamA":"Copper Foxes","teamB":"Ember's Elks","logoA":"copper-fox"}`), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.TeamA.Name != "Copper Foxes" || preview.TeamA.Slug != "" || preview.TeamB.Name != "Ember's Elks" || *preview.LogoA != "copper-fox" {
		t.Errorf("preview = %+v", preview)
	}
}

func TestTeamSlugFollowsTheOriginal(t *testing.T) {
	for name, want := range map[string]string{
		"Bramble Badgers":   "bramble-badgers",
		"OWL's Gleam Guild": "owls-gleam-guild",
		"3 Otters TCG":      "3-otters-tcg",
		"Ember’s Elks":      "embers-elks",
		"Zoë & Über Team!":  "zoe-uber-team",
		"  Team  YAK ":      "team-yak",
	} {
		if got := TeamSlug(name); got != want {
			t.Errorf("TeamSlug(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMatchDeckID(t *testing.T) {
	for url, want := range map[string]int{
		"/api/deck-image/120":                     120,
		"https://league.example/api/deck-image/7": 7,
		"/api/deck-pdf/120":                       0,
		"/api/deck-image/":                        0,
	} {
		id, ok := MatchDeck{ImageURL: url}.DeckID()
		if id != want || ok != (want != 0) {
			t.Errorf("DeckID(%q) = %d, %v", url, id, ok)
		}
	}
}
