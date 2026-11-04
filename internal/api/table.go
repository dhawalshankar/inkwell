package api

import (
	"net/http"

	"inkwell/internal/store"
)

type tableResponse struct {
	Season    *store.Season         `json:"season"`
	Divisions []store.DivisionTable `json:"divisions"`
}

func (a *API) table(w http.ResponseWriter, r *http.Request) error {
	resp := tableResponse{Divisions: []store.DivisionTable{}}
	season, ok, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return err
	}
	if ok {
		if resp.Divisions, err = a.store.Standings(r.Context(), season.ID); err != nil {
			return err
		}
		resp.Season = &season
	}
	writeJSON(w, resp)
	return nil
}
