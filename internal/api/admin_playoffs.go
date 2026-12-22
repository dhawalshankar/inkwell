package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The admin's playoffs page (/admin/playoffs): semis from the table, final and
// third place from the semis, and the relegation matches from the season's
// plan. Results are entered on /admin/ergebnisse.

func (a *API) routeAdminPlayoffs(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/playoffs", admin(a.adminPlayoffs))
	a.mux.Handle("POST /api/admin/playoffs/seed", admin(a.mutation(a.adminSeedPlayoffs)))
	a.mux.Handle("POST /api/admin/playoffs/advance", admin(a.mutation(a.adminAdvancePlayoffs)))
	a.mux.Handle("POST /api/admin/playoffs/relegation", admin(a.mutation(a.adminCreateRelegation)))
	a.mux.Handle("POST /api/admin/playoffs/qualifier", admin(a.mutation(a.adminEnterQualifier)))
	a.mux.Handle("POST /api/admin/playoffs/outcome", admin(a.mutation(a.adminApplyOutcome)))
	a.mux.Handle("POST /api/admin/playoffs/{id}", admin(a.mutation(a.adminScheduleKnockout)))
	a.mux.Handle("POST /api/admin/playoffs/{id}/delete", admin(a.mutation(a.adminDeleteKnockout)))
	a.routeAdminChampionship(admin)
}

type playoffTeamJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func playoffTeam(t league.Team) playoffTeamJSON { return playoffTeamJSON{t.Slug, t.Name} }

type playoffSeedJSON struct {
	Rank   int    `json:"rank"`
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Points int    `json:"points"`
}

func playoffSeed(r *league.StandingRow) *playoffSeedJSON {
	if r == nil {
		return nil
	}
	return &playoffSeedJSON{r.Rank, r.Team.Slug, r.Team.Name, r.Points}
}

type adminKnockoutJSON struct {
	ID    int64           `json:"id"`
	Stage string          `json:"stage"`
	TeamA playoffTeamJSON `json:"teamA"`
	TeamB playoffTeamJSON `json:"teamB"`
	// UTC, and the same moment in German time for the form ("2026-01-31T19:30").
	ScheduledAt *string `json:"scheduledAt"`
	LocalDate   *string `json:"localDate"`
	IsLive      bool    `json:"isLive"`
	InReview    bool    `json:"inReview,omitempty"`
	HasResult   bool    `json:"hasResult"`
	Published   bool    `json:"published"`
	ScoreA      *int    `json:"scoreA"`
	ScoreB      *int    `json:"scoreB"`
	Winner      *string `json:"winner"`
	Deciders    int     `json:"deciders"`
	Games       int     `json:"games"`
	Imported    bool    `json:"imported"`
	// As in matchListItem.
	DecidedBy store.DachDecision `json:"decidedBy,omitempty"`
	// Why it can't be deleted: "result" (games, decks or a result) or "next"
	// (a semi with the final or third after it); null if it can.
	Blocked *string `json:"blocked"`
}

func toAdminKnockout(k store.KnockoutAdmin, blocked string) *adminKnockoutJSON {
	m := &adminKnockoutJSON{
		ID: k.ID, Stage: k.Stage, TeamA: playoffTeam(k.TeamA), TeamB: playoffTeam(k.TeamB),
		ScheduledAt: k.ScheduledAt, LocalDate: localMatchDate(k.ScheduledAt),
		IsLive: k.IsLive, InReview: k.InReview, HasResult: k.HasResult, Published: k.Published,
		Deciders: k.Deciders, Games: k.Games, Imported: k.Imported, DecidedBy: k.DecidedBy,
	}
	if k.HasResult {
		m.ScoreA, m.ScoreB = &k.GamesA, &k.GamesB
	}
	if w := k.Winner(); w != "" {
		m.Winner = &w
	}
	if blocked != "" {
		m.Blocked = &blocked
	}
	return m
}

type adminPlayoffDivisionJSON struct {
	Division    int                `json:"division"`
	Complete    bool               `json:"complete"`
	OpenMatches int                `json:"openMatches"`
	Seeds       []playoffSeedJSON  `json:"seeds"`
	Semi1       *adminKnockoutJSON `json:"semi1"`
	Semi2       *adminKnockoutJSON `json:"semi2"`
	Final       *adminKnockoutJSON `json:"final"`
	Third       *adminKnockoutJSON `json:"third"`
	CanSeed     bool               `json:"canSeed"`
	CanAdvance  bool               `json:"canAdvance"`
	// "unpublished" while a semi's result isn't published yet; null otherwise.
	AdvanceBlocked *string `json:"advanceBlocked"`
}

type adminRelegationDiv1JSON struct {
	Upper     *playoffSeedJSON   `json:"upper"`
	Lower     *playoffSeedJSON   `json:"lower"`
	Match     *adminKnockoutJSON `json:"match"`
	CanCreate bool               `json:"canCreate"`
}

type adminRelegationQualifierJSON struct {
	// Division 2's spot, and the teams entered as qualifier teams (one plays).
	Team       *playoffSeedJSON   `json:"team"`
	Qualifiers []playoffTeamJSON  `json:"qualifiers"`
	Match      *adminKnockoutJSON `json:"match"`
	CanCreate  bool               `json:"canCreate"`
	// The winner of the season's finished qualifier tournament, while no
	// qualifier team is entered: one click enters it.
	Winner *qualifierWinnerJSON `json:"winner"`
}

type qualifierWinnerJSON struct {
	Team       playoffTeamJSON `json:"team"`
	Tournament string          `json:"tournament"`
}

type outcomeTeamJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// This season's division; 0 for the qualifier team.
	From int `json:"from"`
}

// Where the teams play next season, once open is empty.
type adminOutcomeJSON struct {
	// What is still missing: "table", "div1", "qualifier", "mismatch".
	Open        []string          `json:"open"`
	Div1        []outcomeTeamJSON `json:"div1"`
	Div2        []outcomeTeamJSON `json:"div2"`
	Out         []outcomeTeamJSON `json:"out"`
	NoQualifier bool              `json:"noQualifier"`
}

func toOutcome(o store.SeasonOutcome) *adminOutcomeJSON {
	list := func(teams []store.OutcomeTeam) []outcomeTeamJSON {
		out := make([]outcomeTeamJSON, len(teams))
		for i, t := range teams {
			out[i] = outcomeTeamJSON{t.Team.Slug, t.Team.Name, t.From}
		}
		return out
	}
	open := o.Open
	if open == nil {
		open = []string{}
	}
	return &adminOutcomeJSON{Open: open, Div1: list(o.Div1), Div2: list(o.Div2), Out: list(o.Out), NoQualifier: o.NoQualifier}
}

type adminRelegationJSON struct {
	// Division 1 and 2 both exist.
	Available   bool                         `json:"available"`
	Complete    bool                         `json:"complete"`
	OpenMatches int                          `json:"openMatches"`
	DirectMoves int                          `json:"directMoves"`
	Div1        adminRelegationDiv1JSON      `json:"div1"`
	Qualifier   adminRelegationQualifierJSON `json:"qualifier"`
	// Null without Division 1 and 2.
	Outcome *adminOutcomeJSON `json:"outcome"`
}

type adminPlayoffsResponse struct {
	Season     *store.Season              `json:"season"`
	Seasons    []store.Season             `json:"seasons"`
	Divisions  []adminPlayoffDivisionJSON `json:"divisions"`
	Relegation adminRelegationJSON        `json:"relegation"`
	// A dach2027 season's championship, instead of divisions and relegation;
	// null for legacy seasons.
	Championship *adminChampionshipJSON `json:"championship"`
}

func toAdminPlayoffs(ps store.PostseasonAdmin) ([]adminPlayoffDivisionJSON, adminRelegationJSON) {
	divs := []adminPlayoffDivisionJSON{}
	for _, d := range ps.Divisions {
		out := adminPlayoffDivisionJSON{Division: d.Division, Complete: d.Complete(), OpenMatches: d.Open, Seeds: []playoffSeedJSON{}}
		for i := range d.Seeds {
			out.Seeds = append(out.Seeds, *playoffSeed(&d.Seeds[i]))
		}
		match := func(stage string) *adminKnockoutJSON {
			k, ok := d.Matches[stage]
			if !ok {
				return nil
			}
			return toAdminKnockout(k, d.Blocked[stage])
		}
		out.Semi1, out.Semi2, out.Final, out.Third = match("semi1"), match("semi2"), match("final"), match("third")
		out.CanSeed = len(d.Seeds) == league.PlayoffTeams && (out.Semi1 == nil || out.Semi2 == nil)
		semi1, semi2 := d.Matches["semi1"], d.Matches["semi2"]
		open := out.Final == nil || out.Third == nil
		if open && out.Semi1 != nil && out.Semi2 != nil && (!semi1.Final() || !semi2.Final()) {
			unpublished := "unpublished"
			out.AdvanceBlocked = &unpublished
		}
		out.CanAdvance = open && out.AdvanceBlocked == nil && out.Semi1 != nil && out.Semi2 != nil &&
			out.Semi1.Winner != nil && out.Semi2.Winner != nil
		divs = append(divs, out)
	}
	r := ps.Relegation
	rel := adminRelegationJSON{Available: r.Available, Complete: r.Complete(), OpenMatches: r.Open, DirectMoves: r.Plan.DirectMoves}
	rel.Div1 = adminRelegationDiv1JSON{Upper: playoffSeed(r.Plan.RelegationUpper), Lower: playoffSeed(r.Plan.RelegationLower)}
	rel.Qualifier = adminRelegationQualifierJSON{Team: playoffSeed(r.Plan.QualifierRelegation), Qualifiers: []playoffTeamJSON{}}
	for _, t := range r.Qualifiers {
		rel.Qualifier.Qualifiers = append(rel.Qualifier.Qualifiers, playoffTeam(t))
	}
	if r.Div1 != nil {
		rel.Div1.Match = toAdminKnockout(*r.Div1, r.Blocked[r.Div1.Stage])
	}
	if r.Qualifier != nil {
		rel.Qualifier.Match = toAdminKnockout(*r.Qualifier, r.Blocked[r.Qualifier.Stage])
	}
	rel.Div1.CanCreate = r.Available && rel.Div1.Match == nil && rel.Div1.Upper != nil && rel.Div1.Lower != nil
	rel.Qualifier.CanCreate = r.Available && rel.Qualifier.Match == nil && rel.Qualifier.Team != nil && len(r.Qualifiers) == 1
	return divs, rel
}

func (a *API) writeAdminPlayoffs(w http.ResponseWriter, r *http.Request, season *store.Season, seasons []store.Season) error {
	resp := adminPlayoffsResponse{Season: season, Seasons: seasons, Divisions: []adminPlayoffDivisionJSON{}}
	resp.Relegation.Qualifier.Qualifiers = []playoffTeamJSON{}
	if season != nil {
		if dach, err := a.championshipResponse(r.Context(), &resp, season.ID); err != nil {
			return err
		} else if dach {
			writeJSON(w, resp)
			return nil
		}
		ps, err := a.store.PostseasonAdmin(r.Context(), *season)
		if err != nil {
			return err
		}
		resp.Divisions, resp.Relegation = toAdminPlayoffs(ps)
		if resp.Relegation.Available {
			o, err := a.store.SeasonOutcome(r.Context(), *season)
			if err != nil {
				return err
			}
			resp.Relegation.Outcome = toOutcome(o)
		}
		if len(ps.Relegation.Qualifiers) == 0 {
			w, err := a.store.QualifierWinner(r.Context(), season.ID)
			if err != nil {
				return err
			}
			if w != nil {
				resp.Relegation.Qualifier.Winner = &qualifierWinnerJSON{playoffTeam(w.Team), w.Tournament}
			}
		}
	}
	writeJSON(w, resp)
	return nil
}

func (a *API) adminPlayoffs(w http.ResponseWriter, r *http.Request) error {
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	return a.writeAdminPlayoffs(w, r, season, seasons)
}

func playoffsError(err error) error {
	if e := championshipError(err); e != nil {
		return e
	}
	switch {
	case errors.Is(err, store.ErrEntryManagerConflict):
		return entryManagerConflict(err)
	case errors.Is(err, store.ErrNoPlayoffs):
		return BadRequest("Diese Division spielt in dieser Saison keine Playoffs.")
	case errors.Is(err, store.ErrTooFewTeams):
		return Conflict("Dafür hat die Tabelle zu wenige Teams.")
	case errors.Is(err, store.ErrStagesTaken):
		return Conflict("Diese Spiele gibt es schon. Lösche sie, um sie neu zu setzen.")
	case errors.Is(err, store.ErrSemisOpen):
		return Conflict("Beide Halbfinals brauchen ein veröffentlichtes Ergebnis.")
	case errors.Is(err, store.ErrSemiLevel):
		return Conflict("Ein Halbfinale steht unentschieden. Trag den Entscheidungstisch ein, bis es einen Sieger gibt.")
	case errors.Is(err, store.ErrNoRelegation):
		return Conflict("In dieser Saison gibt es keine Relegation zwischen Division 1 und 2.")
	case errors.Is(err, store.ErrRelegationByTransition):
		return Conflict("Die Relegationsduelle dieser Saison entstehen aus dem Saisonübergang. Leg sie unter Saisonübergang an.")
	case errors.Is(err, store.ErrNoQualifier):
		return Conflict("Es ist noch kein Quali-Team eingetragen. Trag es unter Teams in dieser Saison ein.")
	case errors.Is(err, store.ErrManyQualifiers):
		return Conflict("In dieser Saison sind mehrere Quali-Teams eingetragen. Es darf nur eins sein.")
	case errors.Is(err, store.ErrNoKnockout):
		return NotFound("Kein solches Playoff- oder Relegationsspiel.")
	case errors.Is(err, store.ErrKnockoutPlayed):
		return Conflict("Dieses Spiel hat schon Spiele, Decks oder ein Ergebnis. Es bleibt.")
	case errors.Is(err, store.ErrQualifierEntered):
		return Conflict("Für diese Saison ist schon ein Quali-Team eingetragen.")
	case errors.Is(err, store.ErrNoQualifierWinner):
		return Conflict("Für diese Saison gibt es kein beendetes Quali-Turnier.")
	case errors.Is(err, store.ErrQualifierInLeague):
		return Conflict("Der Sieger des Quali-Turniers spielt in dieser Saison schon in der Liga.")
	case errors.Is(err, store.ErrSeasonTeamsPublished):
		return Conflict(seasonTeamsPublishedMessage)
	case errors.Is(err, store.ErrOutcomeOpen):
		return Conflict("Auf- und Abstieg stehen noch nicht fest: Tabelle und Relegation brauchen alle ihr veröffentlichtes Ergebnis.")
	case errors.Is(err, store.ErrOutcomeSeason):
		return BadRequest("Wähle die Saison, in der die Teams als Nächstes spielen.").On("to")
	case errors.Is(err, store.ErrNoSeason):
		return NotFound("Keine solche Saison.").On("to")
	case errors.Is(err, store.ErrKnockoutHasNextOne):
		return Conflict("Nach diesem Halbfinale sind Finale oder Spiel um Platz 3 schon angesetzt. Lösche erst die.")
	}
	return err
}

// postseasonSeason is the season a write is for, with every season for the
// response.
func (a *API) postseasonSeason(r *http.Request, id int64) (*store.Season, []store.Season, error) {
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return nil, nil, err
	}
	for i := range seasons {
		if seasons[i].ID == id {
			return &seasons[i], seasons, nil
		}
	}
	return nil, nil, NotFound("Keine solche Saison.")
}

type playoffsRequest struct {
	Season   int64 `json:"season"`
	Division int   `json:"division"`
}

type playoffsStep func(s *store.Store, ctx context.Context, se store.Season, division int, by *int64) error

func (a *API) playoffsStep(w http.ResponseWriter, r *http.Request, step playoffsStep) error {
	var req playoffsRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	season, seasons, err := a.postseasonSeason(r, req.Season)
	if err != nil {
		return err
	}
	if err := step(a.store, r.Context(), *season, req.Division, &accountFrom(r).ID); err != nil {
		return playoffsError(err)
	}
	return a.writeAdminPlayoffs(w, r, season, seasons)
}

func (a *API) adminSeedPlayoffs(w http.ResponseWriter, r *http.Request) error {
	return a.playoffsStep(w, r, (*store.Store).SeedPlayoffs)
}

func (a *API) adminAdvancePlayoffs(w http.ResponseWriter, r *http.Request) error {
	return a.playoffsStep(w, r, (*store.Store).AdvancePlayoffs)
}

func (a *API) adminCreateRelegation(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season int64  `json:"season"`
		Kind   string `json:"kind"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Kind != store.RelegationDiv1 && req.Kind != store.RelegationQualifier {
		return BadRequest("Unbekannte Relegation.")
	}
	season, seasons, err := a.postseasonSeason(r, req.Season)
	if err != nil {
		return err
	}
	if err := a.store.CreateRelegation(r.Context(), *season, req.Kind, &accountFrom(r).ID); err != nil {
		return playoffsError(err)
	}
	return a.writeAdminPlayoffs(w, r, season, seasons)
}

func pathKnockout(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Kein solches Playoff- oder Relegationsspiel.")
	}
	return id, nil
}

// parseKnockoutDate reads a German local date and time ("2026-01-31T19:30") as
// the UTC moment the database keeps; empty is no date.
func parseKnockoutDate(v *string) (*string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(*v), berlin)
	if err != nil {
		return nil, BadRequest("Bitte gib Datum und Uhrzeit an.").On("scheduledAt")
	}
	s := t.UTC().Format(time.RFC3339)
	return &s, nil
}

func (a *API) adminScheduleKnockout(w http.ResponseWriter, r *http.Request) error {
	id, err := pathKnockout(r)
	if err != nil {
		return err
	}
	var req struct {
		ScheduledAt *string `json:"scheduledAt"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	at, err := parseKnockoutDate(req.ScheduledAt)
	if err != nil {
		return err
	}
	if err := a.store.ScheduleKnockout(r.Context(), id, at, &accountFrom(r).ID); err != nil {
		return playoffsError(err)
	}
	a.hub.Notify(id)
	k, blocked, err := a.store.KnockoutAdmin(r.Context(), id)
	if err != nil {
		return playoffsError(err)
	}
	writeJSON(w, toAdminKnockout(k, blocked))
	return nil
}

func (a *API) adminDeleteKnockout(w http.ResponseWriter, r *http.Request) error {
	id, err := pathKnockout(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteKnockout(r.Context(), id, &accountFrom(r).ID); err != nil {
		return playoffsError(err)
	}
	a.hub.Notify(id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) adminEnterQualifier(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season int64 `json:"season"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	season, seasons, err := a.postseasonSeason(r, req.Season)
	if err != nil {
		return err
	}
	if err := a.store.EnterQualifierWinner(r.Context(), *season, &accountFrom(r).ID); err != nil {
		return playoffsError(err)
	}
	return a.writeAdminPlayoffs(w, r, season, seasons)
}

type outcomeAppliedJSON struct {
	Entered   int      `json:"entered"`
	Moved     int      `json:"moved"`
	Kept      int      `json:"kept"`
	Conflicts []string `json:"conflicts"`
}

// adminApplyOutcome enters the season's outcome in the season "to".
func (a *API) adminApplyOutcome(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season int64 `json:"season"`
		To     int64 `json:"to"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	season, _, err := a.postseasonSeason(r, req.Season)
	if err != nil {
		return err
	}
	applied, err := a.store.ApplyOutcome(r.Context(), *season, req.To, &accountFrom(r).ID)
	if err != nil {
		return playoffsError(err)
	}
	if applied.Conflicts == nil {
		applied.Conflicts = []string{}
	}
	writeJSON(w, outcomeAppliedJSON(applied))
	return nil
}
