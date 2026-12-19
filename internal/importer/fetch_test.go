package importer

import (
	"context"
	"maps"
	"slices"
	"sync"
	"testing"
)

const fixtureSite = "../../testdata/import/site"

type countingSource struct {
	Source
	mu    sync.Mutex
	paths map[string]int
}

func (c *countingSource) JSON(ctx context.Context, path string, v any) error {
	c.mu.Lock()
	c.paths[path]++
	c.mu.Unlock()
	return c.Source.JSON(ctx, path, v)
}

func fetchFixture(t *testing.T) (*Snapshot, map[string]int) {
	t.Helper()
	src := &countingSource{Source: NewDir(fixtureSite), paths: map[string]int{}}
	snap, err := Fetch(context.Background(), src, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	return snap, src.paths
}

func TestFetchReadsTheWholeSite(t *testing.T) {
	snap, paths := fetchFixture(t)

	if !slices.Equal(snap.Seasons, []int{1, 2}) || snap.CurrentSeason != 2 {
		t.Fatalf("seasons %v, current %d", snap.Seasons, snap.CurrentSeason)
	}
	for _, s := range snap.Seasons {
		for div := 1; div <= 2; div++ {
			if st := snap.Standings[s][div]; st == nil || st.Season != s || len(st.Rows) != 4 {
				t.Errorf("standings of season %d division %d: %+v", s, div, st)
			}
		}
		if snap.Elo[s] == nil || len(snap.Elo[s].Divisions) != 2 {
			t.Errorf("elo of season %d: %+v", s, snap.Elo[s])
		}
		if snap.Postseason[s] == nil || snap.Stats[s] == nil || len(snap.Stats[s].AvailableSets) != 2 {
			t.Errorf("season %d: postseason %+v, stats %+v", s, snap.Postseason[s], snap.Stats[s])
		}
	}
	if rel := snap.Postseason[1].Relegation; len(rel) != 2 || rel[1].TeamB != "Quill Quokkas" {
		t.Errorf("relegation = %+v", rel)
	}

	if len(snap.Teams) != 9 || len(snap.Calendar) != 11 {
		t.Errorf("%d teams, %d calendar events", len(snap.Teams), len(snap.Calendar))
	}
	if d := snap.MatchDetails[29]; d == nil || d.TeamB.Name != "Quill Quokkas" || len(d.Tables) != 3 {
		t.Errorf("relegation match detail = %+v", d)
	}
	if len(snap.Matches) != 28 || len(snap.MatchDetails) != 27 {
		t.Fatalf("%d matches, %d details", len(snap.Matches), len(snap.MatchDetails))
	}
	for _, m := range snap.Matches {
		if d := snap.MatchDetails[m.ID]; (d == nil) != (m.ID == 27 || m.ID == 28) || d != nil && d.ID != m.ID {
			t.Errorf("match %d: detail %+v", m.ID, d)
		}
	}
	if d := snap.MatchDetails[13]; len(d.Tables) != 4 || !d.Tables[3].IsDecider || d.Spieltag != "Halbfinale 1" {
		t.Errorf("semi = %+v", d)
	}
	if d := snap.MatchDetails[26]; d.Mode != "preview" || d.TeamA.Name != "Copper Foxes" || d.MatchDate != nil {
		t.Errorf("unplayed match = %+v", d)
	}
	if l, d := snap.Matches[0], snap.MatchDetails[1]; l.TeamA != d.TeamB.Name || l.WinsA != d.ScoreB {
		t.Errorf("match 1 should be swapped: list %+v, detail %+v", l, d)
	}

	if len(snap.Decks) != 30 || len(snap.DeckDetails) != 30 {
		t.Fatalf("%d decks, %d details", len(snap.Decks), len(snap.DeckDetails))
	}
	for _, d := range snap.Decks {
		if snap.DeckDetails[d.ID] == nil || len(snap.DeckDetails[d.ID].Groups) == 0 {
			t.Errorf("deck %d has no detail", d.ID)
		}
	}

	wantPlayers := []string{
		"antler", "bobcat", "bramble", "coral", "drift", "fang", "fern", "flicker", "frost", "gander", "gauze",
		"grey", "honk", "hoot", "howl", "kit", "lumen", "lupa", "lynxy", "moose", "nova", "owl-nova", "pip",
		"plume", "pouch", "quill", "sable", "saffron", "shelly", "sleet", "slink", "tod", "tortuga", "tufts", "vixen", "weasel",
		"wombat", "wren", "zoe",
	}
	if got := slices.Sorted(maps.Keys(snap.PlayerPages)); !slices.Equal(got, wantPlayers) {
		t.Errorf("player pages %v\nwant %v", got, wantPlayers)
	}
	if !slices.Equal(snap.NotFound, []string{"/api/player/bandit", "/api/player/dusty", "/api/public/match/27", "/api/public/match/28"}) {
		t.Errorf("not found = %v", snap.NotFound)
	}
	if p := snap.PlayerPages["owl-nova"]; p.Player.Name != "Owl Nova" || len(p.TeamHistory) != 2 {
		t.Errorf("owl-nova = %+v", p)
	}
	if len(snap.PlayerIndex) != 32 {
		t.Errorf("%d players in the index", len(snap.PlayerIndex))
	}

	wantTeams := []string{"amber-owls", "copper-foxes", "embers-elks", "frost-ferrets", "glimmer-geese",
		"lantern-lynx", "tide-turtles", "velvet-wolves"}
	if got := slices.Sorted(maps.Keys(snap.TeamPages)); !slices.Equal(got, wantTeams) {
		t.Errorf("team pages %v", got)
	}
	if snap.TeamPages["lantern-lynx"].Captain != nil || snap.TeamPages["amber-owls"].Captain.Name != "Owl Nova" {
		t.Error("captains not read")
	}
	if s := snap.TeamPages["copper-foxes"].Socials; s == nil || deref(s.Instagram) != "@copper_foxes_fixture" || s.Homepage != nil {
		t.Errorf("socials = %+v", s)
	}

	for path, n := range paths {
		if n > 1 {
			t.Errorf("%s fetched %d times", path, n)
		}
	}
}

func TestFetchFailsWithoutTheSeasonList(t *testing.T) {
	if _, err := Fetch(context.Background(), NewDir(t.TempDir()), nil); err == nil {
		t.Fatal("Fetch of an empty site succeeded")
	}
}
