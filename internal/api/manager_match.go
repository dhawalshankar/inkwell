package api

import (
	"errors"
	"net/http"
	"strconv"

	"inkwell/internal/store"
)

var errMatchNotFound = NotFound("Spiel nicht gefunden.")

// managedMatch is the team in the path, if the account may manage it, and the
// match in the path, if the team plays it.
func (a *API) managedMatch(r *http.Request) (teamID int64, m store.MatchRef, err error) {
	if teamID, err = a.managedTeam(r); err != nil {
		return 0, m, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, m, errMatchNotFound
	}
	m, err = a.store.ManagerMatch(r.Context(), teamID, id)
	if errors.Is(err, store.ErrNoMatch) {
		return 0, m, errMatchNotFound
	}
	return teamID, m, err
}
