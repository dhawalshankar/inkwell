package api

import (
	"net/http"

	"inkwell/internal/store"
)

// The admin overview (/admin): what needs doing, each entry linking to the
// section where it gets done. Later sections add their lists (results not
// entered, matches not published).

type namedJSON struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type shortRosterJSON struct {
	namedJSON
	Players int `json:"players"`
}

type adminOverviewResponse struct {
	// The season the season lists are for: the current one, else the newest.
	// Null while there is no season; the season lists are empty then.
	Season               *store.Season `json:"season"`
	PhotosWithoutConsent []namedJSON   `json:"photosWithoutConsent"`
	TeamsWithoutLogo     []namedJSON   `json:"teamsWithoutLogo"`
	// Teams with fewer than minRoster on the season's roster.
	ShortRosters          []shortRosterJSON `json:"shortRosters"`
	MinRoster             int               `json:"minRoster"`
	MatchdaysWithoutDates []int             `json:"matchdaysWithoutDates"`
}

func toNamed(list []store.Named) []namedJSON {
	out := make([]namedJSON, len(list))
	for i, n := range list {
		out[i] = namedJSON{n.ID, n.Slug, n.Name}
	}
	return out
}

func (a *API) adminOverview(w http.ResponseWriter, r *http.Request) error {
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	var seasonID int64
	if season != nil {
		seasonID = season.ID
	}
	o, err := a.store.Overview(r.Context(), seasonID)
	if err != nil {
		return err
	}
	resp := adminOverviewResponse{
		Season:                season,
		PhotosWithoutConsent:  toNamed(o.PhotosWithoutConsent),
		TeamsWithoutLogo:      toNamed(o.TeamsWithoutLogo),
		ShortRosters:          make([]shortRosterJSON, len(o.ShortRosters)),
		MinRoster:             store.MinRoster,
		MatchdaysWithoutDates: o.MatchdaysWithoutDates,
	}
	for i, t := range o.ShortRosters {
		resp.ShortRosters[i] = shortRosterJSON{namedJSON{t.ID, t.Slug, t.Name}, t.Players}
	}
	writeJSON(w, resp)
	return nil
}
