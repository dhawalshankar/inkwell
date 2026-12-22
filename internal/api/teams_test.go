package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestTeamsLikeTheOriginal(t *testing.T) {
	a := seededAPI(t)
	teams := getJSON[[]teamListItem](t, a, "/api/teams")
	if len(teams) != 24 {
		t.Fatalf("%d teams", len(teams))
	}
	order := func(tm teamListItem) int {
		if tm.DivisionNo == nil {
			return 99
		}
		return *tm.DivisionNo
	}
	bySlug := map[string]teamListItem{}
	for i, tm := range teams {
		bySlug[tm.Slug] = tm
		// Division 1, then 2, then the archive.
		if i > 0 && order(teams[i-1]) > order(tm) {
			t.Errorf("%s (%s) after %s (%s)", tm.Slug, tm.Division, teams[i-1].Slug, teams[i-1].Division)
		}
	}
	if k := bySlug["tintenfische-koeln"]; k.Division != "Division 1" || *k.DivisionNo != 1 || k.Active != 1 ||
		*k.Short != "TFK" || k.LogoSlug != nil || k.LogoScale != 1 || k.Players != 6 {
		t.Errorf("tintenfische-koeln = %+v", k)
	}
	if z := bySlug["die-zauberlehrlinge"]; z.Division != "Archiv" || z.DivisionNo != nil || z.Active != 0 || z.Players != 0 {
		t.Errorf("die-zauberlehrlinge = %+v", z)
	}

	first := getJSON[[]teamListItem](t, a, "/api/teams?season=1")
	for _, tm := range first {
		if tm.Slug == "neulandfahrer" && tm.Division != "Archiv" {
			t.Errorf("neulandfahrer joined in Saison 2 but is in %s in Saison 1", tm.Division)
		}
		if tm.Slug == "morgentau-muenster" && (!tm.IsQualifier || *tm.DivisionNo != 2) {
			t.Errorf("the qualifier team = %+v", tm)
		}
	}
}

func TestTeamPage(t *testing.T) {
	a := seededAPI(t)
	tm := getJSON[teamDetailResponse](t, a, "/api/public/team/tintenfische-koeln")
	table := getJSON[tableResponse](t, a, "/api/table/1")
	i := slices.IndexFunc(table.Rows, func(r tableRow) bool { return r.Slug == "tintenfische-koeln" })
	row := table.Rows[i]
	if tm.Team.Division != "Division 1" || *tm.Season != 2 || *tm.SeasonName != "Saison 2" || *tm.Rank != row.Rank ||
		tm.Record.Points != row.Points || tm.Record.GameWins != row.GameWins || tm.Record.Played != row.Played {
		t.Errorf("team %+v rank %v record %+v, table row %+v", tm.Team, *tm.Rank, *tm.Record, row)
	}
	if len(tm.Players) != 6 || tm.Players[0].RosterRole != "captain" || tm.Captain == nil || tm.Captain.Slug != tm.Players[0].Slug ||
		tm.Players[len(tm.Players)-1].RosterRole != "sub" || tm.Manager != nil {
		t.Errorf("roster %+v, captain %+v", tm.Players, tm.Captain)
	}
	for _, p := range tm.Players {
		if p.ImageURL != nil {
			t.Errorf("%s has a photo, but the demo seed has none", p.Slug)
		}
	}
	if n := len(tm.Positions); n < 2 || tm.Positions[n-1].Rank != *tm.Rank || table.Progress == nil || tm.Positions[n-1].Matchday != table.Progress.Matchday {
		t.Errorf("positions %+v, rank %d, progress %+v", tm.Positions, *tm.Rank, table.Progress)
	}
	elo := getJSON[eloResponse](t, a, "/api/public/elo")
	for _, p := range tm.Players {
		games, won := 0, 0
		for _, r := range getJSON[playerDetailResponse](t, a, "/api/player/"+p.Slug).Recent {
			if r.Season == *tm.Season {
				games, won = games+r.GamesWon+r.GamesLost+r.GamesDrawn, won+r.GamesWon
			}
		}
		if games == 0 {
			if p.Stats != nil {
				t.Errorf("%s has stats without a game: %+v", p.Slug, p.Stats)
			}
			continue
		}
		var rating *int
		for _, d := range elo.Divisions {
			for _, e := range d.Players {
				if e.Slug == p.Slug {
					rating = &e.Elo
				}
			}
		}
		if st := p.Stats; st == nil || st.Games != games || st.WinRate != percent(won, games)/100 || st.Elo == nil || rating == nil || *st.Elo != *rating {
			t.Errorf("%s: stats %+v, want %d games, %d won, rating %v", p.Slug, st, games, won, rating)
		}
	}
	if len(tm.History) != 2 || tm.History[0].Season != 2 || !tm.History[0].Current || tm.History[1].Rank == nil || tm.History[1].Teams != 10 {
		t.Errorf("history = %+v", tm.History)
	}

	for i, m := range tm.Played {
		if m.Status != "finished" || m.OwnScore == nil || m.Result == nil {
			t.Errorf("played %+v", m)
		}
		if i > 0 && *m.ScheduledAt > *tm.Played[i-1].ScheduledAt {
			t.Errorf("played matches aren't newest first: %d after %d", m.ID, tm.Played[i-1].ID)
		}
	}
	for _, m := range tm.Upcoming {
		if m.Status == "finished" || m.OwnScore != nil || m.Result != nil {
			t.Errorf("upcoming %+v", m)
		}
	}
	if len(tm.Played) == 0 || len(tm.Upcoming) == 0 || len(tm.Played)+len(tm.Upcoming) != 9+9 {
		t.Errorf("%d played, %d upcoming", len(tm.Played), len(tm.Upcoming))
	}

	decks := 0
	for _, s := range tm.InkPreferences {
		decks += s.Decks
		if s.Wins+s.Losses+s.Draws != s.Games || s.Label == "" {
			t.Errorf("ink stat %+v", s)
		}
	}
	// Three tables per finished match, every one with an ink in the seed.
	if decks != 3*len(tm.Played) {
		t.Errorf("%d decks in %d played matches", decks, len(tm.Played))
	}
}

// A relegation into the next season: the rank and its chart stay with the last
// season in a division, the roster and its figures go with the new one.
func TestTeamPageWithARosterOfTheNextSeason(t *testing.T) {
	a := seededAPI(t)
	before := getJSON[teamDetailResponse](t, a, "/api/public/team/tintenfische-koeln")
	exec(t, a.store, `
		UPDATE seasons SET is_current = 0;
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (90, 'Saison 90', '2030-01-01', 1);
		INSERT INTO season_teams (season_id, team_id, division, is_qualifier) SELECT 90, id, 2, 1 FROM teams WHERE slug = 'tintenfische-koeln';
		INSERT INTO rosters (season_id, player_id, team_id) SELECT 90, p.id, t.id FROM players p, teams t WHERE p.slug = 'anton-wolf' AND t.slug = 'tintenfische-koeln';`)
	tm := getJSON[teamDetailResponse](t, a, "/api/public/team/tintenfische-koeln")
	if *tm.Season != 2 || !slices.Equal(tm.Positions, before.Positions) {
		t.Errorf("season %d, positions %+v, want %+v", *tm.Season, tm.Positions, before.Positions)
	}
	if *tm.RosterSeasonName != "Saison 90" || len(tm.Players) != 1 || tm.Players[0].Stats != nil {
		t.Errorf("roster of %s: %+v", *tm.RosterSeasonName, tm.Players)
	}
}

func TestTeamPageOfAnArchivedTeam(t *testing.T) {
	a := seededAPI(t)
	tm := getJSON[teamDetailResponse](t, a, "/api/public/team/die-zauberlehrlinge")
	if tm.Team.Division != "Archiv" || tm.Team.DivisionNo != nil || tm.Active || *tm.Season != 1 || *tm.Rank != 10 ||
		len(tm.Players) == 0 || len(tm.Upcoming) != 0 {
		t.Errorf("team %+v season %v rank %v, %d players, %d upcoming", tm.Team, *tm.Season, *tm.Rank, len(tm.Players), len(tm.Upcoming))
	}
	// The qualifier team isn't in Saison 1's table, so it has no rank there.
	q := getJSON[teamDetailResponse](t, a, "/api/public/team/morgentau-muenster")
	if len(q.History) != 2 || !q.History[1].IsQualifier || q.History[1].Rank != nil || q.History[1].Record != nil {
		t.Errorf("qualifier history = %+v", q.History)
	}
	if rec := get(t, a, "/api/public/team/gibt-es-nicht"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown team = %d", rec.Code)
	}
}

func TestTeamPageHidesUnpublishedResults(t *testing.T) {
	a := seededAPI(t)
	tm := getJSON[teamDetailResponse](t, a, "/api/public/team/mondlicht-mainz")
	for _, m := range tm.Played {
		if m.ID == 124 {
			t.Errorf("unpublished match 124 is among the played ones")
		}
	}
	i := slices.IndexFunc(tm.Upcoming, func(m teamMatch) bool { return m.ID == 124 })
	if i < 0 || tm.Upcoming[i].Status != "pending" || tm.Upcoming[i].OwnScore != nil {
		t.Errorf("match 124 among the upcoming = %+v", tm.Upcoming)
	}
}

func TestPlayersIndex(t *testing.T) {
	a := seededAPI(t)
	resp := getJSON[playersResponse](t, a, "/api/players/index")
	if *resp.Season != 2 || *resp.CurrentSeason != 2 || len(resp.Players) != 120 || len(resp.SeasonOptions) != 2 {
		t.Fatalf("season %v, %d players", resp.Season, len(resp.Players))
	}
	for i, p := range resp.Players {
		if p.ImageURL != nil || p.Team.Slug == "" || p.Team.Division == "" {
			t.Errorf("player %+v", p)
		}
		if i > 0 && strings.ToLower(p.Name) < strings.ToLower(resp.Players[i-1].Name) {
			t.Errorf("%s after %s", p.Name, resp.Players[i-1].Name)
		}
	}
	old := getJSON[playersResponse](t, a, "/api/players/index?season=1")
	if *old.Season != 1 || !slices.ContainsFunc(old.Players, func(p playerListItem) bool { return p.Slug == "greta-scholz" }) {
		t.Errorf("Saison 1 lacks greta-scholz: %d players", len(old.Players))
	}

	empty, _ := newTestAPI(t)
	if resp := getJSON[playersResponse](t, empty, "/api/players/index"); resp.Season != nil || resp.Players == nil {
		t.Errorf("without seasons = %+v", resp)
	}
}

func TestPlayerPage(t *testing.T) {
	a := seededAPI(t)
	p := getJSON[playerDetailResponse](t, a, "/api/player/anton-wolf")
	if p.Player.Name != "Anton Wolf" || p.CurrentTeam == nil || p.CurrentTeam.Slug != "tintenfische-koeln" ||
		len(p.TeamHistory) != 2 || !p.TeamHistory[0].IsCurrent || p.TeamHistory[0].RosterRole != "captain" {
		t.Errorf("player %+v, team %+v, history %+v", p.Player, p.CurrentTeam, p.TeamHistory)
	}
	st := p.Stats
	won, lost, drawn := 0, 0, 0
	for i, r := range p.Recent {
		won, lost, drawn = won+r.GamesWon, lost+r.GamesLost, drawn+r.GamesDrawn
		if r.TableIndex != r.TableNo-1 || r.Team != "Tintenfische Köln" || r.OpponentPlayer == nil {
			t.Errorf("recent %+v", r)
		}
		if i > 0 && *r.ScheduledAt > *p.Recent[i-1].ScheduledAt {
			t.Errorf("recent isn't newest first")
		}
	}
	if st.Appearances != len(p.Recent) || st.GamesWon != won || st.GamesLost != lost || st.GamesDrawn != drawn ||
		st.GamesPlayed != won+lost+drawn || st.WinRate != float64(won)/float64(won+lost+drawn) || st.Appearances == 0 {
		t.Errorf("stats %+v from %d tables, %d-%d-%d", st, len(p.Recent), won, lost, drawn)
	}
	inkTables := 0
	for _, ip := range p.InkPlay {
		inkTables += ip.Count
	}
	if inkTables != st.Appearances {
		t.Errorf("ink play counts %d tables of %d", inkTables, st.Appearances)
	}

	// Contact data isn't published, though the seed has it.
	if p := getJSON[playerDetailResponse](t, a, "/api/player/rieke-huber"); p.Player.Discord != nil || p.Player.ImageURL != nil {
		t.Errorf("rieke-huber = %+v", p.Player)
	}
	if rec := get(t, a, "/api/player/gibt-es-nicht"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown player = %d", rec.Code)
	}
}

func TestPlayerPageFollowsAnAlias(t *testing.T) {
	a, s := seeded(t)
	if err := s.AddAlias(context.Background(), "anton-w", "anton-wolf", ""); err != nil {
		t.Fatal(err)
	}
	p := getJSON[playerDetailResponse](t, a, "/api/player/anton-w")
	if p.Slug != "anton-wolf" || p.Player.Name != "Anton Wolf" || p.Stats.Appearances == 0 || len(p.PlayedDecks) == 0 {
		t.Errorf("player behind the alias = %s %+v, %d tables, %d decks", p.Slug, p.Player, p.Stats.Appearances, len(p.PlayedDecks))
	}
	title, _, canonical, ok, err := a.PlayerTitle(httptest.NewRequest(http.MethodGet, "/player/anton-w", nil), "anton-w")
	if err != nil || !ok || title != "Anton Wolf" || canonical != "anton-wolf" {
		t.Errorf("PlayerTitle(alias) = %q %q %v %v", title, canonical, ok, err)
	}
}

func TestPlayerTables(t *testing.T) {
	a := seededAPI(t)
	recent := func(slug string, match int64) []recentTable {
		var out []recentTable
		for _, r := range getJSON[playerDetailResponse](t, a, "/api/player/"+slug).Recent {
			if r.MatchID == match {
				out = append(out, r)
			}
		}
		return out
	}
	// Table 2 of match 18 was forfeited: awarded games weren't played.
	if r := recent("lukas-zimmermann", 18); len(r) != 1 || r[0].GamesWon != 0 || r[0].GamesLost != 0 || r[0].OpponentPlayer != nil {
		t.Errorf("forfeited table = %+v", r)
	}
	// Greta Scholz played table 1 and the decider of the qualifier relegation.
	r := recent("greta-scholz", 100)
	if len(r) != 2 || r[0].TableNo != 4 || !r[0].IsDecider || r[0].Spieltag != "Quali-Relegation" || r[1].TableNo != 1 {
		t.Errorf("qualifier relegation = %+v", r)
	}
	if p := getJSON[playerDetailResponse](t, a, "/api/player/greta-scholz"); p.CurrentTeam != nil || len(p.TeamHistory) != 1 {
		t.Errorf("greta-scholz team %+v, history %+v", p.CurrentTeam, p.TeamHistory)
	}
	// Results that aren't public, or not final, are left out.
	if r := recent("liv-maier", 124); len(r) != 0 {
		t.Errorf("unpublished match = %+v", r)
	}
	if r := recent("sophie-lehmann", 123); len(r) != 0 {
		t.Errorf("live match = %+v", r)
	}
}
