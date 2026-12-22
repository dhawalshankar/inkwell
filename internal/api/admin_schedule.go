package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/store"
)

// The admin's schedule (/admin/spielplan): a season's regular matches with
// their date, stream, judge and streamer, and a round robin generated from
// the matchdays. Knockout matches are listed too, but edited under Playoffs.

func (a *API) routeAdminSchedule(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/schedule", admin(a.adminSchedule))
	a.mux.Handle("POST /api/admin/schedule", admin(a.mutation(a.adminCreateScheduledMatch)))
	a.mux.Handle("POST /api/admin/schedule/generate", admin(a.mutation(a.adminGenerateSchedule)))
	a.mux.Handle("POST /api/admin/schedule/{id}", admin(a.mutation(a.adminUpdateScheduledMatch)))
	a.mux.Handle("POST /api/admin/schedule/{id}/delete", admin(a.mutation(a.adminDeleteScheduledMatch)))
}

const maxMatchURL = 500

type scheduleTeamJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Division int    `json:"division"`
}

func toScheduleTeam(t store.ScheduleTeam) scheduleTeamJSON {
	return scheduleTeamJSON{t.ID, t.Name, t.Slug, t.Division}
}

type scheduleAccountJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toScheduleAccount(acc *store.ScheduleAccount) *scheduleAccountJSON {
	if acc == nil {
		return nil
	}
	return &scheduleAccountJSON{acc.ID, acc.Name}
}

type scheduleMatchdayJSON struct {
	ID       int64  `json:"id"`
	No       int    `json:"no"`
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	// The teams report their date by then; "" for a calendar laid out by hand.
	ReportBy string `json:"reportBy"`
}

type scheduleMatchJSON struct {
	ID    int64  `json:"id"`
	Stage string `json:"stage"`
	// Null for a regular match, which has a matchday instead.
	StageLabel  *string          `json:"stageLabel"`
	MatchdayID  *int64           `json:"matchdayId"`
	MatchdayNo  *int             `json:"matchdayNo"`
	TeamA       scheduleTeamJSON `json:"teamA"`
	TeamB       scheduleTeamJSON `json:"teamB"`
	ScheduledAt *string          `json:"scheduledAt"`
	// scheduledAt in German local time without a zone, for the form.
	MatchDate *string              `json:"matchDate"`
	Published bool                 `json:"published"`
	HasResult bool                 `json:"hasResult"`
	Official  bool                 `json:"official"`
	IsLive    bool                 `json:"isLive"`
	InReview  bool                 `json:"inReview,omitempty"`
	Featured  bool                 `json:"featured"`
	BlindMode bool                 `json:"blindMode"`
	StreamURL *string              `json:"streamUrl"`
	VodURL    *string              `json:"vodUrl"`
	Judge     *scheduleAccountJSON `json:"judge"`
	Streamer  *scheduleAccountJSON `json:"streamer"`
	Imported  bool                 `json:"imported"`
	// A match with a result (hasResult, official or published), games or decks
	// can't be deleted, nor its teams changed.
	Games int `json:"games"`
	Decks int `json:"decks"`
	// A regular match still without a date after its matchday's reporting
	// deadline: the league sets one (Ligakonzept 2027 §3.1).
	DateOverdue bool `json:"dateOverdue"`
}

func toScheduleMatch(m store.ScheduleMatch) scheduleMatchJSON {
	out := scheduleMatchJSON{
		ID: m.ID, Stage: m.Stage, StageLabel: stageLabel(m.Stage), MatchdayNo: m.MatchdayNo,
		TeamA: toScheduleTeam(m.A), TeamB: toScheduleTeam(m.B), ScheduledAt: m.ScheduledAt, MatchDate: localMatchDate(m.ScheduledAt),
		Published: m.Published, HasResult: m.HasResult, Official: m.Official, IsLive: m.IsLive, InReview: m.InReview, Featured: m.Featured, BlindMode: m.BlindMode,
		StreamURL: m.StreamURL, VodURL: m.VodURL, Judge: toScheduleAccount(m.Judge), Streamer: toScheduleAccount(m.Streamer),
		Imported: m.Imported, Games: m.Games, Decks: m.Decks,
	}
	if m.MatchdayNo != nil {
		out.MatchdayID = &m.MatchdayID
	}
	return out
}

type adminScheduleResponse struct {
	// The season shown: ?season=, else the current one, else the newest.
	// Null only while there is no season at all.
	Season    *store.Season          `json:"season"`
	Seasons   []store.Season         `json:"seasons"`
	Matchdays []scheduleMatchdayJSON `json:"matchdays"`
	// The season's entered teams by division, without qualifier teams.
	Teams   []scheduleTeamJSON  `json:"teams"`
	Matches []scheduleMatchJSON `json:"matches"`
	// The judge accounts and streamer profiles that can be assigned to a match.
	Judges    []scheduleAccountJSON `json:"judges"`
	Streamers []scheduleAccountJSON `json:"streamers"`
}

func (a *API) adminSchedule(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	resp := adminScheduleResponse{Season: season, Seasons: seasons, Matchdays: []scheduleMatchdayJSON{}, Teams: []scheduleTeamJSON{},
		Matches: []scheduleMatchJSON{}, Judges: []scheduleAccountJSON{}, Streamers: []scheduleAccountJSON{}}
	if season != nil {
		mds, err := a.store.MatchdaysAdmin(ctx, season.ID)
		if err != nil {
			return err
		}
		reportBy := map[int64]string{}
		for _, md := range mds {
			resp.Matchdays = append(resp.Matchdays, scheduleMatchdayJSON{md.ID, md.No, md.DateFrom, md.DateTo, md.ReportBy})
			reportBy[md.ID] = md.ReportBy
		}
		today := a.now().In(berlin).Format(time.DateOnly)
		teams, err := a.store.ScheduleTeams(ctx, season.ID)
		if err != nil {
			return err
		}
		for _, t := range teams {
			resp.Teams = append(resp.Teams, toScheduleTeam(t))
		}
		matches, err := a.store.ScheduleMatches(ctx, season.ID)
		if err != nil {
			return err
		}
		for _, m := range matches {
			j := toScheduleMatch(m)
			if by := reportBy[m.MatchdayID]; m.MatchdayNo != nil && by != "" && by < today && m.ScheduledAt == nil && !j.HasResult && !j.Official {
				j.DateOverdue = true
			}
			resp.Matches = append(resp.Matches, j)
		}
	}
	judges, err := a.store.ScheduleAccounts(ctx, "judge")
	if err != nil {
		return err
	}
	for i := range judges {
		resp.Judges = append(resp.Judges, *toScheduleAccount(&judges[i]))
	}
	streamers, err := a.store.StreamerRefs(ctx)
	if err != nil {
		return err
	}
	for _, st := range streamers {
		resp.Streamers = append(resp.Streamers, scheduleAccountJSON{st.ID, st.Name})
	}
	writeJSON(w, resp)
	return nil
}

// scheduledMatchRequest is the body of a create (with season) or an update,
// which replaces every setting. scheduledAt is German local time
// ("2026-09-10T19:30") or RFC 3339; "" or null means no date yet.
type scheduledMatchRequest struct {
	Season      int64   `json:"season"`
	Matchday    *int64  `json:"matchday"`
	TeamA       *int64  `json:"teamA"`
	TeamB       *int64  `json:"teamB"`
	ScheduledAt *string `json:"scheduledAt"`
	StreamURL   *string `json:"streamUrl"`
	VodURL      *string `json:"vodUrl"`
	Featured    bool    `json:"featured"`
	BlindMode   bool    `json:"blindMode"`
	Judge       *int64  `json:"judge"`
	Streamer    *int64  `json:"streamer"`
}

func blankToNil(p *string) *string {
	if p == nil {
		return nil
	}
	if v := strings.TrimSpace(*p); v != "" {
		return &v
	}
	return nil
}

// parseScheduledAt reads a time as the form sends it, in German local time,
// or with an offset, and returns it in UTC as the importer stores it.
func parseScheduledAt(s string) (string, bool) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		if t, err = time.ParseInLocation("2006-01-02T15:04", s, berlin); err != nil {
			return "", false
		}
	}
	return t.UTC().Format(time.RFC3339), true
}

func (req scheduledMatchRequest) settings() (store.MatchSettings, error) {
	switch {
	case req.Matchday == nil:
		return store.MatchSettings{}, BadRequest("Bitte wähl einen Spieltag.").On("matchday")
	case req.TeamA == nil:
		return store.MatchSettings{}, BadRequest("Bitte wähl Team A.").On("teamA")
	case req.TeamB == nil:
		return store.MatchSettings{}, BadRequest("Bitte wähl Team B.").On("teamB")
	}
	m := store.MatchSettings{MatchdayID: *req.Matchday, TeamA: *req.TeamA, TeamB: *req.TeamB, StreamURL: blankToNil(req.StreamURL),
		VodURL: blankToNil(req.VodURL), Featured: req.Featured, BlindMode: req.BlindMode, JudgeID: req.Judge, StreamerID: req.Streamer}
	if at := blankToNil(req.ScheduledAt); at != nil {
		utc, ok := parseScheduledAt(*at)
		if !ok {
			return m, BadRequest("Bitte gib den Termin als Datum und Uhrzeit an.").On("scheduledAt")
		}
		m.ScheduledAt = &utc
	}
	switch {
	case m.StreamURL != nil && !isHTTPS(*m.StreamURL, maxMatchURL):
		return m, BadRequest("Der Stream-Link muss eine https-Adresse sein (höchstens " + strconv.Itoa(maxMatchURL) + " Zeichen).").On("streamUrl")
	case m.VodURL != nil && !isHTTPS(*m.VodURL, maxMatchURL):
		return m, BadRequest("Der VOD-Link muss eine https-Adresse sein (höchstens " + strconv.Itoa(maxMatchURL) + " Zeichen).").On("vodUrl")
	}
	return m, nil
}

func scheduleError(err error) error {
	var se *store.ScheduleError
	if !errors.As(err, &se) {
		return seasonError(err)
	}
	var e *Error
	switch se.Problem {
	case store.ProblemNoMatch:
		return NotFound("Kein solches Spiel.")
	case store.ProblemKnockout:
		e = Conflict("Playoff- und Relegationsspiele bearbeitest du unter Playoffs.")
	case store.ProblemNoMatchday:
		e = BadRequest("Diesen Spieltag gibt es in dieser Saison nicht.")
	case store.ProblemNotEntered:
		e = BadRequest("Dieses Team spielt in dieser Saison nicht mit.")
	case store.ProblemQualifier:
		e = BadRequest("Quali-Teams spielen nur die Quali-Relegation, keine Saisonspiele.")
	case store.ProblemSameTeam:
		e = BadRequest("Ein Team kann nicht gegen sich selbst spielen.")
	case store.ProblemOtherDivision:
		e = BadRequest("Beide Teams müssen in derselben Spielklasse spielen.")
	case store.ProblemOutsideMatchday:
		e = BadRequest("Der Termin liegt nicht im Zeitraum des Spieltags.")
	case store.ProblemPairingTaken:
		e = Conflict("Diese Paarung gibt es an diesem Spieltag schon.")
	case store.ProblemTeamBusy:
		e = Conflict(se.Team + " spielt an diesem Spieltag schon.")
	case store.ProblemHasResult:
		e = Conflict("Für dieses Spiel gibt es schon ein Ergebnis. Es bleibt mit seinen Teams.")
	case store.ProblemLive:
		e = Conflict("Dieses Spiel läuft gerade. Es bleibt mit seinen Teams.")
	case store.ProblemHasRoom:
		e = Conflict("Der Spielraum dieses Spiels wurde schon geöffnet. Es bleibt mit seinen Teams.")
	case store.ProblemHasGames:
		e = Conflict("Für dieses Spiel sind schon Partien eingetragen. Es bleibt mit seinen Teams.")
	case store.ProblemHasDecks:
		e = Conflict("Für dieses Spiel sind schon Decks eingereicht. Es bleibt mit seinen Teams.")
	case store.ProblemNoJudge:
		e = BadRequest("Dieses Konto hat keine Judge-Rolle.")
	case store.ProblemNoStreamer:
		e = BadRequest("Diesen Streamer gibt es nicht.")
	case store.ProblemTooFewTeams:
		e = Conflict("In dieser Spielklasse spielen weniger als zwei Teams.")
	case store.ProblemTeamCount:
		e = Conflict(fmt.Sprintf("Das Saisonformat verlangt %d Teams in dieser Liga, eingetragen sind %d.", se.Need, se.Have))
	case store.ProblemRelegationPending:
		e = Conflict("Die Relegationen vor dieser Saison sind noch nicht entschieden. Der Spielplan wartet auf beide Ergebnisse.")
	case store.ProblemIncompleteRoundRobin:
		e = Conflict("Mit den schon angelegten Spielen ergäbe sich keine vollständige Einfachrunde. Prüf die Vorschau.")
	case store.ProblemTooFewMatchdays:
		e = Conflict(fmt.Sprintf("Der Spielplan braucht %d Spieltage, die Saison hat %d. Leg zuerst die fehlenden Spieltage an.", se.Need, se.Have))
	default:
		return err
	}
	if se.Field != "" {
		return e.On(se.Field)
	}
	return e
}

func (a *API) writeScheduledMatch(w http.ResponseWriter, r *http.Request, id int64) error {
	m, err := a.store.ScheduleMatch(r.Context(), id)
	if err != nil {
		return scheduleError(err)
	}
	writeJSON(w, toScheduleMatch(m))
	return nil
}

func (a *API) adminCreateScheduledMatch(w http.ResponseWriter, r *http.Request) error {
	var req scheduledMatchRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	m, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateScheduledMatch(r.Context(), req.Season, m, &accountFrom(r).ID)
	if err != nil {
		return scheduleError(err)
	}
	return a.writeScheduledMatch(w, r, id)
}

func pathMatch(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Kein solches Spiel.")
	}
	return id, nil
}

func (a *API) adminUpdateScheduledMatch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathMatch(r)
	if err != nil {
		return err
	}
	var req scheduledMatchRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	m, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateScheduledMatch(r.Context(), id, m, &accountFrom(r).ID); err != nil {
		return scheduleError(err)
	}
	a.hub.Notify(id)
	return a.writeScheduledMatch(w, r, id)
}

func (a *API) adminDeleteScheduledMatch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathMatch(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteScheduledMatch(r.Context(), id, &accountFrom(r).ID); err != nil {
		return scheduleError(err)
	}
	a.hub.Notify(id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type plannedMatchJSON struct {
	MatchdayNo int              `json:"matchdayNo"`
	TeamA      scheduleTeamJSON `json:"teamA"`
	TeamB      scheduleTeamJSON `json:"teamB"`
}

type schedulePlanResponse struct {
	// The matches created, or for a dry run to be created.
	Matches []plannedMatchJSON `json:"matches"`
	// Pairings the season has already, on whichever matchday.
	Skipped int `json:"skipped"`
	// Pairings left out because one of the teams already plays on the planned matchday.
	Unplaced []plannedMatchJSON `json:"unplaced"`
	// False for a dry run: nothing was written.
	Applied bool `json:"applied"`
	// For a season format with a fixed round robin (dach2027), else null.
	Check *roundRobinCheckJSON `json:"check"`
}

type roundRobinCheckJSON struct {
	OK                bool  `json:"ok"`
	Teams             int   `json:"teams"`
	Pairs             int   `json:"pairs"`
	WantPairs         int   `json:"wantPairs"`
	Repeats           int   `json:"repeats"`
	PerMatchday       []int `json:"perMatchday"`
	WantPerMatchday   int   `json:"wantPerMatchday"`
	MinAppearances    int   `json:"minAppearances"`
	MaxAppearances    int   `json:"maxAppearances"`
	Elsewhere         int   `json:"elsewhere"`
	RelegationPending bool  `json:"relegationPending"`
}

func toRoundRobinCheck(c *store.RoundRobinCheck) *roundRobinCheckJSON {
	if c == nil {
		return nil
	}
	return &roundRobinCheckJSON{c.OK(), c.Teams, c.Pairs, c.WantPairs, c.Repeats, c.PerMatchday, c.WantPerMatchday,
		c.MinAppearances, c.MaxAppearances, c.Elsewhere, c.RelegationPending}
}

func toPlanned(list []store.PlannedMatch) []plannedMatchJSON {
	out := make([]plannedMatchJSON, len(list))
	for i, m := range list {
		out[i] = plannedMatchJSON{m.MatchdayNo, toScheduleTeam(m.TeamA), toScheduleTeam(m.TeamB)}
	}
	return out
}

func (a *API) adminGenerateSchedule(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season   int64 `json:"season"`
		Division int   `json:"division"`
		DryRun   bool  `json:"dryRun"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Division < 1 {
		return BadRequest("Bitte wähl eine Spielklasse.").On("division")
	}
	plan, err := a.store.GenerateSchedule(r.Context(), req.Season, req.Division, req.DryRun, &accountFrom(r).ID)
	if err != nil {
		return scheduleError(err)
	}
	writeJSON(w, schedulePlanResponse{toPlanned(plan.Matches), plan.Skipped, toPlanned(plan.Unplaced), !req.DryRun, toRoundRobinCheck(plan.Check)})
	return nil
}
