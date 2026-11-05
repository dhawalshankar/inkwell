package importer

import (
	"slices"
	"strings"
	"testing"
)

func TestDetectAliasesOnTheFixture(t *testing.T) {
	snap, _ := fetchFixture(t)
	got := DetectAliases(snap, nil)
	if len(got) != 1 || got[0].Alias != "nova" || got[0].Canonical != "owl-nova" || got[0].Reason == "" {
		t.Errorf("suggestions %+v", got)
	}
	if got := DetectAliases(snap, novaAlias); len(got) != 0 {
		t.Errorf("suggestions with the alias known: %+v", got)
	}
}

func eloSnapshot(rosters map[int][]EloPlayer) *Snapshot {
	snap := &Snapshot{Elo: map[int]*EloRanking{}, MatchDetails: map[int]*MatchDetail{}}
	for s, players := range rosters {
		snap.Seasons = append(snap.Seasons, s)
		snap.Elo[s] = &EloRanking{Season: s, Divisions: []EloDivision{{Division: "1", Players: players}}}
	}
	slices.Sort(snap.Seasons)
	snap.CurrentSeason = snap.Seasons[len(snap.Seasons)-1]
	return snap
}

func TestDetectAliasesByTeamTag(t *testing.T) {
	short := "AO"
	snap := eloSnapshot(map[int][]EloPlayer{
		1: {{Slug: "nova", Name: "Nova", TeamName: "Amber Owls"}},
		2: {{Slug: "ao-nova", Name: "AO Nova", TeamName: "Amber Owls"}},
	})
	snap.Teams = []Team{{ID: 1, Name: "Amber Owls", Short: &short}}
	got := DetectAliases(snap, nil)
	if len(got) != 1 || got[0].Alias != "nova" || got[0].Canonical != "ao-nova" {
		t.Errorf("suggestions %+v", got)
	}
}

func TestDetectAliasesByFoldedName(t *testing.T) {
	snap := eloSnapshot(map[int][]EloPlayer{
		1: {{Slug: "zoe-1", Name: "Zoë", TeamName: "Lantern Lynx"}, {Slug: "kit", Name: "Kit", TeamName: "Lantern Lynx"}},
		2: {{Slug: "zoe", Name: "zoe", TeamName: "Lantern Lynx"}, {Slug: "kit", Name: "Kit", TeamName: "Lantern Lynx"}},
		3: {{Slug: "k-i-t", Name: "Kit", TeamName: "Copper Foxes"}},
	})
	got := DetectAliases(snap, nil)
	if len(got) != 1 || got[0].Alias != "zoe-1" || got[0].Canonical != "zoe" {
		t.Errorf("suggestions %+v", got)
	}
}

func TestDetectAliasesByLineupName(t *testing.T) {
	snap := eloSnapshot(map[int][]EloPlayer{
		1: {{Slug: "frost", Name: "Frost", TeamName: "Frost Ferrets"}},
	})
	other := "frosty"
	snap.Matches = []MatchListing{{ID: 1, Season: 1, TeamA: "Frost Ferrets", TeamB: "Lantern Lynx"}}
	snap.MatchDetails[1] = &MatchDetail{Mode: "recap", ID: 1,
		TeamA: TeamRef{Name: "Frost Ferrets"}, TeamB: TeamRef{Name: "Lantern Lynx"},
		Tables: []MatchTable{{Tisch: 1, A: TableSide{Player: "FROST", PlayerSlug: &other}}}}
	got := DetectAliases(snap, nil)
	if len(got) != 1 || got[0].Alias != "frosty" || got[0].Canonical != "frost" {
		t.Errorf("suggestions %+v", got)
	}
	if got := DetectAliases(snap, map[string]string{"frosty": "frost"}); len(got) != 0 {
		t.Errorf("suggestions with the alias known: %+v", got)
	}
}

func TestDetectAliasesByATaggedLineupSlug(t *testing.T) {
	snap := eloSnapshot(map[int][]EloPlayer{
		1: {{Slug: "pebble", Name: "Pebble", TeamName: "Copper Foxes"}},
		2: {{Slug: "mm-pebble", Name: "MM_Pebble", TeamName: "Moss Moles"}},
	})
	slug := "mm-pebble"
	snap.Matches = []MatchListing{{ID: 1, Season: 1, TeamA: "Copper Foxes", TeamB: "Lantern Lynx"}}
	snap.MatchDetails[1] = &MatchDetail{Mode: "recap", ID: 1,
		TeamA: TeamRef{Name: "Copper Foxes"}, TeamB: TeamRef{Name: "Lantern Lynx"},
		Tables: []MatchTable{{Tisch: 1, A: TableSide{Player: "MM_Pebble", PlayerSlug: &slug}}}}
	got := DetectAliases(snap, nil)
	if len(got) != 1 || got[0].Alias != "pebble" || got[0].Canonical != "mm-pebble" {
		t.Errorf("suggestions %+v", got)
	}
}

func TestDetectAliasesBySamePhoto(t *testing.T) {
	photo := func(id string) *string { u := "https://lh3.googleusercontent.com/d/" + id; return &u }
	snap := eloSnapshot(map[int][]EloPlayer{
		1: {
			{Slug: "digger", Name: "Digger", TeamName: "Moss Moles", ImageURL: photo("digger")},
			{Slug: "tunnel", Name: "Tunnel", TeamName: "Moss Moles", ImageURL: photo("loam")},
			{Slug: "fizz", Name: "Fizz", TeamName: "Moss Moles", ImageURL: photo("strangers")},
			{Slug: "pebble", Name: "Pebble", TeamName: "Moss Moles", ImageURL: photo("tagged")},
		},
		2: {
			{Slug: "mm-burrower", Name: "MM | Burrower", TeamName: "Moss Moles", ImageURL: photo("digger")},
			{Slug: "loam", Name: "Loam", TeamName: "Moss Moles", ImageURL: photo("loam")},
			{Slug: "silt", Name: "Silt", TeamName: "Lantern Lynx", ImageURL: photo("silt")},
			{Slug: "buzz", Name: "Buzz", TeamName: "Lantern Lynx", ImageURL: photo("strangers")},
			{Slug: "ll-pebble", Name: "LL Pebble", TeamName: "Lantern Lynx", ImageURL: photo("tagged")},
		},
	})
	lineupSlug := "clod"
	snap.Matches = []MatchListing{{ID: 1, Season: 2, TeamA: "Moss Moles", TeamB: "Lantern Lynx"}}
	snap.MatchDetails[1] = &MatchDetail{Mode: "recap", ID: 1,
		TeamA: TeamRef{Name: "Moss Moles"}, TeamB: TeamRef{Name: "Lantern Lynx"},
		Tables: []MatchTable{{Tisch: 1, A: TableSide{Player: "Clod", PlayerSlug: &lineupSlug, ImageURL: photo("loam")}}}}

	got := DetectAliases(snap, nil)
	want := map[[2]string]string{
		{"digger", "mm-burrower"}: "same photo only, check",
		{"pebble", "ll-pebble"}:   "same photo only, check",
	}
	if len(got) != len(want) {
		t.Fatalf("suggestions %+v", got)
	}
	for _, g := range got {
		if reason, ok := want[[2]string{g.Alias, g.Canonical}]; !ok || !strings.Contains(g.Reason, reason) {
			t.Errorf("suggestion %+v", g)
		}
	}
}
