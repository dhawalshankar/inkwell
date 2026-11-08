package api

import (
	"errors"
	"net/http"

	"inkwell/internal/store"
)

func (a *API) routeAdminDrafts(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("POST /api/admin/reconstruct-drafts", admin(a.mutation(a.adminReconstructDrafts)))
}

type reconstructErrorJSON struct {
	Match   int64  `json:"match"`
	Message string `json:"message"`
}

type reconstructJSON struct {
	Rebuilt []int64                `json:"rebuilt"`
	Skipped []int64                `json:"skipped"`
	Errors  []reconstructErrorJSON `json:"errors"`
}

// adminReconstructDrafts writes the rows of draft rooms again from their
// room_events; failed rooms are listed, the others rebuilt anyway.
func (a *API) adminReconstructDrafts(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Match *int64 `json:"match"`
	}
	if err := decodeOptional(r, &req); err != nil {
		return err
	}
	rebuilt, skipped, err := a.store.ReconstructDrafts(r.Context(), req.Match, &accountFrom(r).ID)
	out := reconstructJSON{Rebuilt: rebuilt, Skipped: skipped, Errors: []reconstructErrorJSON{}}
	var failed store.ReconstructErrors
	switch {
	case errors.Is(err, store.ErrNoRoom):
		return errRoomNotFound
	case errors.As(err, &failed):
		for _, f := range failed {
			out.Errors = append(out.Errors, reconstructErrorJSON{f.Match, f.Err.Error()})
		}
	case err != nil:
		return err
	}
	for _, id := range rebuilt {
		a.hub.Notify(id)
	}
	writeJSON(w, out)
	return nil
}
