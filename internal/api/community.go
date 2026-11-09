package api

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"inkwell/internal/community"
	"inkwell/internal/store"
)

// The community area (/community/*) in the original's shapes: store events
// entered by admins, their results, and a rating per community player that
// is replayed from the placings (internal/community). Erased players keep
// their placings anonymously but have no profile and no ranking row.

func (a *API) routeCommunity() {
	daily := func(h handlerFunc) http.Handler { return a.cachedAlso(a.berlinDay, h) }
	a.mux.Handle("GET /api/public/community/status", a.cached(handlerFunc(a.communityStatus)))
	a.mux.Handle("GET /api/public/community/stats", daily(a.communityStats))
	a.mux.Handle("GET /api/public/community/upcoming", handlerFunc(a.communityUpcoming))
	a.mux.Handle("GET /api/public/community/events", a.cached(handlerFunc(a.communityEvents)))
	a.mux.Handle("GET /api/public/community/rankings", daily(a.communityRankings))
	a.mux.Handle("GET /api/public/community/stores", a.cached(handlerFunc(a.communityStores)))
	a.mux.Handle("GET /api/public/community/store/{id}", a.cached(handlerFunc(a.communityStore)))
	a.mux.Handle("GET /api/public/community/event/{id}", a.cached(handlerFunc(a.communityEvent)))
	a.mux.Handle("GET /api/public/community/player/{id}", a.cached(handlerFunc(a.communityPlayer)))
	a.mux.Handle("GET /api/public/calendar-events", a.cached(handlerFunc(a.calendarEvents)))
}

func (a *API) berlinDay() string { return a.now().In(berlin).Format(time.DateOnly) }

// activeMonths is how long after their last counted event a player counts as active.
const activeMonths = 6

// communityView is every community table at one data version, indexed. It
// is shared between requests (communityCache), so handlers only read it.
type communityView struct {
	data    store.CommunityData
	stores  map[int64]*store.CommunityStore
	players map[int64]*store.CommunityPlayer
	events  map[int64]*store.CommunityEvent
	results map[int64][]store.CommunityResult
	seasons []store.CommunitySeason
	// The store a player has the most results at; the latest one breaks ties.
	home map[int64]int64

	mu       sync.Mutex
	rankings map[rankingKey]replay
}

// communityCache keeps the community view of the latest data version, so a
// community page reads the tables and replays the ratings once per change,
// not once per request.
type communityCache struct {
	mu      sync.Mutex
	version int64
	view    *communityView
}

// communityView is the view of the current data. The version is read before
// the tables, so a view is never older than the version it is kept under.
func (a *API) communityView(r *http.Request) (*communityView, error) {
	version, err := a.store.DataVersion(r.Context())
	if err != nil {
		return nil, err
	}
	c := &a.community
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.view != nil && c.version == version {
		return c.view, nil
	}
	v, err := a.loadCommunityView(r)
	if err != nil {
		return nil, err
	}
	c.version, c.view = version, v
	return v, nil
}

func (a *API) loadCommunityView(r *http.Request) (*communityView, error) {
	d, err := a.store.Community(r.Context())
	if err != nil {
		return nil, err
	}
	seasons, err := a.store.CommunitySeasons(r.Context())
	if err != nil {
		return nil, err
	}
	v := &communityView{data: d, seasons: seasons, stores: map[int64]*store.CommunityStore{}, players: map[int64]*store.CommunityPlayer{},
		events: map[int64]*store.CommunityEvent{}, results: map[int64][]store.CommunityResult{}, home: map[int64]int64{},
		rankings: map[rankingKey]replay{}}
	for i := range d.Stores {
		v.stores[d.Stores[i].ID] = &d.Stores[i]
	}
	for i := range d.Players {
		v.players[d.Players[i].ID] = &d.Players[i]
	}
	for i := range d.Events {
		v.events[d.Events[i].ID] = &d.Events[i]
	}
	for _, res := range d.Results {
		v.results[res.EventID] = append(v.results[res.EventID], res)
	}
	counts := map[int64]map[int64]int{}
	for _, e := range d.Events {
		for _, res := range v.results[e.ID] {
			if counts[res.PlayerID] == nil {
				counts[res.PlayerID] = map[int64]int{}
			}
			counts[res.PlayerID][e.StoreID]++
			if c := counts[res.PlayerID][e.StoreID]; c >= counts[res.PlayerID][v.home[res.PlayerID]] {
				v.home[res.PlayerID] = e.StoreID
			}
		}
	}
	return v, nil
}

func (v *communityView) enabled() bool { return len(v.data.Stores) > 0 }

func (v *communityView) storeLabel(id int64) string {
	st := v.stores[id]
	return st.Name + " (" + st.City + ")"
}

func (v *communityView) homeStore(player int64) (*string, *int64) {
	id, ok := v.home[player]
	if !ok {
		return nil, nil
	}
	label := v.storeLabel(id)
	return &label, &id
}

func (v *communityView) playerName(id int64) string { return v.players[id].Name }

type eventFilter func(*store.CommunityEvent) bool

func both(a, b eventFilter) eventFilter {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return func(e *store.CommunityEvent) bool { return a(e) && b(e) }
}

func inCategory(category string) eventFilter {
	if category == "" || category == "all" {
		return nil
	}
	return func(e *store.CommunityEvent) bool { return e.Category == category }
}

// seasonWindow is the days of set n in the shops: from its release up to the next set's.
func (v *communityView) seasonWindow(n int) (eventFilter, bool) {
	i := slices.IndexFunc(v.seasons, func(se store.CommunitySeason) bool { return se.SetNumber == n })
	if i < 0 {
		return nil, false
	}
	from, to := v.seasons[i].StartsOn, ""
	if i+1 < len(v.seasons) {
		to = v.seasons[i+1].StartsOn
	}
	return func(e *store.CommunityEvent) bool {
		day := e.StartsAt[:min(10, len(e.StartsAt))]
		return day >= from && (to == "" || day < to)
	}, true
}

func (v *communityView) currentSeason(today string) *store.CommunitySeason {
	var cur *store.CommunitySeason
	for i := range v.seasons {
		if v.seasons[i].StartsOn <= today {
			cur = &v.seasons[i]
		}
	}
	return cur
}

type standing struct {
	id     int64
	rating *community.Rating
	wins   int
	losses int
	draws  int
	points int
}

type replay struct {
	ratings map[int64]*community.Rating
	deltas  map[int64]map[int64]float64
	// Ranked players (not erased, one counted event or more), best first.
	list []standing
	rank map[int64]int
}

// rankingKey picks the events a ranking replays: a category ("" for all)
// and a set (0 for every season).
type rankingKey struct {
	category string
	set      int
}

// ranking is the replay of the events of category and set, computed once
// per view. Its maps and list are shared, so callers only read them.
func (v *communityView) ranking(category string, set int) replay {
	if category == "all" {
		category = ""
	}
	key := rankingKey{category, set}
	v.mu.Lock()
	defer v.mu.Unlock()
	if rp, ok := v.rankings[key]; ok {
		return rp
	}
	filter := inCategory(category)
	if set > 0 {
		season, _ := v.seasonWindow(set)
		filter = both(filter, season)
	}
	rp := v.replay(filter)
	v.rankings[key] = rp
	return rp
}

func (v *communityView) replay(filter eventFilter) replay {
	var events []community.Event
	sums := map[int64]*standing{}
	for i := range v.data.Events {
		e := &v.data.Events[i]
		res := v.results[e.ID]
		if len(res) == 0 || filter != nil && !filter(e) {
			continue
		}
		ev := community.Event{ID: e.ID, At: e.StartsAt, Category: e.Category, Counted: e.Counted}
		for _, r := range res {
			ev.Results = append(ev.Results, community.Result{Player: r.PlayerID, Place: r.Place})
			if !e.Counted {
				continue
			}
			s := sums[r.PlayerID]
			if s == nil {
				s = &standing{id: r.PlayerID}
				sums[r.PlayerID] = s
			}
			s.wins += r.Wins
			s.losses += r.Losses
			s.draws += r.Draws
			s.points += r.MatchPoints()
		}
		events = append(events, ev)
	}
	ratings, deltas := community.Replay(events)
	out := replay{ratings: ratings, deltas: deltas, rank: map[int64]int{}}
	for id, s := range sums {
		if v.players[id].Erased {
			continue
		}
		s.rating = ratings[id]
		out.list = append(out.list, *s)
	}
	slices.SortFunc(out.list, func(a, b standing) int {
		return cmp.Or(cmp.Compare(b.rating.Elo, a.rating.Elo), cmp.Compare(b.rating.Events, a.rating.Events),
			strings.Compare(v.playerName(a.id), v.playerName(b.id)), cmp.Compare(a.id, b.id))
	})
	for i, s := range out.list {
		out.rank[s.id] = i + 1
	}
	return out
}

type tierJSON struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func tierOf(rating float64) tierJSON {
	t := community.TierFor(rating)
	return tierJSON{t.Key, t.Label}
}

type communitySeasonJSON struct {
	SetNumber int    `json:"setNumber"`
	Name      string `json:"name"`
	StartsOn  string `json:"startsOn"`
}

type communityCategoryJSON struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Hint   string   `json:"hint"`
	Factor *float64 `json:"factor"`
}

func communityCategories() []communityCategoryJSON {
	out := []communityCategoryJSON{{"all", "Gesamt", "Alle gewerteten Events", nil}}
	for _, c := range community.Categories {
		out = append(out, communityCategoryJSON{c.Key, c.Label, c.Hint, &c.Factor})
	}
	return out
}

func categoryLabel(key string) string {
	for _, c := range community.Categories {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

type communitySummaryJSON struct {
	Stores  int `json:"stores"`
	Events  int `json:"events"`
	Players int `json:"players"`
	Results int `json:"results"`
}

func (v *communityView) summary(rp replay) communitySummaryJSON {
	s := communitySummaryJSON{Stores: len(v.data.Stores), Players: len(rp.list)}
	for _, e := range v.data.Events {
		if n := len(v.results[e.ID]); e.Counted && n > 0 {
			s.Events++
			s.Results += n
		}
	}
	return s
}

func (a *API) communityStatus(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	writeJSON(w, map[string]bool{"enabled": v.enabled()})
	return nil
}

type communityRankJSON struct {
	PlayerID     int64        `json:"playerId"`
	Name         string       `json:"name"`
	Elo          float64      `json:"elo"`
	EventsPlayed int          `json:"eventsPlayed"`
	Wins         int          `json:"wins"`
	Losses       int          `json:"losses"`
	Draws        int          `json:"draws"`
	HomeStore    *string      `json:"homeStore"`
	Rank         int          `json:"rank"`
	HomeStoreID  *int64       `json:"homeStoreId"`
	Points       int          `json:"points"`
	Tier         tierJSON     `json:"tier"`
	Peak         float64      `json:"peakElo"`
	LastEventAt  string       `json:"lastEventAt"`
	Player       *teamRefJSON `json:"player"`
}

func (v *communityView) leagueRef(id int64) *teamRefJSON {
	p := v.players[id]
	if p.PlayerSlug == nil {
		return nil
	}
	return &teamRefJSON{*p.PlayerSlug, *p.PlayerName}
}

func intParam(r *http.Request, name string, def, lo, hi int) (int, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, BadRequest(name + " muss eine Zahl von " + strconv.Itoa(lo) + " bis " + strconv.Itoa(hi) + " sein").On(name)
	}
	return n, nil
}

// seasonParam is ?season= as a set number; 0 is every season.
func (v *communityView) seasonParam(r *http.Request, today string) (int, eventFilter, error) {
	s := r.URL.Query().Get("season")
	switch s {
	case "", "all":
		return 0, nil, nil
	case "current":
		cur := v.currentSeason(today)
		if cur == nil {
			return 0, nil, nil
		}
		f, _ := v.seasonWindow(cur.SetNumber)
		return cur.SetNumber, f, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, nil, BadRequest("season muss eine Set-Nummer sein").On("season")
	}
	f, ok := v.seasonWindow(n)
	if !ok {
		return 0, nil, BadRequest("Unbekannte Saison").On("season")
	}
	return n, f, nil
}

func (a *API) communityRankings(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	category := q.Get("category")
	if category != "" && category != "all" && !community.ValidCategory(category) {
		return BadRequest("Unbekannte Kategorie").On("category")
	}
	now := a.now().In(berlin)
	today := now.Format(time.DateOnly)
	setNo, _, err := v.seasonParam(r, today)
	if err != nil {
		return err
	}
	minEvents, err := intParam(r, "minEvents", 0, 0, 1000)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 100, 1, 500)
	if err != nil {
		return err
	}
	cutoff := now.AddDate(0, -activeMonths, 0).Format(time.DateOnly)
	active := q.Get("active") == "1"
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))

	rp := v.ranking(category, setNo)
	rows := []communityRankJSON{}
	rank := 0
	for _, s := range rp.list {
		if s.rating.Events < minEvents || active && s.rating.Last[:10] < cutoff {
			continue
		}
		rank++
		name := v.playerName(s.id)
		if search != "" && !strings.Contains(strings.ToLower(name), search) {
			continue
		}
		home, homeID := v.homeStore(s.id)
		rows = append(rows, communityRankJSON{s.id, name, s.rating.Elo, s.rating.Events, s.wins, s.losses, s.draws, home, rank, homeID,
			s.points, tierOf(s.rating.Elo), s.rating.Peak, s.rating.Last, v.leagueRef(s.id)})
	}
	total := len(rows)
	rows = rows[:min(limit, len(rows))]

	seasons := make([]communitySeasonJSON, len(v.seasons))
	for i, se := range v.seasons {
		seasons[i] = communitySeasonJSON{se.SetNumber, se.Name, se.StartsOn}
	}
	var current *string
	if cur := v.currentSeason(today); cur != nil {
		current = &cur.Name
	}
	writeJSON(w, struct {
		Enabled           bool                    `json:"enabled"`
		Summary           communitySummaryJSON    `json:"summary"`
		Seasons           []communitySeasonJSON   `json:"seasons"`
		Categories        []communityCategoryJSON `json:"categories"`
		ActiveCutoff      string                  `json:"activeCutoff"`
		CurrentSeasonName *string                 `json:"currentSeasonName"`
		Rankings          []communityRankJSON     `json:"rankings"`
		Total             int                     `json:"total"`
	}{v.enabled(), v.summary(v.ranking("", 0)), seasons, communityCategories(), cutoff, current, rows, total})
	return nil
}

type communityStoreRefJSON struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	City  string  `json:"city"`
	State *string `json:"state"`
}

func (v *communityView) storeRef(id int64) communityStoreRefJSON {
	st := v.stores[id]
	return communityStoreRefJSON{st.ID, st.Name, st.City, st.State}
}

func (v *communityView) states() []string {
	out := []string{}
	for _, st := range v.data.Stores {
		if st.State != nil && !slices.Contains(out, *st.State) {
			out = append(out, *st.State)
		}
	}
	slices.Sort(out)
	return out
}

func eventType(category string) string { return strings.ToUpper(category) }

type upcomingEventJSON struct {
	ID         int64                 `json:"id"`
	Name       string                `json:"name"`
	Date       string                `json:"date"`
	Format     *string               `json:"format"`
	EventType  string                `json:"eventType"`
	Registered int                   `json:"registered"`
	Capacity   *int                  `json:"capacity"`
	Store      communityStoreRefJSON `json:"store"`
	PlayhubURL *string               `json:"playhubUrl"`
	Category   string                `json:"category"`
}

// communityUpcoming isn't cached: which events are still ahead changes with the time.
func (a *API) communityUpcoming(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	now := a.now().UTC().Format(time.RFC3339)
	events := []upcomingEventJSON{}
	for _, e := range v.data.Events {
		if e.StartsAt < now {
			continue
		}
		events = append(events, upcomingEventJSON{e.ID, e.Name, e.StartsAt, e.Format, eventType(e.Category), len(v.results[e.ID]), e.Capacity,
			v.storeRef(e.StoreID), e.SignupURL, e.Category})
	}
	writeJSON(w, struct {
		Enabled  bool                `json:"enabled"`
		LastSync *int64              `json:"lastSync"`
		States   []string            `json:"states"`
		Events   []upcomingEventJSON `json:"events"`
	}{v.enabled(), nil, v.states(), events})
	return nil
}

type communityEventItemJSON struct {
	ID         int64                 `json:"id"`
	Name       string                `json:"name"`
	Date       string                `json:"date"`
	Format     *string               `json:"format"`
	Category   string                `json:"category"`
	Counted    bool                  `json:"counted"`
	Capacity   *int                  `json:"capacity"`
	SignupURL  *string               `json:"signupUrl"`
	Players    int                   `json:"players"`
	Store      communityStoreRefJSON `json:"store"`
	IsSetChamp bool                  `json:"isSetChamp"`
	WinnerID   *int64                `json:"winnerId"`
	Winner     *string               `json:"winner"`
	WinnerRank *int                  `json:"winnerRank"`
}

func (v *communityView) eventItem(e *store.CommunityEvent, rp replay) communityEventItemJSON {
	res := v.results[e.ID]
	item := communityEventItemJSON{ID: e.ID, Name: e.Name, Date: e.StartsAt, Format: e.Format, Category: e.Category, Counted: e.Counted,
		Capacity: e.Capacity, SignupURL: e.SignupURL, Players: len(res), Store: v.storeRef(e.StoreID), IsSetChamp: e.Category == "setchamps"}
	if len(res) > 0 && res[0].Place == 1 {
		name := v.playerName(res[0].PlayerID)
		item.Winner = &name
		if !v.players[res[0].PlayerID].Erased {
			item.WinnerID = &res[0].PlayerID
			if rank, ok := rp.rank[res[0].PlayerID]; ok {
				item.WinnerRank = &rank
			}
		}
	}
	return item
}

// communityEvents is every event, past and upcoming, for /community/termine (ours).
func (a *API) communityEvents(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	rp := v.ranking("", 0)
	events := make([]communityEventItemJSON, len(v.data.Events))
	for i := range v.data.Events {
		events[i] = v.eventItem(&v.data.Events[i], rp)
	}
	writeJSON(w, struct {
		Enabled bool                     `json:"enabled"`
		Stores  []communityStoreRefJSON  `json:"stores"`
		Events  []communityEventItemJSON `json:"events"`
	}{v.enabled(), v.storeRefs(), events})
	return nil
}

func (v *communityView) storeRefs() []communityStoreRefJSON {
	out := make([]communityStoreRefJSON, len(v.data.Stores))
	for i, st := range v.data.Stores {
		out[i] = v.storeRef(st.ID)
	}
	return out
}

type communityStoreJSON struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	City    string   `json:"city"`
	State   *string  `json:"state"`
	Events  int      `json:"events"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
	Address *string  `json:"address"`
	Website *string  `json:"website"`
}

func (a *API) communityStores(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	state := r.URL.Query().Get("state")
	counts := map[int64]int{}
	for _, e := range v.data.Events {
		counts[e.StoreID]++
	}
	stores := []communityStoreJSON{}
	for _, st := range v.data.Stores {
		if state != "" && (st.State == nil || *st.State != state) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(st.Name+" "+st.City), q) {
			continue
		}
		stores = append(stores, communityStoreJSON{st.ID, st.Name, st.City, st.State, counts[st.ID], st.Lat, st.Lng, st.Address, st.Website})
	}
	slices.SortStableFunc(stores, func(a, b communityStoreJSON) int {
		return cmp.Or(cmp.Compare(b.Events, a.Events), strings.Compare(a.Name, b.Name))
	})
	writeJSON(w, struct {
		Enabled bool                 `json:"enabled"`
		States  []string             `json:"states"`
		Stores  []communityStoreJSON `json:"stores"`
	}{v.enabled(), v.states(), stores})
	return nil
}

const (
	msgNoStore  = "Diesen Laden gibt es hier nicht."
	msgNoEvent  = "Dieses Event gibt es hier nicht."
	msgNoPlayer = "Diese Person gibt es hier nicht."
)

type communityStoreDetailJSON struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	City       string   `json:"city"`
	State      *string  `json:"state"`
	Website    *string  `json:"website"`
	PlayhubURL *string  `json:"playhubUrl"`
	Address    *string  `json:"address"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
}

type communityLeaderJSON struct {
	PlayerID   int64   `json:"playerId"`
	Name       string  `json:"name"`
	EventsHere int     `json:"eventsHere"`
	Elo        float64 `json:"elo"`
	Rank       int     `json:"rank"`
}

func (a *API) communityStore(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoStore)
	if err != nil {
		return err
	}
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	st, ok := v.stores[id]
	if !ok {
		return NotFound(msgNoStore)
	}
	rp := v.ranking("", 0)
	events := []communityEventItemJSON{}
	here := map[int64]int{}
	for i := len(v.data.Events) - 1; i >= 0; i-- {
		e := &v.data.Events[i]
		if e.StoreID != id {
			continue
		}
		events = append(events, v.eventItem(e, rp))
		for _, res := range v.results[e.ID] {
			here[res.PlayerID]++
		}
	}
	leaders := []communityLeaderJSON{}
	for _, s := range rp.list {
		if n := here[s.id]; n > 0 && len(leaders) < 25 {
			leaders = append(leaders, communityLeaderJSON{s.id, v.playerName(s.id), n, s.rating.Elo, rp.rank[s.id]})
		}
	}
	writeJSON(w, struct {
		Enabled     bool                     `json:"enabled"`
		Store       communityStoreDetailJSON `json:"store"`
		Events      []communityEventItemJSON `json:"events"`
		Leaderboard []communityLeaderJSON    `json:"leaderboard"`
	}{true, communityStoreDetailJSON{st.ID, st.Name, st.City, st.State, st.Website, nil, st.Address, st.Lat, st.Lng}, events, leaders})
	return nil
}

type communityStandingJSON struct {
	PlayerID int64        `json:"playerId"`
	Name     string       `json:"name"`
	Place    int          `json:"place"`
	Wins     int          `json:"wins"`
	Losses   int          `json:"losses"`
	Draws    int          `json:"draws"`
	Points   int          `json:"points"`
	Delta    *float64     `json:"delta"`
	Rank     *int         `json:"rank"`
	Erased   bool         `json:"erased"`
	Player   *teamRefJSON `json:"player"`
}

func (a *API) communityEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoEvent)
	if err != nil {
		return err
	}
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	e, ok := v.events[id]
	if !ok {
		return NotFound(msgNoEvent)
	}
	rp := v.ranking("", 0)
	standings := []communityStandingJSON{}
	for _, res := range v.results[id] {
		s := communityStandingJSON{PlayerID: res.PlayerID, Name: v.playerName(res.PlayerID), Place: res.Place, Wins: res.Wins, Losses: res.Losses,
			Draws: res.Draws, Points: res.MatchPoints(), Erased: v.players[res.PlayerID].Erased, Player: v.leagueRef(res.PlayerID)}
		if d, ok := rp.deltas[id][res.PlayerID]; ok {
			s.Delta = &d
		}
		if rank, ok := rp.rank[res.PlayerID]; ok {
			s.Rank = &rank
		}
		standings = append(standings, s)
	}
	type eventJSON struct {
		ID             int64                 `json:"id"`
		Name           string                `json:"name"`
		Date           string                `json:"date"`
		Format         *string               `json:"format"`
		IsSetChamp     bool                  `json:"isSetChamp"`
		IsChallenge    bool                  `json:"isChallenge"`
		Counted        bool                  `json:"counted"`
		ExcludedReason *string               `json:"excludedReason"`
		StoreID        int64                 `json:"storeId"`
		Store          string                `json:"store"`
		Category       string                `json:"category"`
		CategoryLabel  string                `json:"categoryLabel"`
		Capacity       *int                  `json:"capacity"`
		SignupURL      *string               `json:"signupUrl"`
		StoreRef       communityStoreRefJSON `json:"storeRef"`
	}
	writeJSON(w, struct {
		Enabled   bool                    `json:"enabled"`
		Event     eventJSON               `json:"event"`
		Standings []communityStandingJSON `json:"standings"`
	}{true, eventJSON{e.ID, e.Name, e.StartsAt, e.Format, e.Category == "setchamps", e.Category == "dlc", e.Counted, e.ExcludedReason,
		e.StoreID, v.storeLabel(e.StoreID), e.Category, categoryLabel(e.Category), e.Capacity, e.SignupURL, v.storeRef(e.StoreID)}, standings})
	return nil
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

type playerEvent struct {
	e     *store.CommunityEvent
	res   store.CommunityResult
	field int
}

func (v *communityView) playerEvents(id int64, filter eventFilter) []playerEvent {
	var out []playerEvent
	for i := range v.data.Events {
		e := &v.data.Events[i]
		if filter != nil && !filter(e) {
			continue
		}
		for _, res := range v.results[e.ID] {
			if res.PlayerID == id {
				out = append(out, playerEvent{e, res, len(v.results[e.ID])})
			}
		}
	}
	return out
}

type communityRatingJSON struct {
	Elo           float64  `json:"elo"`
	Rank          *int     `json:"rank"`
	TotalRanked   int      `json:"totalRanked"`
	Tier          tierJSON `json:"tier"`
	EventsPlayed  int      `json:"eventsPlayed"`
	Wins          int      `json:"wins"`
	Losses        int      `json:"losses"`
	Draws         int      `json:"draws"`
	Winrate       *float64 `json:"winrate"`
	Top1          int      `json:"top1"`
	Top4          int      `json:"top4"`
	Top8          int      `json:"top8"`
	AvgPercentile *float64 `json:"avgPercentile"`
	PeakElo       float64  `json:"peakElo"`
	PeakAt        *string  `json:"peakAt"`
	HomeStore     *string  `json:"homeStore"`
	HomeStoreID   *int64   `json:"homeStoreId"`
	LastEventAt   *string  `json:"lastEventAt"`
	Points        int      `json:"points"`
}

type communityPartJSON struct {
	Key       string   `json:"key,omitempty"`
	Label     string   `json:"label,omitempty"`
	SetNumber int      `json:"setNumber,omitempty"`
	Name      string   `json:"name,omitempty"`
	Elo       int      `json:"elo"`
	Rank      int      `json:"rank"`
	Events    int      `json:"events"`
	Wins      int      `json:"wins"`
	Losses    int      `json:"losses"`
	Draws     int      `json:"draws"`
	Tier      tierJSON `json:"tier"`
}

func (v *communityView) part(id int64, category string, set int) (communityPartJSON, bool) {
	rp := v.ranking(category, set)
	i := slices.IndexFunc(rp.list, func(s standing) bool { return s.id == id })
	if i < 0 {
		return communityPartJSON{}, false
	}
	s := rp.list[i]
	return communityPartJSON{Elo: int(math.Round(s.rating.Elo)), Rank: i + 1, Events: s.rating.Events, Wins: s.wins, Losses: s.losses,
		Draws: s.draws, Tier: tierOf(s.rating.Elo)}, true
}

type communityHistoryJSON struct {
	EventID     int64    `json:"eventId"`
	Date        string   `json:"date"`
	EventName   string   `json:"eventName"`
	StoreID     int64    `json:"storeId"`
	Store       string   `json:"store"`
	Place       int      `json:"place"`
	Field       int      `json:"field"`
	Wins        int      `json:"wins"`
	Losses      int      `json:"losses"`
	Draws       int      `json:"draws"`
	IsSetChamp  bool     `json:"isSetChamp"`
	IsChallenge bool     `json:"isChallenge"`
	Delta       *float64 `json:"delta"`
	Counted     bool     `json:"counted"`
	Points      int      `json:"points"`
	Category    string   `json:"category"`
}

type communityChartJSON struct {
	Date    string  `json:"date"`
	Elo     int     `json:"elo"`
	EventID int64   `json:"eventId"`
	Name    string  `json:"name"`
	Delta   float64 `json:"delta"`
}

type communityMonthJSON struct {
	Month  string  `json:"month"`
	Events int     `json:"events"`
	Wins   int     `json:"wins"`
	Losses int     `json:"losses"`
	Draws  int     `json:"draws"`
	Delta  float64 `json:"delta"`
}

func berlinMonth(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at[:min(7, len(at))]
	}
	return t.In(berlin).Format("2006-01")
}

func (a *API) communityPlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoPlayer)
	if err != nil {
		return err
	}
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	p, ok := v.players[id]
	if !ok || p.Erased {
		return NotFound(msgNoPlayer)
	}
	setNo, season, err := v.seasonParam(r, a.berlinDay())
	if err != nil {
		return err
	}
	var selected *int
	if setNo > 0 {
		selected = &setNo
	}
	rp := v.ranking("", setNo)
	events := v.playerEvents(id, season)

	rating := communityRatingJSON{Elo: community.Start, PeakElo: community.Start, TotalRanked: len(rp.list), Tier: tierOf(community.Start)}
	rating.HomeStore, rating.HomeStoreID = v.homeStore(id)
	if rt := rp.ratings[id]; rt != nil {
		rating.Elo, rating.PeakElo, rating.EventsPlayed, rating.Tier = rt.Elo, rt.Peak, rt.Events, tierOf(rt.Elo)
		if rt.PeakAt != "" {
			rating.PeakAt = &rt.PeakAt
		}
		if rt.Last != "" {
			rating.LastEventAt = &rt.Last
		}
	}
	if rank, ok := rp.rank[id]; ok {
		rating.Rank = &rank
	}
	dist := struct {
		P1       int      `json:"p1"`
		P2       int      `json:"p2"`
		P34      int      `json:"p34"`
		P58      int      `json:"p58"`
		P9plus   int      `json:"p9plus"`
		AvgPlace *float64 `json:"avgPlace"`
	}{}
	adv := struct {
		BestStreak    int     `json:"bestStreak"`
		CurrentStreak int     `json:"currentStreak"`
		EloGain       float64 `json:"eloGain"`
		EloRange      float64 `json:"eloRange"`
		SetChampWins  int     `json:"setChampWins"`
	}{}
	history := []communityHistoryJSON{}
	chart := []communityChartJSON{}
	var months []communityMonthJSON
	var places, percentiles float64
	counted := 0
	elo, low, high := float64(community.Start), float64(community.Start), float64(community.Start)
	for _, pe := range events {
		e, res := pe.e, pe.res
		h := communityHistoryJSON{e.ID, e.StartsAt, e.Name, e.StoreID, v.storeLabel(e.StoreID), res.Place, pe.field, res.Wins, res.Losses,
			res.Draws, e.Category == "setchamps", e.Category == "dlc", nil, e.Counted, res.MatchPoints(), e.Category}
		if d, ok := rp.deltas[e.ID][id]; ok {
			h.Delta = &d
			elo += d
			low, high = min(low, elo), max(high, elo)
			chart = append(chart, communityChartJSON{e.StartsAt, int(math.Round(elo)), e.ID, e.Name, d})
			if d > 0 {
				adv.CurrentStreak++
				adv.BestStreak = max(adv.BestStreak, adv.CurrentStreak)
			} else {
				adv.CurrentStreak = 0
			}
		}
		history = append(history, h)
		if !e.Counted {
			continue
		}
		counted++
		rating.Wins += res.Wins
		rating.Losses += res.Losses
		rating.Draws += res.Draws
		rating.Points += res.MatchPoints()
		switch {
		case res.Place == 1:
			dist.P1++
			if e.Category == "setchamps" {
				adv.SetChampWins++
			}
		case res.Place == 2:
			dist.P2++
		case res.Place <= 4:
			dist.P34++
		case res.Place <= 8:
			dist.P58++
		default:
			dist.P9plus++
		}
		if res.Place <= 1 {
			rating.Top1++
		}
		if res.Place <= 4 {
			rating.Top4++
		}
		if res.Place <= 8 {
			rating.Top8++
		}
		places += float64(res.Place)
		if pe.field > 1 {
			percentiles += float64(pe.field-res.Place) / float64(pe.field-1)
		} else {
			percentiles++
		}
		m := berlinMonth(e.StartsAt)
		if len(months) == 0 || months[len(months)-1].Month != m {
			months = append(months, communityMonthJSON{Month: m})
		}
		cur := &months[len(months)-1]
		cur.Events++
		cur.Wins += res.Wins
		cur.Losses += res.Losses
		cur.Draws += res.Draws
		if h.Delta != nil {
			cur.Delta += *h.Delta
		}
	}
	if counted > 0 {
		avg, pct := places/float64(counted), percentiles/float64(counted)
		dist.AvgPlace, rating.AvgPercentile = &avg, &pct
	}
	if games := rating.Wins + rating.Losses + rating.Draws; games > 0 {
		wr := float64(rating.Wins) / float64(games)
		rating.Winrate = &wr
	}
	adv.EloGain, adv.EloRange = elo-community.Start, high-low
	slices.Reverse(history)
	if len(months) > 12 {
		months = months[len(months)-12:]
	}
	if months == nil {
		months = []communityMonthJSON{}
	}

	categories := []communityPartJSON{}
	for _, c := range community.Categories {
		if part, ok := v.part(id, c.Key, setNo); ok {
			part.Key, part.Label = c.Key, c.Label
			categories = append(categories, part)
		}
	}
	seasons := []communityPartJSON{}
	for i := len(v.seasons) - 1; i >= 0; i-- {
		if part, ok := v.part(id, "", v.seasons[i].SetNumber); ok {
			part.SetNumber, part.Name = v.seasons[i].SetNumber, v.seasons[i].Name
			seasons = append(seasons, part)
		}
	}
	writeJSON(w, struct {
		Enabled bool `json:"enabled"`
		Player  struct {
			ID     int64        `json:"id"`
			Name   string       `json:"name"`
			League *teamRefJSON `json:"league"`
		} `json:"player"`
		SelectedSeason *int                   `json:"selectedSeason"`
		Rating         communityRatingJSON    `json:"rating"`
		Categories     []communityPartJSON    `json:"categories"`
		Seasons        []communityPartJSON    `json:"seasons"`
		PlaceDist      any                    `json:"placeDist"`
		Monthly        []communityMonthJSON   `json:"monthly"`
		Advanced       any                    `json:"advanced"`
		Chart          []communityChartJSON   `json:"chart"`
		History        []communityHistoryJSON `json:"history"`
	}{true, struct {
		ID     int64        `json:"id"`
		Name   string       `json:"name"`
		League *teamRefJSON `json:"league"`
	}{p.ID, p.Name, v.leagueRef(id)}, selected, rating, categories, seasons, dist, months, adv, chart, history})
	return nil
}

type communityRecordJSON struct {
	PlayerID int64   `json:"playerId"`
	Name     string  `json:"name"`
	Value    float64 `json:"value"`
}

type communityMoverJSON struct {
	PlayerID int64  `json:"playerId"`
	Name     string `json:"name"`
	Delta    int    `json:"delta"`
	Elo      int    `json:"elo"`
	Events   int    `json:"events"`
}

type communityRiserJSON struct {
	PlayerID int64  `json:"playerId"`
	Name     string `json:"name"`
	Elo      int    `json:"elo"`
}

var germanWeekdays = []string{"Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"}

func (a *API) communityStats(w http.ResponseWriter, r *http.Request) error {
	v, err := a.communityView(r)
	if err != nil {
		return err
	}
	rp := v.ranking("", 0)
	sum := v.summary(rp)
	now := a.now()

	type tierCount struct {
		Key   string  `json:"key"`
		Label string  `json:"label"`
		Count int     `json:"count"`
		Pct   float64 `json:"pct"`
	}
	tiers := make([]tierCount, len(community.Tiers))
	for i, t := range community.Tiers {
		tiers[i] = tierCount{Key: t.Key, Label: t.Label}
	}
	type bucket struct {
		Lo    int `json:"lo"`
		Count int `json:"count"`
	}
	hist := []bucket{}
	elos := make([]float64, len(rp.list))
	states := map[string]int{}
	for i, s := range rp.list {
		elos[i] = s.rating.Elo
		t := slices.IndexFunc(tiers, func(c tierCount) bool { return c.Key == community.TierFor(s.rating.Elo).Key })
		tiers[t].Count++
		if home, ok := v.home[s.id]; ok && v.stores[home].State != nil {
			states[*v.stores[home].State]++
		}
	}
	for i := range tiers {
		if len(rp.list) > 0 {
			tiers[i].Pct = round1(100 * float64(tiers[i].Count) / float64(len(rp.list)))
		}
	}
	median := 0
	if len(elos) > 0 {
		slices.Sort(elos)
		lo := int(math.Floor(elos[0]/50)) * 50
		for b := lo; float64(b) <= elos[len(elos)-1]; b += 50 {
			hist = append(hist, bucket{Lo: b})
		}
		for _, e := range elos {
			hist[(int(math.Floor(e/50))*50-lo)/50].Count++
		}
		median = int(math.Round(elos[len(elos)/2]))
		if len(elos)%2 == 0 {
			median = int(math.Round((elos[len(elos)/2-1] + elos[len(elos)/2]) / 2))
		}
	}

	type monthJSON struct {
		Month   string `json:"month"`
		Events  int    `json:"events"`
		Players int    `json:"players"`
	}
	var months []monthJSON
	monthPlayers := map[int64]bool{}
	type weekdayJSON struct {
		Label string `json:"label"`
		Count int    `json:"count"`
	}
	weekdays := make([]weekdayJSON, 7)
	for i := range weekdays {
		weekdays[i].Label = germanWeekdays[i]
	}
	storeEvents := map[int64]int{}
	var biggest *store.CommunityEvent
	week, month := now.Add(-7*24*time.Hour).UTC().Format(time.RFC3339), now.Add(-30*24*time.Hour).UTC().Format(time.RFC3339)
	weekDelta, monthDelta, weekEvents, monthEvents := map[int64]float64{}, map[int64]float64{}, map[int64]int{}, map[int64]int{}
	for i := range v.data.Events {
		e := &v.data.Events[i]
		res := v.results[e.ID]
		if !e.Counted || len(res) == 0 {
			continue
		}
		m := berlinMonth(e.StartsAt)
		if len(months) == 0 || months[len(months)-1].Month != m {
			months = append(months, monthJSON{Month: m})
			clear(monthPlayers)
		}
		months[len(months)-1].Events++
		for _, rr := range res {
			if !monthPlayers[rr.PlayerID] {
				monthPlayers[rr.PlayerID] = true
				months[len(months)-1].Players++
			}
		}
		if t, err := time.Parse(time.RFC3339, e.StartsAt); err == nil {
			weekdays[(int(t.In(berlin).Weekday())+6)%7].Count++
		}
		storeEvents[e.StoreID]++
		if biggest == nil || len(res) > len(v.results[biggest.ID]) {
			biggest = e
		}
		for pid, d := range rp.deltas[e.ID] {
			if e.StartsAt >= month {
				monthDelta[pid] += d
				monthEvents[pid]++
			}
			if e.StartsAt >= week {
				weekDelta[pid] += d
				weekEvents[pid]++
			}
		}
	}
	if len(months) > 18 {
		months = months[len(months)-18:]
	}
	if months == nil {
		months = []monthJSON{}
	}

	type stateJSON struct {
		State   string `json:"state"`
		Players int    `json:"players"`
	}
	stateList := []stateJSON{}
	for st, n := range states {
		stateList = append(stateList, stateJSON{st, n})
	}
	slices.SortFunc(stateList, func(a, b stateJSON) int {
		return cmp.Or(cmp.Compare(b.Players, a.Players), strings.Compare(a.State, b.State))
	})

	type topStoreJSON struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		City   string `json:"city"`
		Events int    `json:"events"`
	}
	topStores := []topStoreJSON{}
	for _, st := range v.data.Stores {
		if n := storeEvents[st.ID]; n > 0 {
			topStores = append(topStores, topStoreJSON{st.ID, st.Name, st.City, n})
		}
	}
	slices.SortStableFunc(topStores, func(a, b topStoreJSON) int { return cmp.Compare(b.Events, a.Events) })
	topStores = topStores[:min(10, len(topStores))]

	movers := func(deltas map[int64]float64, events map[int64]int) []communityMoverJSON {
		out := []communityMoverJSON{}
		for _, s := range rp.list {
			if d, ok := deltas[s.id]; ok && d > 0 {
				out = append(out, communityMoverJSON{s.id, v.playerName(s.id), int(math.Round(d)), int(math.Round(s.rating.Elo)), events[s.id]})
			}
		}
		slices.SortStableFunc(out, func(a, b communityMoverJSON) int { return cmp.Compare(b.Delta, a.Delta) })
		return out[:min(5, len(out))]
	}
	risers := func(floor float64) []communityRiserJSON {
		out := []communityRiserJSON{}
		for _, s := range rp.list {
			if s.rating.Elo >= floor && s.rating.Elo-monthDelta[s.id] < floor {
				out = append(out, communityRiserJSON{s.id, v.playerName(s.id), int(math.Round(s.rating.Elo))})
			}
		}
		return out
	}

	record := func(value func(standing) (float64, bool)) *communityRecordJSON {
		var best *communityRecordJSON
		for _, s := range rp.list {
			if x, ok := value(s); ok && (best == nil || x > best.Value) {
				best = &communityRecordJSON{s.id, v.playerName(s.id), x}
			}
		}
		return best
	}
	type biggestJSON struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Players int    `json:"players"`
		Date    string `json:"date"`
		Store   string `json:"store"`
	}
	var big *biggestJSON
	if biggest != nil {
		big = &biggestJSON{biggest.ID, biggest.Name, len(v.results[biggest.ID]), biggest.StartsAt, v.storeLabel(biggest.StoreID)}
	}
	avgField := 0
	if sum.Events > 0 {
		avgField = int(math.Round(float64(sum.Results) / float64(sum.Events)))
	}
	writeJSON(w, map[string]any{
		"enabled": v.enabled(),
		"summary": map[string]int{"players": sum.Players, "events": sum.Events, "stores": sum.Stores, "results": sum.Results,
			"avgField": avgField, "medianElo": median},
		"tiers":     tiers,
		"eloHist":   hist,
		"monthly":   months,
		"weekdays":  weekdays,
		"states":    stateList,
		"topStores": topStores,
		"movers": map[string]any{"week": movers(weekDelta, weekEvents), "month": movers(monthDelta, monthEvents),
			"newMasters": risers(1200), "newDiamonds": risers(1150)},
		"records": map[string]any{
			"topElo":     record(func(s standing) (float64, bool) { return math.Round(s.rating.Elo), true }),
			"topPeak":    record(func(s standing) (float64, bool) { return math.Round(s.rating.Peak), true }),
			"mostEvents": record(func(s standing) (float64, bool) { return float64(s.rating.Events), true }),
			"mostWins":   record(func(s standing) (float64, bool) { return float64(s.wins), true }),
			"bestWinrate": record(func(s standing) (float64, bool) {
				games := s.wins + s.losses + s.draws
				return round1(100 * float64(s.wins) / float64(max(games, 1))), s.rating.Events >= 3 && games > 0
			}),
			"biggestEvent": big,
		},
	})
	return nil
}

type calendarEventJSON struct {
	Date     string  `json:"date"`
	EndDate  *string `json:"endDate"`
	Type     string  `json:"type"`
	Season   *int64  `json:"season"`
	Spieltag *int    `json:"spieltag"`
	Title    string  `json:"title"`
	ID       *int64  `json:"id"`
	Location *string `json:"location"`
	URL      *string `json:"url"`
}

// calendarEvents is /api/public/calendar-events: every dated matchday and the
// calendar entries, by day.
func (a *API) calendarEvents(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, se := range seasons {
		names[se.ID] = se.Name
	}
	matchdays, err := a.store.Matchdays(ctx, nil)
	if err != nil {
		return err
	}
	entries, err := a.store.CalendarEntries(ctx)
	if err != nil {
		return err
	}
	events := []calendarEventJSON{}
	for _, md := range matchdays {
		if md.DateFrom == nil {
			continue
		}
		season, no := md.SeasonID, md.No
		events = append(events, calendarEventJSON{Date: *md.DateFrom, EndDate: md.DateTo, Type: "matchday", Season: &season, Spieltag: &no,
			Title: names[md.SeasonID] + " · Spieltag " + strconv.Itoa(md.No)})
	}
	for _, e := range entries {
		id := e.ID
		events = append(events, calendarEventJSON{Date: e.StartsOn, EndDate: e.EndsOn, Type: e.Kind, Title: e.Title, ID: &id,
			Location: e.Location, URL: e.URL})
	}
	slices.SortStableFunc(events, func(a, b calendarEventJSON) int { return strings.Compare(a.Date, b.Date) })
	writeJSON(w, struct {
		Events      []calendarEventJSON `json:"events"`
		GeneratedAt int64               `json:"generatedAt"`
	}{events, a.now().UnixMilli()})
	return nil
}
