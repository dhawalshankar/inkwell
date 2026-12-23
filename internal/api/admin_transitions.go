package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The admin's season transition page (/admin/uebergang): freeze the source
// season's tables, enter the qualifier's official ranking, record both
// relegation ties and publish next season's divisions once.

func (a *API) routeAdminTransitions(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/transition", admin(a.adminTransition))
	a.mux.Handle("POST /api/admin/transition", admin(a.mutation(a.adminCreateTransition)))
	a.mux.Handle("POST /api/admin/transition/{id}/qualifier", admin(a.mutation(a.adminTransitionQualifier)))
	a.mux.Handle("POST /api/admin/transition/{id}/qualifier/reopen", admin(a.mutation(a.adminTransitionReopen)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}", admin(a.mutation(a.adminTransitionTie)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}/clear", admin(a.mutation(a.adminTransitionClearTie)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}/sync", admin(a.mutation(a.adminTransitionSyncTie)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}/ruling", admin(a.mutation(a.adminTransitionRuleTie)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}/fixture", admin(a.mutation(a.adminTransitionFixture)))
	a.mux.Handle("POST /api/admin/transition/{id}/ties/{tie}/fixture/delete", admin(a.mutation(a.adminDeleteTransitionFixture)))
	a.mux.Handle("POST /api/admin/transition/{id}/discard", admin(a.mutation(a.adminDiscardTransition)))
	a.mux.Handle("POST /api/admin/transition/{id}/publish", admin(a.mutation(a.adminPublishTransition)))
}

type transitionSeasonJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Format  string `json:"format,omitempty"`
}

type transitionRowJSON struct {
	Rank       int    `json:"rank"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Played     int    `json:"played"`
	Points     int    `json:"points"`
	GameWins   int    `json:"gameWins"`
	GameLosses int    `json:"gameLosses"`
}

type transitionPlacementJSON struct {
	Level    league.Level `json:"level"`
	Position int          `json:"position"`
	Slug     string       `json:"slug"`
	Name     string       `json:"name"`
}

type transitionTieJSON struct {
	ID     string                   `json:"id"`
	Upper  transitionPlacementJSON  `json:"upper"`
	Lower  transitionPlacementJSON  `json:"lower"`
	Result *transitionTieResultJSON `json:"result"`
	// The match that plays the tie; null for a tie entered by hand.
	Match *transitionTieMatchJSON `json:"match"`
	// The tie can still get its dach2027 duel in the target season.
	CanCreateFixture bool `json:"canCreateFixture"`
}

type transitionTieMatchJSON struct {
	ID       int64  `json:"id,omitempty"`
	Format   string `json:"format,omitempty"`
	Revision int    `json:"revision,omitempty"`
	// open, ruling, ambiguous, teams or decided.
	State string `json:"state"`
	// The recorded tie no longer agrees with the match.
	Stale bool `json:"stale"`
}

type transitionTieResultJSON struct {
	league.TieScore
	Winner     string  `json:"winner"`
	Ruling     *string `json:"ruling"`
	RecordedAt string  `json:"recordedAt"`
}

type transitionPreviewJSON struct {
	Division1 []transitionPlacementJSON `json:"division1"`
	Division2 []transitionPlacementJSON `json:"division2"`
	Out       []transitionPlacementJSON `json:"out"`
	Ties      []transitionTieJSON       `json:"ties"`
}

type transitionResultJSON struct {
	Division1 []playoffTeamJSON `json:"division1"`
	Division2 []playoffTeamJSON `json:"division2"`
	Out       []playoffTeamJSON `json:"out"`
}

type adminTransitionJSON struct {
	ID        int64                  `json:"id"`
	Kind      league.TransitionKind  `json:"kind"`
	From      transitionSeasonJSON   `json:"from"`
	To        transitionSeasonJSON   `json:"to"`
	FrozenAt  string                 `json:"frozenAt"`
	Division1 []transitionRowJSON    `json:"division1"`
	Division2 []transitionRowJSON    `json:"division2"`
	Qualifier []playoffTeamJSON      `json:"qualifier"`
	Needed    int                    `json:"needed"`
	FinalAt   *string                `json:"finalizedAt"`
	Preview   *transitionPreviewJSON `json:"preview"`
	Result    *transitionResultJSON  `json:"result"`
	Conflicts []string               `json:"conflicts"`
	Blockers  []string               `json:"blockers"`
	Published *string                `json:"publishedAt"`
	Stale     *transitionStaleJSON   `json:"stale"`
	// The target season's relegation duels, those of an earlier freeze with
	// other ties included.
	Fixtures []transitionFixtureJSON `json:"fixtures"`
}

type transitionFixtureJSON struct {
	Tie     string          `json:"tie"`
	MatchID int64           `json:"matchId"`
	TeamA   playoffTeamJSON `json:"teamA"`
	TeamB   playoffTeamJSON `json:"teamB"`
	// Decks, room events, games or a result exist: the duel stays.
	Started bool `json:"started"`
	// The duel pairs the tie's teams as currently frozen; false also while
	// the ties aren't known yet.
	PairsTie bool `json:"pairsTie"`
}

type transitionStaleJSON struct {
	Reason string   `json:"reason"`
	Teams  []string `json:"teams"`
}

func toAdminTransition(t store.TransitionAdmin) *adminTransitionJSON {
	rows := func(rs []league.StandingRow) []transitionRowJSON {
		out := make([]transitionRowJSON, len(rs))
		for i, r := range rs {
			out[i] = transitionRowJSON{r.Rank, r.Team.Slug, r.Team.Name, r.Played, r.Points, r.GameWins, r.GameLosses}
		}
		return out
	}
	season := func(se store.Season) transitionSeasonJSON {
		format := "legacy"
		if se.DACH {
			format = string(league.FormatDACH2027)
		}
		return transitionSeasonJSON{se.ID, se.Name, se.Current, format}
	}
	team := func(slug string) playoffTeamJSON { return playoffTeamJSON{slug, t.Team(slug).Name} }
	teams := func(slugs []string) []playoffTeamJSON {
		out := make([]playoffTeamJSON, len(slugs))
		for i, s := range slugs {
			out[i] = team(s)
		}
		return out
	}
	place := func(p league.Placement) transitionPlacementJSON {
		return transitionPlacementJSON{p.Level, p.Position, p.Team, t.Team(p.Team).Name}
	}
	places := func(ps []league.Placement) []transitionPlacementJSON {
		out := make([]transitionPlacementJSON, len(ps))
		for i, p := range ps {
			out[i] = place(p)
		}
		return out
	}
	j := &adminTransitionJSON{
		ID: t.ID, Kind: t.Kind, FrozenAt: t.FrozenAt,
		From: season(t.From), To: season(t.To),
		Division1: rows(t.Division1), Division2: rows(t.Division2),
		Qualifier: []playoffTeamJSON{}, Needed: t.Needed, FinalAt: t.FinalAt,
		Conflicts: t.Conflicts, Blockers: t.Blockers, Published: t.Published,
	}
	for _, q := range t.Qualifier {
		j.Qualifier = append(j.Qualifier, playoffTeamJSON{q.Slug, q.Name})
	}
	if st := t.Stale; st != nil {
		j.Stale = &transitionStaleJSON{Reason: st.Reason, Teams: st.Teams}
	}
	if j.Conflicts == nil {
		j.Conflicts = []string{}
	}
	if j.Blockers == nil {
		j.Blockers = []string{}
	}
	if p := t.Preview; p != nil {
		j.Preview = &transitionPreviewJSON{Division1: places(p.Division1), Division2: places(p.Division2), Out: places(p.Out), Ties: []transitionTieJSON{}}
		for _, tie := range t.Ties {
			tj := transitionTieJSON{ID: tie.ID, Upper: place(tie.Upper), Lower: place(tie.Lower)}
			if tie.Recorded {
				r := &transitionTieResultJSON{TieScore: tie.Score, Winner: tie.Winner, RecordedAt: tie.RecordedAt}
				if tie.Ruling != "" {
					r.Ruling = &tie.Ruling
				}
				tj.Result = r
			}
			j.Preview.Ties = append(j.Preview.Ties, tj)
		}
	}
	if r := t.Result; r != nil {
		j.Result = &transitionResultJSON{teams(r.Division1), teams(r.Division2), teams(r.Out)}
	}
	return j
}

type adminTransitionResponse struct {
	Seasons    []transitionSeasonJSON `json:"seasons"`
	Season     *int64                 `json:"season"`
	Transition *adminTransitionJSON   `json:"transition"`
	// Teams the qualifier ranking can name: every team outside the season's divisions.
	Candidates []playoffTeamJSON `json:"candidates"`
}

// adminTransition is the transition out of ?season=, by default the current
// season.
func (a *API) adminTransition(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	resp := adminTransitionResponse{Seasons: []transitionSeasonJSON{}, Candidates: []playoffTeamJSON{}}
	for _, se := range seasons {
		f, err := a.store.SeasonCompetitionFormat(ctx, se.ID)
		if err != nil {
			return err
		}
		format := string(f)
		if f == league.FormatLegacy {
			format = "legacy"
		}
		resp.Seasons = append(resp.Seasons, transitionSeasonJSON{se.ID, se.Name, se.Current, format})
		if se.Current && resp.Season == nil {
			resp.Season = &se.ID
		}
	}
	if v := r.URL.Query().Get("season"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return BadRequest("Ungültige Saison.").On("season")
		}
		resp.Season = &id
	}
	if resp.Season == nil {
		writeJSON(w, resp)
		return nil
	}
	t, err := a.store.TransitionFrom(ctx, *resp.Season)
	if err != nil {
		return err
	}
	if t != nil {
		if resp.Transition, err = a.transitionJSON(ctx, *t); err != nil {
			return err
		}
	}
	candidates, err := a.store.TransitionCandidates(ctx, *resp.Season)
	if err != nil {
		return err
	}
	for _, c := range candidates {
		resp.Candidates = append(resp.Candidates, playoffTeamJSON{c.Slug, c.Name})
	}
	writeJSON(w, resp)
	return nil
}

// blockTieStale is a blocker only the API adds: a recorded tie no longer
// agrees with its match, which PublishTransition refuses.
const blockTieStale = "tie_stale"

// transitionJSON is toAdminTransition with the matches that play its ties.
func (a *API) transitionJSON(ctx context.Context, t store.TransitionAdmin) (*adminTransitionJSON, error) {
	j := toAdminTransition(t)
	fixtures, err := a.store.TransitionFixtures(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	j.Fixtures = []transitionFixtureJSON{}
	for _, f := range fixtures {
		j.Fixtures = append(j.Fixtures, transitionFixtureJSON{
			Tie: f.TieID, MatchID: f.MatchID, Started: f.Started, PairsTie: f.PairsTie,
			TeamA: playoffTeamJSON{f.TeamA.Slug, f.TeamA.Name}, TeamB: playoffTeamJSON{f.TeamB.Slug, f.TeamB.Name},
		})
	}
	if j.Preview == nil {
		return j, nil
	}
	links, err := a.store.TransitionTieMatches(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		m := &transitionTieMatchJSON{ID: l.MatchID, Revision: l.Revision, Stale: l.Stale, State: "decided"}
		if l.MatchID != 0 {
			m.Format = string(l.Format)
			if l.Format == league.FormatLegacy {
				m.Format = "legacy"
			}
		}
		switch {
		case errors.Is(l.Waiting, store.ErrTieMatchInvalid):
			m.State = "invalid"
		case errors.Is(l.Waiting, store.ErrTieMatchOpen):
			m.State = "open"
		case errors.Is(l.Waiting, store.ErrTieMatchRuling):
			m.State = "ruling"
		case errors.Is(l.Waiting, store.ErrTieMatchAmbiguous):
			m.State = "ambiguous"
		case errors.Is(l.Waiting, store.ErrTieMatchTeams):
			m.State = "teams"
		}
		for i := range j.Preview.Ties {
			if j.Preview.Ties[i].ID == l.TieID {
				j.Preview.Ties[i].Match = m
			}
		}
		if l.Stale && j.Published == nil && !slices.Contains(j.Blockers, blockTieStale) {
			j.Blockers = append(j.Blockers, blockTieStale)
		}
	}
	to, err := a.store.SeasonCompetitionFormat(ctx, t.To.ID)
	if err != nil {
		return nil, err
	}
	for i := range j.Preview.Ties {
		tie := &j.Preview.Ties[i]
		tie.CanCreateFixture = to == league.FormatDACH2027 && j.Published == nil && t.Stale == nil &&
			tie.Match == nil && tie.Result == nil
	}
	return j, nil
}

func transitionError(err error) error {
	switch {
	case errors.Is(err, store.ErrTieMatchStale):
		return Conflict("Das Ergebnis eines Relegationsspiels hat sich geändert, seit die Relegation eingetragen wurde. Übernimm das aktuelle Ergebnis des Spiels.")
	case errors.Is(err, store.ErrTieMatchOpen):
		return Conflict("Das Relegationsspiel hat noch kein gültiges veröffentlichtes Ergebnis. Erst danach lässt sich die Relegation eintragen.")
	case errors.Is(err, store.ErrTieMatchRuling):
		return Conflict("Das Relegationsspiel endete mit Gleichstand bei Tischen und Spielen und wartet auf die Entscheidung der Ligaleitung. Trag sie zuerst für das Spiel ein.").On("ruling")
	case errors.Is(err, store.ErrTieMatchInvalid):
		return Conflict("Das Spielergebnis ist widersprüchlich. Prüfe das Relegationsspiel.")
	case errors.Is(err, store.ErrTieMatchMismatch):
		return Conflict("Das eingetragene Ergebnis weicht vom veröffentlichten Ergebnis des Relegationsspiels ab. Übernimm das Ergebnis des Spiels.")
	case errors.Is(err, store.ErrTieMatchAmbiguous):
		return Conflict("Für diese Relegation ist mehr als ein Spiel angesetzt. Lösch die überzähligen Spiele.")
	case errors.Is(err, store.ErrTieFixturePlayedTeams):
		return Conflict("Das Relegationsduell der Zielsaison wurde schon gespielt oder vorbereitet, paart aber andere Teams als die jetzt eingefrorene Relegation. Gespielte Duelle werden weder gelöscht noch umgeschrieben. Prüfe Tabelle und Quali-Platzierung der Quellsaison und friere den Übergang so ein, dass die Relegation wieder die Teams des Duells paart, oder lass die Ligaleitung entscheiden, wie mit dem Duell zu verfahren ist.")
	case errors.Is(err, store.ErrTieFixtureStray):
		return Conflict("Das Relegationsduell der Zielsaison stammt aus einem früheren Einfrieren und paart andere Teams. Es wurde noch nicht gespielt: Lösch es unter „Relegationsduelle der Zielsaison“ und leg es neu an.")
	case errors.Is(err, store.ErrTieFixtureStarted):
		return Conflict("Dieses Relegationsduell hat schon Decks, Raumereignisse oder ein Ergebnis und bleibt deshalb bestehen. Gespielte Duelle werden nicht gelöscht; wende dich an die Ligaleitung.")
	case errors.Is(err, store.ErrNoTransitionFixture):
		return NotFound("Für diese Relegation gibt es kein Relegationsduell in der Zielsaison.")
	case errors.Is(err, store.ErrTieMatchTeams):
		return Conflict("Ein Relegationsspiel ist mit anderen Teams angesetzt als die Relegation. Korrigiere die Ansetzung.")
	case errors.Is(err, store.ErrNoTieMatch):
		return Conflict("Diese Relegation wird nicht als Spiel im Format 2027 gespielt. Trag ihr Ergebnis von Hand ein.")
	case errors.Is(err, store.ErrDachRulingNotTied):
		return Conflict("Eine Entscheidung der Ligaleitung gibt es nur, wenn das Relegationsspiel bei Tischen und Spielen gleich steht.")
	case errors.Is(err, store.ErrDachRulingRecorded):
		return Conflict("Für dieses Spiel ist schon eine andere Entscheidung eingetragen. Ändern lässt sie sich nur mit einer Ergebniskorrektur.")
	case errors.Is(err, store.ErrDachStaleRevision):
		return Conflict("Dieser Ergebnisstand ist nicht mehr der aktuelle. Lade die Seite neu.").On("revision")
	case errors.Is(err, store.ErrInvalidDachResult):
		return BadRequest("Die Entscheidung braucht einen Sieger aus der Relegation und eine Begründung.").On("note")
	case errors.Is(err, store.ErrNotAdmin):
		return Forbidden("Nur die Ligaleitung trägt eine Entscheidung ein.")
	case errors.Is(err, store.ErrEntryManagerConflict):
		return entryManagerConflict(err)
	case errors.Is(err, store.ErrTieFixtureExists):
		return Conflict("Für diese Relegation ist schon ein Spiel angesetzt.")
	case errors.Is(err, store.ErrTieFixtureRecorded):
		return Conflict("Diese Relegation hat schon ein Ergebnis. Lösche es, bevor du ein Relegationsduell anlegst.")
	case errors.Is(err, store.ErrTieFixtureFormat):
		return Conflict("Relegationsduelle entstehen nur für eine Zielsaison im Format DACH 2027.")
	case errors.Is(err, store.ErrQualifierFixture):
		return Conflict("Das Duell der Quali-Relegation ist schon angesetzt. Lösche es erst, bevor du die Quali-Platzierung wieder öffnest.")
	case errors.Is(err, store.ErrNoTransition):
		return NotFound("Kein solcher Saisonübergang.")
	case errors.Is(err, store.ErrNoSeason):
		return NotFound("Keine solche Saison.")
	case errors.Is(err, store.ErrTransitionSeasons):
		return BadRequest("Wähle zwei verschiedene Saisons.").On("to")
	case errors.Is(err, league.ErrNoTransition):
		return BadRequest("Zwischen diesen Saisonformaten gibt es keinen Übergang. Die Zielsaison braucht das Format DACH 2027.").On("to")
	case errors.Is(err, store.ErrSourceUnsupported):
		return Conflict("Tabellen dieses Formats lassen sich noch nicht einfrieren.")
	case errors.Is(err, store.ErrTransitionExists):
		return Conflict("Aus oder in eine dieser Saisons gibt es schon einen Übergang.")
	case errors.Is(err, store.ErrSourceIncomplete):
		return Conflict("Die reguläre Saison ist noch nicht abgeschlossen: Alle Spiele brauchen ein veröffentlichtes Ergebnis.")
	case errors.Is(err, store.ErrSourceHeld):
		return Conflict("Ein Duell der regulären Saison wartet auf eine Entscheidung der Liga, wie es zählt. Erst danach lässt sich die Tabelle einfrieren.")
	case errors.Is(err, store.ErrExpansionDone):
		return Conflict("Die Erweiterung auf 12 Teams gibt es nur einmal, vor jedem anderen Saisonübergang.").On("to")
	case errors.Is(err, league.ErrAmbiguousPosition), errors.Is(err, store.ErrTransitionAmbiguous):
		return Conflict("Die Tabelle entscheidet einen Platz an einer Grenze nicht. Das muss die Liga erst festlegen.")
	case errors.Is(err, league.ErrInvalidTransition):
		return Conflict("Die Ligen haben nicht die Größe, die der Übergang braucht.")
	case errors.Is(err, store.ErrTransitionPublished):
		return Conflict("Dieser Übergang ist schon veröffentlicht und bleibt, wie er ist.")
	case errors.Is(err, store.ErrQualifierFinalized):
		return Conflict("Die Quali-Platzierung ist festgeschrieben. Öffne sie erst wieder.")
	case errors.Is(err, store.ErrQualifierNotFinal):
		return Conflict("Die Quali-Platzierung ist noch nicht festgeschrieben.")
	case errors.Is(err, store.ErrQualifierShort):
		return BadRequest("Für den Übergang braucht die Quali-Platzierung mehr Plätze.").On("teams")
	case errors.Is(err, store.ErrQualifierTeamTwice):
		return BadRequest("Ein Team steht doppelt in der Platzierung oder spielt schon in Liga 1 oder 2.").On("teams")
	case errors.Is(err, store.ErrUnknownTeam):
		return BadRequest("Ein Team der Platzierung gibt es nicht.").On("teams")
	case errors.Is(err, store.ErrUnknownTie):
		return NotFound("Keine solche Relegation.")
	case errors.Is(err, store.ErrTieRecorded):
		return Conflict("Die Quali-Relegation hat schon ein Ergebnis. Lösche es erst.")
	case errors.Is(err, store.ErrTiesOpen):
		return Conflict("Beide Relegationen brauchen ein Ergebnis.")
	case errors.Is(err, store.ErrTransitionStale):
		return Conflict("Die Tabelle der regulären Saison hat sich seit dem Einfrieren geändert, etwa durch eine Korrektur oder einen Punktabzug. Verwirf den Übergang und friere die Tabelle neu ein.")
	case errors.Is(err, store.ErrTransitionConflicts):
		return Conflict("Die Zielsaison hat Einträge, die dem Übergang widersprechen. Bereinige sie unter Teams.")
	case errors.Is(err, league.ErrTieLevel):
		return Conflict("Gleichstand bei Tischen und Spielen: Trag die Entscheidung der Ligaleitung mit Begründung ein.").On("ruling")
	case errors.Is(err, league.ErrTieDecided):
		return BadRequest("Das Ergebnis entscheidet die Relegation. Eine Entscheidung der Ligaleitung gibt es nur bei Gleichstand.").On("ruling")
	case errors.Is(err, league.ErrInvalidTie):
		return BadRequest("Dieses Ergebnis ist mit vier Bo3-Tischen nicht möglich, oder die Entscheidung ist unvollständig.")
	}
	return err
}

func transitionID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Kein solcher Saisonübergang.")
	}
	return id, nil
}

func (a *API) writeTransition(w http.ResponseWriter, r *http.Request, id int64) error {
	t, err := a.store.Transition(r.Context(), id)
	if err != nil {
		return transitionError(err)
	}
	j, err := a.transitionJSON(r.Context(), t)
	if err != nil {
		return err
	}
	writeJSON(w, j)
	return nil
}

func (a *API) adminCreateTransition(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		From int64 `json:"from"`
		To   int64 `json:"to"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	id, err := a.store.CreateTransition(r.Context(), req.From, req.To, &accountFrom(r).ID)
	if err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionQualifier(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	var req struct {
		Teams    []string `json:"teams"`
		Finalize bool     `json:"finalize"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetTransitionQualifier(r.Context(), id, req.Teams, req.Finalize, &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionReopen(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if err := a.store.ReopenTransitionQualifier(r.Context(), id, &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionTie(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	var req struct {
		league.TieScore
		Ruling *league.TieRuling `json:"ruling"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.RecordTransitionTie(r.Context(), id, r.PathValue("tie"), req.TieScore, req.Ruling, &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionClearTie(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if err := a.store.ClearTransitionTie(r.Context(), id, r.PathValue("tie"), &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionSyncTie(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if err := a.store.SyncTransitionTie(r.Context(), id, r.PathValue("tie"), &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionRuleTie(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	var req struct {
		Revision int    `json:"revision"`
		Winner   string `json:"winner"`
		Note     string `json:"note"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.RuleTransitionTie(r.Context(), id, r.PathValue("tie"), req.Revision, req.Winner, req.Note, accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminTransitionFixture(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if _, err := a.store.CreateTransitionFixture(r.Context(), id, r.PathValue("tie"), &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminDeleteTransitionFixture(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteTransitionFixture(r.Context(), id, r.PathValue("tie"), &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	return a.writeTransition(w, r, id)
}

func (a *API) adminDiscardTransition(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	if err := a.store.DiscardTransition(r.Context(), id, &accountFrom(r).ID); err != nil {
		return transitionError(err)
	}
	writeJSON(w, map[string]bool{"ok": true})
	return nil
}

func (a *API) adminPublishTransition(w http.ResponseWriter, r *http.Request) error {
	id, err := transitionID(r)
	if err != nil {
		return err
	}
	pub, err := a.store.PublishTransition(r.Context(), id, &accountFrom(r).ID)
	if err != nil {
		return transitionError(err)
	}
	t, err := a.store.Transition(r.Context(), id)
	if err != nil {
		return err
	}
	j, err := a.transitionJSON(r.Context(), t)
	if err != nil {
		return err
	}
	writeJSON(w, struct {
		Entered    int                  `json:"entered"`
		Kept       int                  `json:"kept"`
		Transition *adminTransitionJSON `json:"transition"`
	}{pub.Entered, pub.Kept, j})
	return nil
}
