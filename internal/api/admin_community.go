package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/community"
	"inkwell/internal/store"
)

// /admin/community: stores, their events and results, the community players
// (rename, link to a league player, erase), and the calendar entries.

const (
	maxStoreName        = 120
	maxStoreAddress     = 200
	maxStoreCity        = 80
	maxStoreState       = 8
	maxCommunityURL     = 300
	maxEventName        = 120
	maxEventFormat      = 60
	maxExcludedReason   = 200
	maxCommunityName    = 60
	maxResults          = 2048
	maxCalendarTitle    = 120
	maxCalendarLocation = 120
	// Room for maxResults lines of a name and five numbers.
	maxResultsRequest = 512 << 10
)

func (a *API) routeAdminCommunity(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/community", admin(a.adminCommunity))
	a.mux.Handle("POST /api/admin/community/stores", admin(a.mutation(a.adminCreateCommunityStore)))
	a.mux.Handle("POST /api/admin/community/stores/{id}", admin(a.mutation(a.adminUpdateCommunityStore)))
	a.mux.Handle("POST /api/admin/community/stores/{id}/delete", admin(a.mutation(a.adminDeleteCommunityStore)))
	a.mux.Handle("POST /api/admin/community/events", admin(a.mutation(a.adminCreateCommunityEvent)))
	a.mux.Handle("GET /api/admin/community/events/{id}", admin(a.adminCommunityEvent))
	a.mux.Handle("POST /api/admin/community/events/{id}", admin(a.mutation(a.adminUpdateCommunityEvent)))
	a.mux.Handle("POST /api/admin/community/events/{id}/delete", admin(a.mutation(a.adminDeleteCommunityEvent)))
	a.mux.Handle("POST /api/admin/community/events/{id}/results", admin(a.mutationUpTo(maxResultsRequest, a.adminCommunityResults)))
	a.mux.Handle("POST /api/admin/community/players/{id}", admin(a.mutation(a.adminUpdateCommunityPlayer)))
	a.mux.Handle("POST /api/admin/community/players/{id}/erase", admin(a.mutation(a.adminEraseCommunityPlayer)))
	a.mux.Handle("GET /api/admin/calendar-events", admin(a.adminCalendarEntries))
	a.mux.Handle("POST /api/admin/calendar-events", admin(a.mutation(a.adminCreateCalendarEntry)))
	a.mux.Handle("POST /api/admin/calendar-events/{id}", admin(a.mutation(a.adminUpdateCalendarEntry)))
	a.mux.Handle("POST /api/admin/calendar-events/{id}/delete", admin(a.mutation(a.adminDeleteCalendarEntry)))
}

type adminCommunityStoreJSON struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Address *string  `json:"address"`
	City    string   `json:"city"`
	State   *string  `json:"state"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
	Website *string  `json:"website"`
	Events  int      `json:"events"`
}

type adminCommunityEventJSON struct {
	ID             int64   `json:"id"`
	StoreID        int64   `json:"storeId"`
	Name           string  `json:"name"`
	StartsAt       string  `json:"startsAt"`
	Category       string  `json:"category"`
	Format         *string `json:"format"`
	Capacity       *int    `json:"capacity"`
	SignupURL      *string `json:"signupUrl"`
	Counted        bool    `json:"counted"`
	ExcludedReason *string `json:"excludedReason"`
	Results        int     `json:"results"`
}

type adminCommunityPlayerJSON struct {
	ID     int64        `json:"id"`
	Name   string       `json:"name"`
	Player *teamRefJSON `json:"player"`
	Erased bool         `json:"erased"`
	Events int          `json:"events"`
}

type adminCommunityJSON struct {
	Stores     []adminCommunityStoreJSON  `json:"stores"`
	Events     []adminCommunityEventJSON  `json:"events"`
	Players    []adminCommunityPlayerJSON `json:"players"`
	Categories []communityCategoryJSON    `json:"categories"`
}

func toAdminCommunityEvent(e store.CommunityEvent, results int) adminCommunityEventJSON {
	return adminCommunityEventJSON{e.ID, e.StoreID, e.Name, e.StartsAt, e.Category, e.Format, e.Capacity, e.SignupURL, e.Counted, e.ExcludedReason, results}
}

func (a *API) writeAdminCommunity(w http.ResponseWriter, r *http.Request) error {
	d, err := a.store.Community(r.Context())
	if err != nil {
		return err
	}
	results, events := map[int64]int{}, map[int64]int{}
	for _, res := range d.Results {
		results[res.EventID]++
		events[res.PlayerID]++
	}
	storeEvents := map[int64]int{}
	out := adminCommunityJSON{Stores: []adminCommunityStoreJSON{}, Events: []adminCommunityEventJSON{}, Players: []adminCommunityPlayerJSON{},
		Categories: communityCategories()[1:]}
	for i := len(d.Events) - 1; i >= 0; i-- {
		e := d.Events[i]
		storeEvents[e.StoreID]++
		out.Events = append(out.Events, toAdminCommunityEvent(e, results[e.ID]))
	}
	for _, st := range d.Stores {
		out.Stores = append(out.Stores, adminCommunityStoreJSON{st.ID, st.Name, st.Address, st.City, st.State, st.Lat, st.Lng, st.Website, storeEvents[st.ID]})
	}
	for _, p := range d.Players {
		var ref *teamRefJSON
		if p.PlayerSlug != nil {
			ref = &teamRefJSON{*p.PlayerSlug, *p.PlayerName}
		}
		out.Players = append(out.Players, adminCommunityPlayerJSON{p.ID, p.Name, ref, p.Erased, events[p.ID]})
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminCommunity(w http.ResponseWriter, r *http.Request) error {
	return a.writeAdminCommunity(w, r)
}

func communityError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoCommunityStore):
		return NotFound("Diesen Laden gibt es nicht.").On("storeId")
	case errors.Is(err, store.ErrStoreInUse):
		return Conflict("Zu diesem Laden gibt es Events. Lösch oder verschieb sie zuerst.")
	case errors.Is(err, store.ErrNoCommunityEvent):
		return NotFound("Dieses Event gibt es nicht.")
	case errors.Is(err, store.ErrNoCommunityPlayer):
		return NotFound("Diese Person gibt es nicht.")
	case errors.Is(err, store.ErrCommunityNameTaken):
		return Conflict("So heißt schon jemand anderes in der Community.").On("name")
	case errors.Is(err, store.ErrCommunityPlayerErased):
		return Conflict("Diese Person ist gelöscht.")
	case errors.Is(err, store.ErrPlayerLinked):
		return Conflict("Diese Ligaperson ist schon mit jemand anderem verknüpft.").On("player")
	case errors.Is(err, store.ErrNoPlayer):
		return BadRequest("Diese Ligaperson gibt es nicht.").On("player")
	case errors.Is(err, store.ErrNoCalendarEntry):
		return NotFound("Diesen Termin gibt es nicht.")
	}
	return err
}

func textField(p *string, field, what string, max int, required bool) (*string, error) {
	v := optionalText(p)
	switch {
	case v == nil && required:
		return nil, BadRequest("Bitte gib " + what + " an.").On(field)
	case tooLong(v, max):
		return nil, BadRequest(strings.ToUpper(what[:1]) + what[1:] + " ist zu lang (höchstens " + strconv.Itoa(max) + " Zeichen).").On(field)
	}
	return v, nil
}

type communityStoreRequest struct {
	Name    *string  `json:"name"`
	Address *string  `json:"address"`
	City    *string  `json:"city"`
	State   *string  `json:"state"`
	Lat     *float64 `json:"lat"`
	Lng     *float64 `json:"lng"`
	Website *string  `json:"website"`
}

func (req communityStoreRequest) settings() (store.CommunityStoreSettings, error) {
	var st store.CommunityStoreSettings
	name, err := textField(req.Name, "name", "einen Namen", maxStoreName, true)
	if err != nil {
		return st, err
	}
	city, err := textField(req.City, "city", "den Ort", maxStoreCity, true)
	if err != nil {
		return st, err
	}
	st.Name, st.City = *name, *city
	if st.Address, err = textField(req.Address, "address", "die Adresse", maxStoreAddress, false); err != nil {
		return st, err
	}
	if st.State, err = textField(req.State, "state", "das Bundesland", maxStoreState, false); err != nil {
		return st, err
	}
	if st.State != nil {
		up := strings.ToUpper(*st.State)
		st.State = &up
	}
	switch {
	case req.Lat != nil && req.Lng == nil:
		return st, BadRequest("Zur Breite gehört eine Länge.").On("lng")
	case req.Lng != nil && req.Lat == nil:
		return st, BadRequest("Zur Länge gehört eine Breite.").On("lat")
	case req.Lat != nil && (*req.Lat < -90 || *req.Lat > 90):
		return st, BadRequest("Die Breite liegt zwischen -90 und 90.").On("lat")
	case req.Lng != nil && (*req.Lng < -180 || *req.Lng > 180):
		return st, BadRequest("Die Länge liegt zwischen -180 und 180.").On("lng")
	}
	st.Lat, st.Lng = req.Lat, req.Lng
	if st.Website = optionalText(req.Website); st.Website != nil && !isHTTPS(*st.Website, maxCommunityURL) {
		return st, BadRequest("Die Website muss eine https-Adresse sein (höchstens " + strconv.Itoa(maxCommunityURL) + " Zeichen).").On("website")
	}
	return st, nil
}

func (a *API) adminCreateCommunityStore(w http.ResponseWriter, r *http.Request) error {
	var req communityStoreRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	st, err := req.settings()
	if err != nil {
		return err
	}
	if _, err := a.store.CreateCommunityStore(r.Context(), st, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

const msgNoAdminStore = "Diesen Laden gibt es nicht."

func (a *API) adminUpdateCommunityStore(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminStore)
	if err != nil {
		return err
	}
	var req communityStoreRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	st, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateCommunityStore(r.Context(), id, st, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrNoCommunityStore) {
			return NotFound(msgNoAdminStore)
		}
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

func (a *API) adminDeleteCommunityStore(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminStore)
	if err != nil {
		return err
	}
	if err := a.store.DeleteCommunityStore(r.Context(), id, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrNoCommunityStore) {
			return NotFound(msgNoAdminStore)
		}
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

type communityEventRequest struct {
	StoreID        *int64  `json:"storeId"`
	Name           *string `json:"name"`
	StartsAt       *string `json:"startsAt"`
	Category       *string `json:"category"`
	Format         *string `json:"format"`
	Capacity       *int    `json:"capacity"`
	SignupURL      *string `json:"signupUrl"`
	Counted        *bool   `json:"counted"`
	ExcludedReason *string `json:"excludedReason"`
}

func (req communityEventRequest) settings() (store.CommunityEventSettings, error) {
	var e store.CommunityEventSettings
	if req.StoreID == nil {
		return e, BadRequest("Bitte wähl einen Laden.").On("storeId")
	}
	e.StoreID = *req.StoreID
	name, err := textField(req.Name, "name", "einen Namen", maxEventName, true)
	if err != nil {
		return e, err
	}
	e.Name = *name
	if req.StartsAt == nil {
		return e, BadRequest("Bitte gib den Beginn an.").On("startsAt")
	}
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.StartsAt))
	if err != nil {
		start, err = time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(*req.StartsAt), berlin)
	}
	if err != nil {
		return e, BadRequest("Der Beginn ist keine gültige Zeit.").On("startsAt")
	}
	e.StartsAt = start.UTC().Format(time.RFC3339)
	if req.Category == nil || !community.ValidCategory(*req.Category) {
		return e, BadRequest("Bitte wähl eine Kategorie.").On("category")
	}
	e.Category = *req.Category
	if e.Format, err = textField(req.Format, "format", "das Format", maxEventFormat, false); err != nil {
		return e, err
	}
	if req.Capacity != nil && (*req.Capacity < 1 || *req.Capacity > 10000) {
		return e, BadRequest("Die Plätze liegen zwischen 1 und 10000.").On("capacity")
	}
	e.Capacity = req.Capacity
	if e.SignupURL = optionalText(req.SignupURL); e.SignupURL != nil && !isHTTPS(*e.SignupURL, maxCommunityURL) {
		return e, BadRequest("Die Anmeldung muss eine https-Adresse sein (höchstens " + strconv.Itoa(maxCommunityURL) + " Zeichen).").On("signupUrl")
	}
	e.Counted = req.Counted == nil || *req.Counted
	if e.ExcludedReason, err = textField(req.ExcludedReason, "excludedReason", "den Grund", maxExcludedReason, false); err != nil {
		return e, err
	}
	if e.Counted {
		e.ExcludedReason = nil
	}
	return e, nil
}

const msgNoAdminEvent = "Dieses Event gibt es nicht."

func (a *API) adminCreateCommunityEvent(w http.ResponseWriter, r *http.Request) error {
	var req communityEventRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	e, err := req.settings()
	if err != nil {
		return err
	}
	if _, err := a.store.CreateCommunityEvent(r.Context(), e, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

func (a *API) adminUpdateCommunityEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminEvent)
	if err != nil {
		return err
	}
	var req communityEventRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	e, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateCommunityEvent(r.Context(), id, e, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

func (a *API) adminDeleteCommunityEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminEvent)
	if err != nil {
		return err
	}
	if err := a.store.DeleteCommunityEvent(r.Context(), id, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

type adminResultJSON struct {
	Name   string `json:"name"`
	Place  int    `json:"place"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`
	Draws  int    `json:"draws"`
	Points *int   `json:"points"`
	// An erased player's result, which saving the results keeps as it is.
	Erased bool `json:"erased"`
}

func (a *API) writeAdminCommunityEvent(w http.ResponseWriter, r *http.Request, id int64) error {
	d, err := a.store.Community(r.Context())
	if err != nil {
		return err
	}
	names, erased := map[int64]string{}, map[int64]bool{}
	for _, p := range d.Players {
		names[p.ID], erased[p.ID] = p.Name, p.Erased
	}
	results := map[int64]int{}
	for _, res := range d.Results {
		results[res.EventID]++
	}
	for _, e := range d.Events {
		if e.ID != id {
			continue
		}
		out := []adminResultJSON{}
		for _, res := range d.Results {
			if res.EventID == id {
				out = append(out, adminResultJSON{names[res.PlayerID], res.Place, res.Wins, res.Losses, res.Draws, res.Points, erased[res.PlayerID]})
			}
		}
		writeJSON(w, struct {
			Event   adminCommunityEventJSON `json:"event"`
			Results []adminResultJSON       `json:"results"`
		}{toAdminCommunityEvent(e, results[id]), out})
		return nil
	}
	return NotFound(msgNoAdminEvent)
}

func (a *API) adminCommunityEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminEvent)
	if err != nil {
		return err
	}
	return a.writeAdminCommunityEvent(w, r, id)
}

func (a *API) adminCommunityResults(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminEvent)
	if err != nil {
		return err
	}
	var req struct {
		Results []struct {
			Name   *string `json:"name"`
			Place  *int    `json:"place"`
			Wins   *int    `json:"wins"`
			Losses *int    `json:"losses"`
			Draws  *int    `json:"draws"`
			Points *int    `json:"points"`
		} `json:"results"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if len(req.Results) > maxResults {
		return BadRequest("Höchstens " + strconv.Itoa(maxResults) + " Ergebnisse je Event.").On("results")
	}
	entries := make([]store.ResultEntry, 0, len(req.Results))
	keys := map[string]bool{}
	for i, res := range req.Results {
		field := "results." + strconv.Itoa(i) + "."
		line := "Zeile " + strconv.Itoa(i+1) + ": "
		name := optionalText(res.Name)
		if name != nil && store.IsErasedName(*name) {
			// An erased player's line: their result stays as it is.
			continue
		}
		switch {
		case name == nil:
			return BadRequest(line + "Es fehlt der Name.").On(field + "name")
		case utf8.RuneCountInString(*name) > maxCommunityName:
			return BadRequest(line + "Der Name hat höchstens " + strconv.Itoa(maxCommunityName) + " Zeichen.").On(field + "name")
		case keys[store.CommunityNameKey(*name)]:
			return BadRequest(line + *name + " steht schon weiter oben.").On(field + "name")
		case res.Place == nil || *res.Place < 1 || *res.Place > 10000:
			return BadRequest(line + "Die Platzierung ist eine Zahl ab 1.").On(field + "place")
		}
		keys[store.CommunityNameKey(*name)] = true
		e := store.ResultEntry{Name: *name, Place: *res.Place, Points: res.Points}
		for _, n := range []struct {
			v    *int
			to   *int
			name string
		}{{res.Wins, &e.Wins, "wins"}, {res.Losses, &e.Losses, "losses"}, {res.Draws, &e.Draws, "draws"}, {res.Points, nil, "points"}} {
			if n.v == nil {
				continue
			}
			if *n.v < 0 || *n.v > 1000 {
				return BadRequest(line + "Siege, Niederlagen, Unentschieden und Punkte sind Zahlen von 0 bis 1000.").On(field + n.name)
			}
			if n.to != nil {
				*n.to = *n.v
			}
		}
		entries = append(entries, e)
	}
	if err := a.store.SetCommunityResults(r.Context(), id, entries, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrDuplicateResult) {
			return BadRequest("Eine Person steht doppelt in den Ergebnissen.").On("results")
		}
		return communityError(err)
	}
	return a.writeAdminCommunityEvent(w, r, id)
}

const msgNoAdminPlayer = "Diese Person gibt es nicht."

func (a *API) adminUpdateCommunityPlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminPlayer)
	if err != nil {
		return err
	}
	var req struct {
		Name   *string `json:"name"`
		Player *string `json:"player"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	name, err := textField(req.Name, "name", "einen Namen", maxCommunityName, true)
	if err != nil {
		return err
	}
	if err := a.store.UpdateCommunityPlayer(r.Context(), id, *name, optionalText(req.Player), &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

func (a *API) adminEraseCommunityPlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoAdminPlayer)
	if err != nil {
		return err
	}
	if err := a.store.EraseCommunityPlayer(r.Context(), id, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCommunity(w, r)
}

var calendarKinds = []string{"league", "external", "community"}

type adminCalendarEntryJSON struct {
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	StartsOn string  `json:"startsOn"`
	EndsOn   *string `json:"endsOn"`
	Kind     string  `json:"kind"`
	Location *string `json:"location"`
	URL      *string `json:"url"`
}

func (a *API) writeAdminCalendar(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.CalendarEntries(r.Context())
	if err != nil {
		return err
	}
	out := make([]adminCalendarEntryJSON, len(list))
	for i, e := range list {
		out[i] = adminCalendarEntryJSON{e.ID, e.Title, e.StartsOn, e.EndsOn, e.Kind, e.Location, e.URL}
	}
	writeJSON(w, map[string]any{"entries": out})
	return nil
}

func (a *API) adminCalendarEntries(w http.ResponseWriter, r *http.Request) error {
	return a.writeAdminCalendar(w, r)
}

// calendarLink is an https address or a path on this site.
func calendarLink(s string) bool {
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return len(s) <= maxCommunityURL && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '\\' })
	}
	return isHTTPS(s, maxCommunityURL)
}

func calendarSettings(r *http.Request) (store.CalendarSettings, error) {
	var req struct {
		Title    *string `json:"title"`
		StartsOn *string `json:"startsOn"`
		EndsOn   *string `json:"endsOn"`
		Kind     *string `json:"kind"`
		Location *string `json:"location"`
		URL      *string `json:"url"`
	}
	var c store.CalendarSettings
	if err := decodeBody(r, &req); err != nil {
		return c, err
	}
	title, err := textField(req.Title, "title", "einen Titel", maxCalendarTitle, true)
	if err != nil {
		return c, err
	}
	c.Title = *title
	if req.StartsOn == nil || !isDay(*req.StartsOn) {
		return c, BadRequest("Bitte gib den ersten Tag an (JJJJ-MM-TT).").On("startsOn")
	}
	c.StartsOn = *req.StartsOn
	if c.EndsOn = optionalText(req.EndsOn); c.EndsOn != nil && (!isDay(*c.EndsOn) || *c.EndsOn < c.StartsOn) {
		return c, BadRequest("Der letzte Tag liegt am oder nach dem ersten (JJJJ-MM-TT).").On("endsOn")
	}
	if c.EndsOn != nil && *c.EndsOn == c.StartsOn {
		c.EndsOn = nil
	}
	if req.Kind == nil || !slices.Contains(calendarKinds, *req.Kind) {
		return c, BadRequest("Bitte wähl eine Art.").On("kind")
	}
	c.Kind = *req.Kind
	if c.Location, err = textField(req.Location, "location", "den Ort", maxCalendarLocation, false); err != nil {
		return c, err
	}
	if c.URL = optionalText(req.URL); c.URL != nil && !calendarLink(*c.URL) {
		return c, BadRequest("Der Link ist eine https-Adresse oder ein Pfad dieser Seite wie /tabelle.").On("url")
	}
	return c, nil
}

const msgNoCalendarEntry = "Diesen Termin gibt es nicht."

func (a *API) adminCreateCalendarEntry(w http.ResponseWriter, r *http.Request) error {
	c, err := calendarSettings(r)
	if err != nil {
		return err
	}
	if _, err := a.store.CreateCalendarEntry(r.Context(), c, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCalendar(w, r)
}

func (a *API) adminUpdateCalendarEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoCalendarEntry)
	if err != nil {
		return err
	}
	c, err := calendarSettings(r)
	if err != nil {
		return err
	}
	if err := a.store.UpdateCalendarEntry(r.Context(), id, c, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCalendar(w, r)
}

func (a *API) adminDeleteCalendarEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", msgNoCalendarEntry)
	if err != nil {
		return err
	}
	if err := a.store.DeleteCalendarEntry(r.Context(), id, &accountFrom(r).ID); err != nil {
		return communityError(err)
	}
	return a.writeAdminCalendar(w, r)
}
