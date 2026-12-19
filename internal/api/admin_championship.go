package api

import (
	"context"
	"errors"
	"net/http"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// A dach2027 season's championship on /admin/playoffs (store.DachChampionship):
// Liga 1's semis from its frozen table, the final from the semis' confirmed
// winners. Legacy seasons keep the division playoffs.

func (a *API) routeAdminChampionship(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("POST /api/admin/playoffs/championship/seed", admin(a.mutation(a.adminSeedChampionship)))
	a.mux.Handle("POST /api/admin/playoffs/championship/advance", admin(a.mutation(a.adminAdvanceChampionship)))
	a.mux.Handle("POST /api/admin/playoffs/championship/discard", admin(a.mutation(a.adminDiscardChampionship)))
}

type championshipKnockoutJSON struct {
	adminKnockoutJSON
	// The current result's revision, 0 without one; the final is drawn from
	// the revisions shown.
	Revision  int    `json:"revision"`
	DecidedBy string `json:"decidedBy"`
	Started   bool   `json:"started"`
}

type championshipRowJSON struct {
	Rank       int    `json:"rank"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Played     int    `json:"played"`
	Points     int    `json:"points"`
	MatchDiff  int    `json:"matchDiff"`
	GameDiff   int    `json:"gameDiff"`
	Unresolved bool   `json:"unresolved"`
}

type championshipPairingJSON struct {
	Home playoffTeamJSON `json:"home"`
	Away playoffTeamJSON `json:"away"`
}

type adminChampionshipJSON struct {
	Seeded     bool    `json:"seeded"`
	FrozenAt   *string `json:"frozenAt"`
	SemisOn    *string `json:"semisOn"`
	FinalOn    *string `json:"finalOn"`
	MakeupsEnd *string `json:"makeupsEnd"`
	// Liga 1 as frozen once seeded, else as it stands.
	Table []championshipRowJSON `json:"table"`
	Held  int                   `json:"held"`
	Open  int                   `json:"open"`
	// The semis the table gives now; null while it gives none.
	Proposal []championshipPairingJSON `json:"proposal"`
	// "seeded", "manual", "no_finals", "makeups", "held", "incomplete", "ambiguous".
	SeedBlock *string                   `json:"seedBlock"`
	Semi1     *championshipKnockoutJSON `json:"semi1"`
	Semi2     *championshipKnockoutJSON `json:"semi2"`
	Final     *championshipKnockoutJSON `json:"final"`
	// The table as it stands no longer gives the semis' pairings.
	SeedingChanged bool `json:"seedingChanged"`
	// A semi's current winner is no longer in the final.
	FinalStale bool `json:"finalStale"`
	// "unseeded", "advanced", "open", "undecided", "seeding".
	AdvanceBlock *string          `json:"advanceBlock"`
	CanSeed      bool             `json:"canSeed"`
	CanAdvance   bool             `json:"canAdvance"`
	CanDiscard   bool             `json:"canDiscard"`
	Champion     *playoffTeamJSON `json:"champion"`
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toChampionshipKnockout(k *store.DachKnockout, blocked string) *championshipKnockoutJSON {
	if k == nil {
		return nil
	}
	started := k.RoomEvents > 0 || k.Results > 0 || k.IsLive
	if started {
		blocked = "result"
	}
	out := &championshipKnockoutJSON{adminKnockoutJSON: *toAdminKnockout(k.KnockoutAdmin, blocked),
		Revision: k.Revision, DecidedBy: string(k.DecidedBy), Started: started}
	out.Winner = optional(k.DuelWinner)
	return out
}

func toChampionship(ch store.DachChampionshipAdmin) *adminChampionshipJSON {
	out := &adminChampionshipJSON{
		Seeded: ch.Seeded, FrozenAt: optional(ch.FrozenAt), SemisOn: optional(ch.SemisOn), FinalOn: optional(ch.FinalOn),
		MakeupsEnd: optional(ch.MakeupsEnd), Table: []championshipRowJSON{}, Held: ch.Held, Open: ch.Open,
		SeedBlock: optional(ch.SeedBlock), SeedingChanged: ch.SeedingChanged, FinalStale: ch.FinalStale,
		AdvanceBlock: optional(ch.AdvanceBlock),
	}
	names := map[string]playoffTeamJSON{}
	for _, r := range ch.Division1 {
		names[r.Team.Slug] = playoffTeam(r.Team)
		out.Table = append(out.Table, championshipRowJSON{r.Rank, r.Team.Slug, r.Team.Name, r.Played, r.Points,
			r.MatchDiff(), r.GameDiff(), r.Unresolved})
	}
	if p := ch.Proposal; p != nil {
		for _, pair := range p {
			out.Proposal = append(out.Proposal, championshipPairingJSON{names[pair.Home], names[pair.Away]})
		}
	}
	semiBlocked := ""
	if ch.Final != nil {
		semiBlocked = "next"
	}
	out.Semi1, out.Semi2 = toChampionshipKnockout(ch.Semi1, semiBlocked), toChampionshipKnockout(ch.Semi2, semiBlocked)
	out.Final = toChampionshipKnockout(ch.Final, "")
	if ch.Champion != nil {
		c := playoffTeam(*ch.Champion)
		out.Champion = &c
	}
	out.CanSeed = ch.SeedBlock == ""
	out.CanAdvance = ch.Seeded && ch.AdvanceBlock == ""
	out.CanDiscard = ch.Seeded && ch.Final == nil && !out.Semi1.Started && !out.Semi2.Started
	return out
}

// championshipResponse fills the response of a dach2027 season, and says
// whether the season is one.
func (a *API) championshipResponse(ctx context.Context, resp *adminPlayoffsResponse, seasonID int64) (bool, error) {
	f, err := a.store.SeasonCompetitionFormat(ctx, seasonID)
	if err != nil || f != league.FormatDACH2027 {
		return false, err
	}
	ch, err := a.store.DachChampionship(ctx, seasonID, a.now())
	if err != nil {
		return true, err
	}
	resp.Championship = toChampionship(ch)
	return true, nil
}

// championshipError is the response to a championship error, nil for any
// other error.
func championshipError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotDachSeason):
		return BadRequest("Diese Saison spielt nicht nach dem Ligakonzept 2027.")
	case errors.Is(err, store.ErrDachChampionshipOnly):
		return Conflict("In dieser Saison spielt nur Liga 1 die Meisterschaft: Halbfinals und Finale, ohne Spiel um Platz 3.")
	case errors.Is(err, store.ErrChampionshipSeeded):
		return Conflict("Die Halbfinals sind schon gesetzt.")
	case errors.Is(err, store.ErrChampionshipUnseeded):
		return Conflict("Die Halbfinals sind noch nicht gesetzt.")
	case errors.Is(err, store.ErrChampionshipManual):
		return Conflict("In dieser Saison gibt es schon Halbfinal- oder Finalspiele, die nicht hier gesetzt wurden. Lösche sie zuerst.")
	case errors.Is(err, store.ErrChampionshipMakeups):
		return Conflict("Die Tabelle wird erst nach der Nachholwoche eingefroren.")
	case errors.Is(err, store.ErrChampionshipNoFinals):
		return Conflict("Die Saison hat kein zweitägiges Finalwochenende im Kalender.")
	case errors.Is(err, store.ErrChampionshipHeld):
		return Conflict("Ein Duell der Liga 1 wartet auf eine Entscheidung der Liga. Erst dann steht die Tabelle.")
	case errors.Is(err, store.ErrChampionshipIncomplete):
		return Conflict("In Liga 1 fehlen noch Ergebnisse. Die Tabelle muss vollständig sein.")
	case errors.Is(err, store.ErrChampionshipAmbiguous):
		return Conflict("Die Tabelle entscheidet die Plätze 1 bis 5 nicht eindeutig. Die Liga muss sie zuerst klären.")
	case errors.Is(err, store.ErrChampionshipStale):
		return Conflict("Die Lage hat sich geändert, seit die Seite geladen wurde. Prüf sie und versuch es noch einmal.")
	case errors.Is(err, store.ErrChampionshipSeeding):
		return Conflict("Die Tabelle ergibt nach einer Korrektur andere Halbfinals. Die Liga muss entscheiden, bevor das Finale angesetzt wird.")
	case errors.Is(err, store.ErrChampionshipUndecided):
		return Conflict("Ein Halbfinale hat kein Ergebnis mit Sieger.")
	case errors.Is(err, store.ErrChampionshipAdvanced):
		return Conflict("Das Finale ist schon angesetzt.")
	case errors.Is(err, store.ErrChampionshipLinked):
		return Conflict("Ein Halbfinale der Meisterschaft lässt sich nur mit beiden zurückziehen.")
	case errors.Is(err, store.ErrChampionshipDay):
		return BadRequest("Halbfinals und Finale haben ihren festen Tag im Finalwochenende.").On("scheduledAt")
	case errors.Is(err, store.ErrChampionshipNotLiga1Team):
		return Conflict("Ein gesetztes Team spielt nicht in Liga 1.")
	}
	return nil
}

func (a *API) championshipStep(w http.ResponseWriter, r *http.Request, seasonID int64, step func(context.Context, store.Season) error) error {
	season, seasons, err := a.postseasonSeason(r, seasonID)
	if err != nil {
		return err
	}
	if err := step(r.Context(), *season); err != nil {
		return playoffsError(err)
	}
	return a.writeAdminPlayoffs(w, r, season, seasons)
}

func (a *API) adminSeedChampionship(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season   int64 `json:"season"`
		Pairings []struct {
			Home string `json:"home"`
			Away string `json:"away"`
		} `json:"pairings"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if len(req.Pairings) != 2 {
		return BadRequest("Bitte bestätige beide Halbfinals.")
	}
	want := [2]league.Pairing{{Home: req.Pairings[0].Home, Away: req.Pairings[0].Away}, {Home: req.Pairings[1].Home, Away: req.Pairings[1].Away}}
	return a.championshipStep(w, r, req.Season, func(ctx context.Context, se store.Season) error {
		return a.store.SeedDachChampionship(ctx, se.ID, want, a.now(), &accountFrom(r).ID)
	})
}

func (a *API) adminAdvanceChampionship(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season        int64 `json:"season"`
		Semi1Revision int   `json:"semi1Revision"`
		Semi2Revision int   `json:"semi2Revision"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	return a.championshipStep(w, r, req.Season, func(ctx context.Context, se store.Season) error {
		return a.store.AdvanceDachChampionship(ctx, se.ID, req.Semi1Revision, req.Semi2Revision, a.now(), &accountFrom(r).ID)
	})
}

func (a *API) adminDiscardChampionship(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season int64 `json:"season"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	return a.championshipStep(w, r, req.Season, func(ctx context.Context, se store.Season) error {
		return a.store.DiscardDachChampionship(ctx, se.ID, a.now(), &accountFrom(r).ID)
	})
}
