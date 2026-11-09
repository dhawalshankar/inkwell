package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func communityAPI(t *testing.T) *API {
	t.Helper()
	a, _ := seeded(t)
	a.now = func() time.Time { return time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC) }
	return a
}

func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func hasKeys(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	for _, k := range want {
		if !slices.Contains(got, k) {
			t.Errorf("%s lacks %q (has %v)", what, k, got)
		}
	}
}

type rankingsResp struct {
	Enabled  bool `json:"enabled"`
	Total    int  `json:"total"`
	Rankings []struct {
		PlayerID     int64        `json:"playerId"`
		Name         string       `json:"name"`
		Elo          float64      `json:"elo"`
		EventsPlayed int          `json:"eventsPlayed"`
		Rank         int          `json:"rank"`
		Player       *teamRefJSON `json:"player"`
		HomeStore    *string      `json:"homeStore"`
	} `json:"rankings"`
}

func TestCommunityRankingsShapeAndFilters(t *testing.T) {
	a := communityAPI(t)
	rec := get(t, a, "/api/public/community/rankings")
	wantStatus(t, rec, http.StatusOK, "")
	var raw struct {
		Rankings   []json.RawMessage `json:"rankings"`
		Categories []json.RawMessage `json:"categories"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	hasKeys(t, "rankings", keysOf(t, rec.Body.Bytes()), "enabled", "summary", "seasons", "categories", "activeCutoff", "currentSeasonName", "rankings")
	hasKeys(t, "a ranking row", keysOf(t, raw.Rankings[0]), "playerId", "name", "elo", "eventsPlayed", "wins", "losses", "draws", "homeStore", "rank")
	hasKeys(t, "a category", keysOf(t, raw.Categories[0]), "key", "label", "hint", "factor")

	all := decode[rankingsResp](t, rec.Body.Bytes())
	if !all.Enabled || len(all.Rankings) != 8 || all.Total != 8 {
		t.Fatalf("all = %+v", all)
	}
	for i, row := range all.Rankings {
		if row.Rank != i+1 || i > 0 && row.Elo > all.Rankings[i-1].Elo {
			t.Fatalf("not ordered by rating: %+v", all.Rankings)
		}
	}

	min4 := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings?minEvents=4").Body.Bytes())
	var names []string
	for _, row := range min4.Rankings {
		names = append(names, row.Name)
		if row.EventsPlayed < 4 {
			t.Errorf("%s played %d events", row.Name, row.EventsPlayed)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Lumen", "Mira K.", "Pixelfuchs"}) {
		t.Fatalf("min 4 events = %v", names)
	}

	major := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings?category=major").Body.Bytes())
	if len(major.Rankings) != 6 || major.Rankings[0].Name != "Nachteule" || major.Rankings[0].EventsPlayed != 1 {
		t.Fatalf("major = %+v", major.Rankings)
	}
	locals := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings?category=locals&minEvents=2").Body.Bytes())
	if len(locals.Rankings) != 5 {
		t.Fatalf("locals with 2+ events = %+v", locals.Rankings)
	}

	anton := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings?q=ANTON").Body.Bytes())
	if len(anton.Rankings) != 1 || anton.Rankings[0].Player == nil || anton.Rankings[0].Player.Slug != "anton-wolf" ||
		anton.Rankings[0].EventsPlayed != 3 {
		t.Fatalf("search = %+v", anton.Rankings)
	}
	if got := anton.Rankings[0]; got.HomeStore == nil || *got.HomeStore != "Spielwiese am Dom (Köln)" {
		t.Fatalf("home store = %v", got.HomeStore)
	}

	a.now = func() time.Time { return time.Date(2027, 4, 28, 12, 0, 0, 0, time.UTC) }
	active := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings?active=1").Body.Bytes())
	if len(active.Rankings) != 6 {
		t.Fatalf("active since 28.10.2026 = %+v", active.Rankings)
	}

	for _, bad := range []string{"?category=nope", "?minEvents=-1", "?limit=0", "?season=x"} {
		wantStatus(t, get(t, a, "/api/public/community/rankings"+bad), http.StatusBadRequest, "bad_request")
	}
}

func TestCommunityRankingsAreCached(t *testing.T) {
	a, s := seeded(t)
	first := get(t, a, "/api/public/community/rankings?minEvents=2")
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if rec := get(t, a, "/api/public/community/rankings?minEvents=2", "If-None-Match", etag); rec.Code != http.StatusNotModified {
		t.Fatalf("revalidate = %d", rec.Code)
	}
	exec(t, s, "UPDATE community_players SET name = 'Mira' WHERE id = 1")
	if rec := get(t, a, "/api/public/community/rankings?minEvents=2", "If-None-Match", etag); rec.Code != http.StatusOK {
		t.Fatalf("after a write = %d", rec.Code)
	}
	a.now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	etag = get(t, a, "/api/public/community/rankings").Header().Get("ETag")
	a.now = func() time.Time { return time.Now().Add(72 * time.Hour) }
	if rec := get(t, a, "/api/public/community/rankings", "If-None-Match", etag); rec.Code != http.StatusOK {
		t.Fatalf("a new day must change the tag (the active cutoff moves): %d", rec.Code)
	}
}

func TestCommunityViewIsKeptPerDataVersion(t *testing.T) {
	a, s := seeded(t)
	r := httptest.NewRequest(http.MethodGet, "/api/public/community/rankings", nil)
	first, err := a.communityView(r)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := a.communityView(r); again != first {
		t.Fatal("a second request read the tables again")
	}
	if rp, again := first.ranking("all", 0), first.ranking("", 0); len(rp.list) == 0 || &rp.list[0] != &again.list[0] {
		t.Fatal(`"all" and "" are one ranking, replayed once`)
	}
	exec(t, s, "UPDATE community_players SET name = 'Mira' WHERE id = 1")
	after, err := a.communityView(r)
	if err != nil {
		t.Fatal(err)
	}
	if after == first || after.players[1].Name != "Mira" {
		t.Fatalf("after a write: same view %v, name %q", after == first, after.players[1].Name)
	}
	body := get(t, a, "/api/public/community/rankings?minEvents=1").Body.String()
	if !strings.Contains(body, `"name":"Mira"`) {
		t.Errorf("rankings after the rename = %s", body)
	}
}

func TestCommunityStoresEventsAndPlayers(t *testing.T) {
	a := communityAPI(t)
	var stores struct {
		Enabled bool              `json:"enabled"`
		States  []string          `json:"states"`
		Stores  []json.RawMessage `json:"stores"`
	}
	stores = decode[struct {
		Enabled bool              `json:"enabled"`
		States  []string          `json:"states"`
		Stores  []json.RawMessage `json:"stores"`
	}](t, get(t, a, "/api/public/community/stores").Body.Bytes())
	if len(stores.Stores) != 4 || !slices.Equal(stores.States, []string{"BY", "HH", "NRW", "SN"}) {
		t.Fatalf("stores = %+v", stores)
	}
	hasKeys(t, "a store", keysOf(t, stores.Stores[0]), "id", "name", "city", "state", "events", "lat", "lng")
	if !strings.Contains(string(stores.Stores[0]), `"name":"Spielwiese am Dom"`) || !strings.Contains(string(stores.Stores[0]), `"events":4`) {
		t.Fatalf("most events first: %s", stores.Stores[0])
	}
	filtered := getJSON[struct {
		Stores []struct{ ID int64 } `json:"stores"`
	}](t, a, "/api/public/community/stores?state=BY")
	if len(filtered.Stores) != 1 || filtered.Stores[0].ID != 3 {
		t.Fatalf("BY = %+v", filtered.Stores)
	}
	if q := getJSON[struct {
		Stores []struct{ ID int64 } `json:"stores"`
	}](t, a, "/api/public/community/stores?q=hamburg"); len(q.Stores) != 1 || q.Stores[0].ID != 2 {
		t.Fatalf("q = %+v", q.Stores)
	}

	rec := get(t, a, "/api/public/community/store/1")
	wantStatus(t, rec, http.StatusOK, "")
	hasKeys(t, "store detail", keysOf(t, rec.Body.Bytes()), "enabled", "store", "events", "leaderboard")
	store := decode[struct {
		Store  struct{ Name string } `json:"store"`
		Events []struct {
			ID      int64   `json:"id"`
			Players int     `json:"players"`
			Winner  *string `json:"winner"`
			Counted bool    `json:"counted"`
		} `json:"events"`
		Leaderboard []struct {
			Name       string `json:"name"`
			EventsHere int    `json:"eventsHere"`
		} `json:"leaderboard"`
	}](t, rec.Body.Bytes())
	if store.Store.Name != "Spielwiese am Dom" || len(store.Events) != 4 || store.Events[0].ID != 7 || store.Events[1].Counted ||
		store.Events[3].Players != 5 || *store.Events[3].Winner != "Mira K." || len(store.Leaderboard) != 6 {
		t.Fatalf("store 1 = %+v", store)
	}

	ev := decode[struct {
		Event struct {
			Name       string `json:"name"`
			IsSetChamp bool   `json:"isSetChamp"`
			Store      string `json:"store"`
		} `json:"event"`
		Standings []struct {
			PlayerID int64    `json:"playerId"`
			Name     string   `json:"name"`
			Place    int      `json:"place"`
			Points   int      `json:"points"`
			Delta    *float64 `json:"delta"`
		} `json:"standings"`
	}](t, get(t, a, "/api/public/community/event/3").Body.Bytes())
	if !ev.Event.IsSetChamp || ev.Event.Store != "Würfelturm (Hamburg)" || len(ev.Standings) != 7 || ev.Standings[0].Name != "Mira K." ||
		ev.Standings[0].Points != 13 || ev.Standings[0].Delta == nil || *ev.Standings[0].Delta <= 0 {
		t.Fatalf("event 3 = %+v", ev)
	}
	uncounted := get(t, a, "/api/public/community/event/6").Body.String()
	if !strings.Contains(uncounted, `"excludedReason":"Testturnier ohne Wertung"`) || !strings.Contains(uncounted, `"delta":null`) ||
		!strings.Contains(uncounted, `"points":6`) {
		t.Fatalf("event 6 = %s", uncounted)
	}

	rec = get(t, a, "/api/public/community/player/4")
	wantStatus(t, rec, http.StatusOK, "")
	hasKeys(t, "player", keysOf(t, rec.Body.Bytes()), "enabled", "player", "selectedSeason", "rating", "categories", "seasons", "placeDist", "monthly", "chart", "history")
	player := decode[struct {
		Player struct {
			Name   string       `json:"name"`
			League *teamRefJSON `json:"league"`
		} `json:"player"`
		Rating struct {
			EventsPlayed int    `json:"eventsPlayed"`
			TotalRanked  int    `json:"totalRanked"`
			HomeStoreID  *int64 `json:"homeStoreId"`
		} `json:"rating"`
		Categories []struct {
			Key    string `json:"key"`
			Events int    `json:"events"`
		} `json:"categories"`
		History []struct {
			EventID int64 `json:"eventId"`
			Counted bool  `json:"counted"`
		} `json:"history"`
		Chart []json.RawMessage `json:"chart"`
	}](t, rec.Body.Bytes())
	if player.Player.League == nil || player.Player.League.Slug != "anton-wolf" || player.Rating.EventsPlayed != 3 || player.Rating.TotalRanked != 8 ||
		*player.Rating.HomeStoreID != 1 || len(player.History) != 4 || player.History[0].EventID != 6 || player.History[0].Counted ||
		len(player.Chart) != 3 || len(player.Categories) != 2 {
		t.Fatalf("player 4 = %+v", player)
	}

	for _, path := range []string{"/api/public/community/store/99", "/api/public/community/event/99", "/api/public/community/player/99", "/api/public/community/player/x"} {
		wantStatus(t, get(t, a, path), http.StatusNotFound, "not_found")
	}

	status := getJSON[struct{ Enabled bool }](t, a, "/api/public/community/status")
	if !status.Enabled {
		t.Fatal("status")
	}
}

func TestCommunityHidesErasedPlayers(t *testing.T) {
	a, s := seeded(t)
	exec(t, s, "UPDATE community_players SET name = 'Gelöschte Person', name_key = 'geloescht-2', erased_at = '2026-11-08T00:00:00Z' WHERE id = 2")
	all := decode[rankingsResp](t, get(t, a, "/api/public/community/rankings").Body.Bytes())
	if len(all.Rankings) != 7 {
		t.Fatalf("rankings = %+v", all.Rankings)
	}
	wantStatus(t, get(t, a, "/api/public/community/player/2"), http.StatusNotFound, "not_found")
	if body := get(t, a, "/api/public/community/event/2").Body.String(); !strings.Contains(body, `"name":"Gelöschte Person"`) || !strings.Contains(body, `"erased":true`) {
		t.Fatalf("event 2 = %s", body)
	}
}

func TestCommunityUpcomingAndStats(t *testing.T) {
	a := communityAPI(t)
	rec := get(t, a, "/api/public/community/upcoming")
	wantStatus(t, rec, http.StatusOK, "")
	var up struct {
		Enabled bool              `json:"enabled"`
		States  []string          `json:"states"`
		Events  []json.RawMessage `json:"events"`
	}
	up = decode[struct {
		Enabled bool              `json:"enabled"`
		States  []string          `json:"states"`
		Events  []json.RawMessage `json:"events"`
	}](t, rec.Body.Bytes())
	if len(up.Events) != 4 {
		t.Fatalf("upcoming = %d", len(up.Events))
	}
	hasKeys(t, "an upcoming event", keysOf(t, up.Events[0]), "id", "name", "date", "format", "eventType", "registered", "capacity", "store", "playhubUrl")
	if !strings.Contains(string(up.Events[0]), `"id":7`) || !strings.Contains(string(up.Events[0]), `"playhubUrl":"https://anmeldung.example/spielwiese"`) {
		t.Fatalf("first upcoming = %s", up.Events[0])
	}

	rec = get(t, a, "/api/public/community/stats")
	wantStatus(t, rec, http.StatusOK, "")
	hasKeys(t, "stats", keysOf(t, rec.Body.Bytes()), "enabled", "summary", "tiers", "eloHist", "monthly", "weekdays", "states", "topStores", "movers", "records")
	stats := decode[struct {
		Summary struct {
			Players, Events, Stores, Results int
		} `json:"summary"`
		Records struct {
			MostEvents struct {
				Value float64 `json:"value"`
			} `json:"mostEvents"`
			BiggestEvent struct {
				ID int64 `json:"id"`
			} `json:"biggestEvent"`
		} `json:"records"`
	}](t, rec.Body.Bytes())
	if stats.Summary.Players != 8 || stats.Summary.Events != 5 || stats.Summary.Stores != 4 || stats.Summary.Results != 25 ||
		stats.Records.MostEvents.Value != 4 || stats.Records.BiggestEvent.ID != 3 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestCommunityOnAnEmptyDatabase(t *testing.T) {
	a, _ := newTestAPI(t)
	for _, path := range []string{"/api/public/community/status", "/api/public/community/rankings", "/api/public/community/stats",
		"/api/public/community/upcoming", "/api/public/community/stores", "/api/public/community/events", "/api/public/calendar-events"} {
		wantStatus(t, get(t, a, path), http.StatusOK, "")
	}
	if s := get(t, a, "/api/public/community/status").Body.String(); !strings.Contains(s, `"enabled":false`) {
		t.Fatalf("status = %s", s)
	}
}

func TestPublicCalendarEvents(t *testing.T) {
	a := communityAPI(t)
	rec := get(t, a, "/api/public/calendar-events")
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("ETag") == "" {
		t.Fatal("no ETag")
	}
	var cal struct {
		Events      []json.RawMessage `json:"events"`
		GeneratedAt int64             `json:"generatedAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil {
		t.Fatal(err)
	}
	hasKeys(t, "a calendar event", keysOf(t, cal.Events[0]), "date", "endDate", "type", "season", "spieltag", "title")
	var types []string
	for _, e := range cal.Events {
		var v struct {
			Type, Title string
		}
		json.Unmarshal(e, &v)
		types = append(types, v.Type)
		if v.Type == "league" && v.Title != "Winterpause" {
			t.Errorf("league entry = %s", e)
		}
	}
	if !slices.Contains(types, "matchday") || !slices.Contains(types, "league") || !slices.Contains(types, "external") || !slices.Contains(types, "community") {
		t.Fatalf("types = %v", types)
	}

	ics := get(t, a, "/calendar.ics").Body.String()
	if !strings.Contains(ics, "UID:calendar-1@inkwell") || !strings.Contains(ics, "DTSTART;VALUE=DATE:20261221") ||
		!strings.Contains(ics, "DTEND;VALUE=DATE:20270105") || !strings.Contains(ics, "SUMMARY:Winterpause") ||
		!strings.Contains(ics, "LOCATION:Drachenhort\\, Leipzig") || !strings.Contains(ics, "URL:https://liga.example/community/events/10") {
		t.Fatalf("ics lacks the calendar entries:\n%s", ics)
	}
	if team := get(t, a, "/calendar.ics?team=tintenfische-koeln").Body.String(); strings.Contains(team, "Winterpause") {
		t.Fatal("a team's feed has only its matches")
	}
}
