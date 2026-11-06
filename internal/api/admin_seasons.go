package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
)

// The admin's seasons page (/admin/saisons): every season with its rules and
// ELO settings, new seasons, which one is current, and deleting a season that
// nothing belongs to yet.

func (a *API) routeAdminSeasons(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/seasons", admin(a.adminSeasons))
	a.mux.Handle("POST /api/admin/seasons", admin(a.mutation(a.adminCreateSeason)))
	a.mux.Handle("POST /api/admin/seasons/{id}", admin(a.mutation(a.adminUpdateSeason)))
	a.mux.Handle("POST /api/admin/seasons/{id}/current", admin(a.mutation(a.adminCurrentSeason)))
	a.mux.Handle("POST /api/admin/seasons/{id}/delete", admin(a.mutation(a.adminDeleteSeason)))
}

// Bounds of the settings. The schema checks less (start and K above 0, one or
// two direct moves); these keep a typo from turning the table upside down.
const (
	maxSeasonName       = 60
	maxPlayoffDivisions = 10
	maxStartElo         = 5000
	maxKFactor          = 200
	maxPrizes           = 10
	maxPrize            = 100000
)

type adminSeasonJSON struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	StartsOn            string `json:"startsOn"`
	Current             bool   `json:"current"`
	PlayoffDivisions    int    `json:"playoffDivisions"`
	DirectMoves         int    `json:"directMoves"`
	StartElo            int    `json:"startElo"`
	KFactor             int    `json:"kFactor"`
	EloIncludesPlayoffs bool   `json:"eloIncludesPlayoffs"`
	EloPrizes           []int  `json:"eloPrizes"`
	// Imported from the original site; a later import run updates its settings
	// until an admin changes them.
	Imported bool `json:"imported"`
	Counts   struct {
		Teams     int `json:"teams"`
		Matchdays int `json:"matchdays"`
		Matches   int `json:"matches"`
		News      int `json:"news"`
	} `json:"counts"`
}

func toAdminSeason(se store.SeasonAdmin) adminSeasonJSON {
	out := adminSeasonJSON{
		ID: se.ID, Name: se.Name, StartsOn: se.StartsOn, Current: se.Current,
		PlayoffDivisions: se.PlayoffDivisions, DirectMoves: se.DirectMoves,
		StartElo: se.StartElo, KFactor: se.KFactor, EloIncludesPlayoffs: se.EloIncludesPlayoffs,
		EloPrizes: se.EloPrizes, Imported: se.Imported,
	}
	if out.EloPrizes == nil {
		out.EloPrizes = []int{}
	}
	out.Counts.Teams, out.Counts.Matchdays, out.Counts.Matches, out.Counts.News = se.Teams, se.Matchdays, se.Matches, se.News
	return out
}

type adminSeasonsResponse struct {
	Seasons []adminSeasonJSON `json:"seasons"`
}

func (a *API) adminSeasons(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.SeasonsAdmin(r.Context())
	if err != nil {
		return err
	}
	out := make([]adminSeasonJSON, len(list))
	for i, se := range list {
		out[i] = toAdminSeason(se)
	}
	writeJSON(w, adminSeasonsResponse{out})
	return nil
}

// seasonRequest is the body of a create or update. Every setting is required,
// so an update can't reset one by leaving it out.
type seasonRequest struct {
	Name                *string `json:"name"`
	StartsOn            *string `json:"startsOn"`
	PlayoffDivisions    *int    `json:"playoffDivisions"`
	DirectMoves         *int    `json:"directMoves"`
	StartElo            *int    `json:"startElo"`
	KFactor             *int    `json:"kFactor"`
	EloIncludesPlayoffs *bool   `json:"eloIncludesPlayoffs"`
	EloPrizes           []int   `json:"eloPrizes"`
	// Create only: make the new season the current one.
	Current bool `json:"current"`
}

func (req seasonRequest) settings() (store.SeasonSettings, error) {
	if req.Name == nil || req.StartsOn == nil || req.PlayoffDivisions == nil || req.DirectMoves == nil ||
		req.StartElo == nil || req.KFactor == nil || req.EloIncludesPlayoffs == nil {
		return store.SeasonSettings{}, BadRequest("Es fehlen Angaben zur Saison.")
	}
	se := store.SeasonSettings{
		Name: strings.TrimSpace(*req.Name), StartsOn: strings.TrimSpace(*req.StartsOn),
		PlayoffDivisions: *req.PlayoffDivisions, DirectMoves: *req.DirectMoves,
		StartElo: *req.StartElo, KFactor: *req.KFactor, EloIncludesPlayoffs: *req.EloIncludesPlayoffs,
		EloPrizes: req.EloPrizes,
	}
	switch {
	case se.Name == "":
		return se, BadRequest("Bitte gib der Saison einen Namen.").On("name")
	case utf8.RuneCountInString(se.Name) > maxSeasonName:
		return se, BadRequest("Der Name ist zu lang (höchstens " + strconv.Itoa(maxSeasonName) + " Zeichen).").On("name")
	case !isDay(se.StartsOn):
		return se, BadRequest("Bitte gib den Saisonstart als Datum an.").On("startsOn")
	case se.PlayoffDivisions < 0 || se.PlayoffDivisions > maxPlayoffDivisions:
		return se, BadRequest("Die Zahl der Divisionen mit Playoffs muss zwischen 0 und " + strconv.Itoa(maxPlayoffDivisions) + " liegen.").On("playoffDivisions")
	case se.DirectMoves != 1 && se.DirectMoves != 2:
		return se, BadRequest("Direkt auf- und absteigen können ein oder zwei Teams.").On("directMoves")
	case se.StartElo < 1 || se.StartElo > maxStartElo:
		return se, BadRequest("Der ELO-Startwert muss zwischen 1 und " + strconv.Itoa(maxStartElo) + " liegen.").On("startElo")
	case se.KFactor < 1 || se.KFactor > maxKFactor:
		return se, BadRequest("Der K-Faktor muss zwischen 1 und " + strconv.Itoa(maxKFactor) + " liegen.").On("kFactor")
	case len(se.EloPrizes) > maxPrizes:
		return se, BadRequest("Höchstens " + strconv.Itoa(maxPrizes) + " Preise.").On("eloPrizes")
	}
	for _, p := range se.EloPrizes {
		if p < 0 || p > maxPrize {
			return se, BadRequest("Preise müssen zwischen 0 und " + strconv.Itoa(maxPrize) + " liegen.").On("eloPrizes")
		}
	}
	return se, nil
}

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func seasonError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoSeason):
		return NotFound("Keine solche Saison.")
	case errors.Is(err, store.ErrSeasonNameTaken):
		return Conflict("Eine andere Saison heißt schon so.").On("name")
	case errors.Is(err, store.ErrSeasonInUse):
		return Conflict("Zu dieser Saison gibt es schon Teams, Spieltage, Spiele oder News. Sie bleibt.")
	}
	return err
}

func (a *API) writeAdminSeason(w http.ResponseWriter, r *http.Request, id int64) error {
	se, err := a.store.SeasonAdmin(r.Context(), id)
	if err != nil {
		return seasonError(err)
	}
	writeJSON(w, toAdminSeason(se))
	return nil
}

func pathSeason(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Keine solche Saison.")
	}
	return id, nil
}

func (a *API) adminCreateSeason(w http.ResponseWriter, r *http.Request) error {
	var req seasonRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	se, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateSeason(r.Context(), se, req.Current, &accountFrom(r).ID)
	if err != nil {
		return seasonError(err)
	}
	return a.writeAdminSeason(w, r, id)
}

func (a *API) adminUpdateSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSeason(r)
	if err != nil {
		return err
	}
	var req seasonRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	se, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateSeason(r.Context(), id, se, &accountFrom(r).ID); err != nil {
		return seasonError(err)
	}
	return a.writeAdminSeason(w, r, id)
}

func (a *API) adminCurrentSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSeason(r)
	if err != nil {
		return err
	}
	if err := a.store.SetCurrentSeason(r.Context(), id, &accountFrom(r).ID); err != nil {
		return seasonError(err)
	}
	return a.writeAdminSeason(w, r, id)
}

func (a *API) adminDeleteSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSeason(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteSeason(r.Context(), id, &accountFrom(r).ID); err != nil {
		return seasonError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
