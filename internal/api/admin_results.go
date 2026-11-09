package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/store"
)

// The admin's results (/admin/ergebnisse): what still needs a result or
// publishing, and the editor for one match's tables and games.

func (a *API) routeAdminResults(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/results", admin(a.adminResults))
	a.mux.Handle("GET /api/admin/results/{id}", admin(a.adminResult))
	a.mux.Handle("POST /api/admin/results/{id}", admin(a.mutation(a.adminSaveResult)))
	a.mux.Handle("POST /api/admin/results/{id}/publish", admin(a.mutation(a.adminPublishResult)))
	a.mux.Handle("POST /api/admin/results/{id}/live", admin(a.mutation(a.adminLiveResult)))
	a.mux.Handle("POST /api/admin/results/{id}/reset", admin(a.mutation(a.adminResetResult)))
}

type resultTeamJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type resultRowJSON struct {
	ID          int64          `json:"id"`
	Stage       string         `json:"stage"`
	StageLabel  *string        `json:"stageLabel"`
	MatchdayNo  *int           `json:"matchdayNo"`
	Division    int            `json:"division"`
	TeamA       resultTeamJSON `json:"teamA"`
	TeamB       resultTeamJSON `json:"teamB"`
	ScheduledAt *string        `json:"scheduledAt"`
	Published   bool           `json:"published"`
	HasResult   bool           `json:"hasResult"`
	IsLive      bool           `json:"isLive"`
	Imported    bool           `json:"imported"`
	GamesA      int            `json:"gamesA"`
	GamesB      int            `json:"gamesB"`
	// The score is the official one, not the games.
	Official bool `json:"official"`
	// "open" (no result though the match is due), "unpublished" (a result
	// nobody sees yet) or null.
	Todo *string `json:"todo"`
}

type resultCountsJSON struct {
	Open        int `json:"open"`
	Unpublished int `json:"unpublished"`
	All         int `json:"all"`
}

type adminResultsResponse struct {
	Season  *store.Season    `json:"season"`
	Seasons []store.Season   `json:"seasons"`
	Status  string           `json:"status"`
	Counts  resultCountsJSON `json:"counts"`
	Matches []resultRowJSON  `json:"matches"`
}

const (
	todoOpen        = "open"
	todoUnpublished = "unpublished"
)

var resultFilters = map[string]string{"alle": "", "offen": todoOpen, "unveroeffentlicht": todoUnpublished}

// resultTodo is what a match still needs at now: a result once its matchday
// has ended or its time has passed, then publishing.
func resultTodo(m store.ResultRow, now time.Time) *string {
	var todo string
	switch {
	case m.HasResult && !m.Published:
		todo = todoUnpublished
	case !m.HasResult && resultDue(m, now):
		todo = todoOpen
	default:
		return nil
	}
	return &todo
}

func resultDue(m store.ResultRow, now time.Time) bool {
	if m.MatchdayEnd != nil && *m.MatchdayEnd < now.In(berlin).Format(time.DateOnly) {
		return true
	}
	if m.ScheduledAt != nil {
		at, err := time.Parse(time.RFC3339, *m.ScheduledAt)
		return err == nil && at.Before(now)
	}
	return false
}

func todoRank(todo *string) int {
	switch {
	case todo == nil:
		return 2
	case *todo == todoOpen:
		return 0
	}
	return 1
}

func (a *API) adminResults(w http.ResponseWriter, r *http.Request) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "alle"
	}
	filter, ok := resultFilters[status]
	if !ok {
		return BadRequest("Unbekannter Filter.").On("status")
	}
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	resp := adminResultsResponse{Season: season, Seasons: seasons, Status: status, Matches: []resultRowJSON{}}
	if season == nil {
		writeJSON(w, resp)
		return nil
	}
	rows, err := a.store.ResultMatches(ctx, season.ID)
	if err != nil {
		return err
	}
	now := a.now()
	for _, m := range rows {
		todo := resultTodo(m, now)
		resp.Counts.All++
		switch todoRank(todo) {
		case 0:
			resp.Counts.Open++
		case 1:
			resp.Counts.Unpublished++
		}
		if filter != "" && (todo == nil || *todo != filter) {
			continue
		}
		resp.Matches = append(resp.Matches, resultRowJSON{
			ID: m.ID, Stage: m.Stage, StageLabel: stageLabel(m.Stage), MatchdayNo: m.MatchdayNo, Division: m.Division,
			TeamA: resultTeamJSON{m.TeamA.ID, m.TeamA.Name, m.TeamA.Slug}, TeamB: resultTeamJSON{m.TeamB.ID, m.TeamB.Name, m.TeamB.Slug},
			ScheduledAt: m.ScheduledAt, Published: m.Published, HasResult: m.HasResult, IsLive: m.IsLive, Imported: m.Imported,
			GamesA: m.GamesA, GamesB: m.GamesB, Official: m.Official, Todo: todo,
		})
	}
	slices.SortStableFunc(resp.Matches, func(x, y resultRowJSON) int { return todoRank(x.Todo) - todoRank(y.Todo) })
	writeJSON(w, resp)
	return nil
}

type resultPlayerJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// "captain", "player", "sub", or "" for someone at a table who isn't on the roster.
	Role string `json:"role"`
}

type resultSideJSON struct {
	resultTeamJSON
	Players []resultPlayerJSON `json:"players"`
}

type resultDeckJSON struct {
	ID       int64   `json:"id"`
	Slot     int     `json:"slot"`
	PlayerID int64   `json:"playerId"`
	Player   string  `json:"player"`
	Name     *string `json:"name"`
	Inks     string  `json:"inks"`
}

type resultGameJSON struct {
	GameNo   int    `json:"gameNo"`
	Winner   string `json:"winner"`
	Overtime bool   `json:"overtime"`
	Awarded  bool   `json:"awarded"`
	AOnPlay  *bool  `json:"aOnPlay"`
}

type resultTableJSON struct {
	TableNo int              `json:"tableNo"`
	PlayerA *int64           `json:"playerA"`
	PlayerB *int64           `json:"playerB"`
	InkA    *string          `json:"inkA"`
	InkB    *string          `json:"inkB"`
	DeckA   *int64           `json:"deckA"`
	DeckB   *int64           `json:"deckB"`
	Games   []resultGameJSON `json:"games"`
}

type adminResultResponse struct {
	ID          int64           `json:"id"`
	Season      resultSeason    `json:"season"`
	Stage       string          `json:"stage"`
	StageLabel  *string         `json:"stageLabel"`
	Knockout    bool            `json:"knockout"`
	Matchday    *store.Matchday `json:"matchday"`
	Division    int             `json:"division"`
	ScheduledAt *string         `json:"scheduledAt"`
	TeamA       resultSideJSON  `json:"teamA"`
	TeamB       resultSideJSON  `json:"teamB"`
	Published   bool            `json:"published"`
	HasResult   bool            `json:"hasResult"`
	IsLive      bool            `json:"isLive"`
	Imported    bool            `json:"imported"`
	// The official score, null when the games count.
	ScoreA *int                        `json:"scoreA"`
	ScoreB *int                        `json:"scoreB"`
	Tables []resultTableJSON           `json:"tables"`
	Decks  map[string][]resultDeckJSON `json:"decks"`
	// The draft room seated the tables: its games can only be ended with a
	// complete result here, or reset.
	RoomSeated bool `json:"roomSeated"`
	// A semi the final and third place match were made from: its winner stays.
	Followed bool `json:"followed"`
}

type resultSeason struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toResultSide(s store.ResultSide) (resultSideJSON, []resultDeckJSON) {
	side := resultSideJSON{resultTeamJSON{s.ID, s.Name, s.Slug}, make([]resultPlayerJSON, len(s.Players))}
	for i, p := range s.Players {
		side.Players[i] = resultPlayerJSON(p)
	}
	decks := make([]resultDeckJSON, len(s.Decks))
	for i, d := range s.Decks {
		decks[i] = resultDeckJSON(d)
	}
	return side, decks
}

func toAdminResult(m *store.ResultMatch) adminResultResponse {
	out := adminResultResponse{
		ID: m.ID, Season: resultSeason{m.SeasonID, m.SeasonName}, Stage: m.Stage, StageLabel: stageLabel(m.Stage), Knockout: m.Knockout(),
		Matchday: m.Matchday, Division: m.Division, ScheduledAt: m.ScheduledAt,
		Published: m.Published, HasResult: m.HasResult, IsLive: m.IsLive, Imported: m.Imported, ScoreA: m.ScoreA, ScoreB: m.ScoreB,
		Tables: make([]resultTableJSON, len(m.Tables)), Decks: map[string][]resultDeckJSON{},
		RoomSeated: m.RoomSeated, Followed: m.Followed,
	}
	out.TeamA, out.Decks["a"] = toResultSide(m.A)
	out.TeamB, out.Decks["b"] = toResultSide(m.B)
	for i, t := range m.Tables {
		tj := resultTableJSON{t.No, t.PlayerA, t.PlayerB, t.InkA, t.InkB, t.DeckA, t.DeckB, make([]resultGameJSON, len(t.Games))}
		for j, g := range t.Games {
			tj.Games[j] = resultGameJSON{g.No, g.Winner, g.Overtime, g.Awarded, g.AOnPlay}
		}
		out.Tables[i] = tj
	}
	return out
}

var resultRuleMessages = map[string]string{
	store.RuleTableNo:        "Tische sind von 1 bis " + strconv.Itoa(store.MaxTables) + " nummeriert.",
	store.RuleTableTwice:     "Diesen Tisch gibt es schon.",
	store.RuleDeciderStage:   "Entscheidungsspiele gibt es nur in K.-o.-Spielen.",
	store.RuleDeciderMissing: "Vor einem Entscheidungsspiel müssen alle Tische davor eingetragen sein.",
	store.RuleDeciderLevel:   "Ein Entscheidungsspiel gibt es nur, solange das Match bis dahin unentschieden steht.",
	store.RulePlayerRoster:   "Diese Person steht nicht im Kader dieses Teams.",
	store.RulePlayerTwice:    "Diese Person spielt schon an einem anderen Tisch.",
	store.RuleInk:            "Bitte wähle eine oder zwei Farben.",
	store.RuleDeck:           "Dieses Deck gehört nicht zu diesem Team in diesem Match.",
	store.RuleDeckPlayer:     "Dieses Deck hat eine andere Person eingereicht.",
	store.RuleGameNo:         "Ein Tisch hat Game 1 und höchstens Game 2.",
	store.RuleDeciderGames:   "Ein Entscheidungsspiel hat nur ein Game.",
	store.RuleWinner:         "Bitte wähle, wer das Game gewonnen hat.",
	store.RuleDraw:           "Unentschieden geht nur nach Overtime.",
	store.RuleScorePair:      "Gib das offizielle Ergebnis für beide Teams an oder für keins.",
	store.RuleScoreRange:     "Das offizielle Ergebnis liegt zwischen 0 und " + strconv.Itoa(store.MaxScore) + ".",
	store.RuleNoWinner:       "Ein K.-o.-Spiel braucht einen Sieger. Trag ein Entscheidungsspiel ein.",
}

func resultError(err error) error {
	var re *store.ResultError
	switch {
	case errors.As(err, &re):
		return BadRequest(resultRuleMessages[re.Rule]).On(re.Field)
	case errors.Is(err, store.ErrNoResultMatch):
		return NotFound("Kein solches Spiel.")
	case errors.Is(err, store.ErrPublishedIncomplete):
		return Conflict("Das Ergebnis ist veröffentlicht und bleibt vollständig. Zieh die Veröffentlichung zuerst zurück.").On("complete")
	case errors.Is(err, store.ErrPublishWithoutResult):
		return Conflict("Veröffentlichen geht erst mit einem Ergebnis oder während das Match live läuft.")
	case errors.Is(err, store.ErrLiveWithResult):
		return Conflict("Das Match hat schon ein Ergebnis und kann nicht mehr live sein.")
	case errors.Is(err, store.ErrRoomHoldsGames):
		return Conflict("Die Spiele dieses Matches laufen im Draft-Raum. Korrigiere sie dort, schließ das Match hier mit einem vollständigen Ergebnis ab oder setz es zurück.").On("complete")
	case errors.Is(err, store.ErrSemiFollowed):
		return Conflict("Finale und Spiel um Platz 3 sind schon aus diesem Halbfinale angesetzt. Lösch sie unter Playoffs, bevor du den Sieger änderst.")
	}
	return err
}

func pathResultMatch(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Kein solches Spiel.")
	}
	return id, nil
}

func (a *API) writeAdminResult(w http.ResponseWriter, r *http.Request, id int64) error {
	m, err := a.store.ResultMatch(r.Context(), id)
	if err != nil {
		return resultError(err)
	}
	writeJSON(w, toAdminResult(m))
	return nil
}

func (a *API) adminResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathResultMatch(r)
	if err != nil {
		return err
	}
	return a.writeAdminResult(w, r, id)
}

type resultRequest struct {
	Tables   []resultTableJSON `json:"tables"`
	ScoreA   *int              `json:"scoreA"`
	ScoreB   *int              `json:"scoreB"`
	Complete bool              `json:"complete"`
}

func (req resultRequest) result() store.Result {
	res := store.Result{Tables: make([]store.ResultTable, len(req.Tables)), ScoreA: req.ScoreA, ScoreB: req.ScoreB, Complete: req.Complete}
	for i, t := range req.Tables {
		st := store.ResultTable{No: t.TableNo, PlayerA: t.PlayerA, PlayerB: t.PlayerB, InkA: t.InkA, InkB: t.InkB, DeckA: t.DeckA, DeckB: t.DeckB,
			Games: make([]store.ResultGame, len(t.Games))}
		for j, g := range t.Games {
			st.Games[j] = store.ResultGame{No: g.GameNo, Winner: g.Winner, Overtime: g.Overtime, Awarded: g.Awarded, AOnPlay: g.AOnPlay}
		}
		res.Tables[i] = st
	}
	return res
}

func (a *API) adminSaveResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathResultMatch(r)
	if err != nil {
		return err
	}
	var req resultRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SaveResult(r.Context(), id, req.result(), &accountFrom(r).ID); err != nil {
		return resultError(err)
	}
	a.hub.Notify(id)
	a.kickNotify()
	return a.writeAdminResult(w, r, id)
}

func (a *API) adminPublishResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathResultMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		Published bool `json:"published"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetResultPublished(r.Context(), id, req.Published, &accountFrom(r).ID); err != nil {
		return resultError(err)
	}
	a.hub.Notify(id)
	a.kickNotify()
	return a.writeAdminResult(w, r, id)
}

func (a *API) adminLiveResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathResultMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		Live bool `json:"live"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetResultLive(r.Context(), id, req.Live, &accountFrom(r).ID); err != nil {
		return resultError(err)
	}
	a.hub.Notify(id)
	return a.writeAdminResult(w, r, id)
}

func (a *API) adminResetResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathResultMatch(r)
	if err != nil {
		return err
	}
	if err := a.store.ResetResult(r.Context(), id, &accountFrom(r).ID); err != nil {
		return resultError(err)
	}
	a.hub.Notify(id)
	return a.writeAdminResult(w, r, id)
}
