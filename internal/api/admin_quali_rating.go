package api

import (
	"errors"
	"net/http"

	"inkwell/internal/store"
)

// Which season's ELO a qualifier's individual Bo3s count toward, apart from
// the season whose relegation it decides. Provisional (season-4.md): the
// council hasn't decided that the February 2027 qualifier counts for Season 4.

type adminRatingAssignmentJSON struct {
	Reason string  `json:"reason"`
	At     string  `json:"at"`
	By     *string `json:"by"`
}

type adminRatingJSON struct {
	// Once a round started or the tournament left setup.
	Locked     bool                       `json:"locked"`
	Assignment *adminRatingAssignmentJSON `json:"assignment"`
}

func toAdminRating(r store.TournamentRating) adminRatingJSON {
	out := adminRatingJSON{Locked: r.Locked}
	if r.Assignment != nil {
		out.Assignment = &adminRatingAssignmentJSON{r.Assignment.Reason, r.Assignment.At, r.Assignment.By}
	}
	return out
}

func (a *API) adminSetRatingSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	var req struct {
		// null: rated for no season.
		RatingSeasonID *int64 `json:"ratingSeasonId"`
		Reason         string `json:"reason"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetTournamentRatingSeason(r.Context(), id, req.RatingSeasonID, req.Reason, &accountFrom(r).ID); err != nil {
		return ratingSeasonError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func ratingSeasonError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return errNoTournament
	case errors.Is(err, store.ErrRatingSeasonLocked):
		return &Error{Status: http.StatusConflict, Code: "rating_locked",
			Message: "Die ELO-Saison steht fest, sobald das Turnier begonnen hat.", Field: "ratingSeasonId"}
	case errors.Is(err, store.ErrRatingSeasonNotDach):
		return BadRequest("Nur eine Saison nach Ligakonzept 2027 kann ELO-Saison sein.").On("ratingSeasonId")
	case errors.Is(err, store.ErrNoSeason):
		return BadRequest("Diese Saison gibt es nicht.").On("ratingSeasonId")
	case errors.Is(err, store.ErrRatingSeasonReasonRequired):
		return BadRequest("Gib eine Begründung an (höchstens 500 Zeichen).").On("reason")
	}
	return err
}
