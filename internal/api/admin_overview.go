package api

import (
	"net/http"

	"inkwell/internal/store"
)

// The admin overview (/admin): what needs doing, each entry linking to the
// section where it gets done.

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
	Season           *store.Season `json:"season"`
	TeamsWithoutLogo []namedJSON   `json:"teamsWithoutLogo"`
	// Teams with fewer than minRoster on the season's roster.
	ShortRosters          []shortRosterJSON `json:"shortRosters"`
	MinRoster             int               `json:"minRoster"`
	MatchdaysWithoutDates []int             `json:"matchdaysWithoutDates"`
	ResultsMissing        []openMatchJSON   `json:"resultsMissing"`
	Unpublished           []openMatchJSON   `json:"unpublished"`
	OpenMessages          []openMessageJSON `json:"openMessages"`
	// Teams whose fee for the season is open or invoiced, and when it is due
	// (the first matchday; null without dated matchdays).
	UnpaidFees []unpaidFeeJSON `json:"unpaidFees"`
	FeeDueOn   *string         `json:"feeDueOn"`
}

type unpaidFeeJSON struct {
	namedJSON
	Status  string `json:"status"`
	Overdue bool   `json:"overdue"`
}

type openMessageJSON struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Topic string `json:"topic"`
}

type openMatchJSON struct {
	ID       int64  `json:"id"`
	TeamA    string `json:"teamA"`
	TeamB    string `json:"teamB"`
	Matchday int    `json:"matchday"`
	Stage    string `json:"stage"`
}

func toOpenMatches(list []store.OpenMatch) []openMatchJSON {
	out := make([]openMatchJSON, len(list))
	for i, m := range list {
		out[i] = openMatchJSON{m.ID, m.TeamA, m.TeamB, m.Matchday, m.Stage}
	}
	return out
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
	o, err := a.store.Overview(r.Context(), seasonID, a.now())
	if err != nil {
		return err
	}
	resp := adminOverviewResponse{
		Season:                season,
		TeamsWithoutLogo:      toNamed(o.TeamsWithoutLogo),
		ShortRosters:          make([]shortRosterJSON, len(o.ShortRosters)),
		MinRoster:             store.MinRoster,
		MatchdaysWithoutDates: o.MatchdaysWithoutDates,
		ResultsMissing:        toOpenMatches(o.ResultsMissing),
		Unpublished:           toOpenMatches(o.Unpublished),
		OpenMessages:          make([]openMessageJSON, len(o.OpenMessages)),
		UnpaidFees:            []unpaidFeeJSON{},
	}
	if season != nil {
		due, billing, err := a.store.SeasonBilling(r.Context(), season.ID, a.now())
		if err != nil {
			return err
		}
		resp.FeeDueOn = due
		for _, b := range billing {
			if b.Status == "open" || b.Status == "invoiced" {
				resp.UnpaidFees = append(resp.UnpaidFees, unpaidFeeJSON{namedJSON{b.Team.ID, b.Team.Slug, b.Team.Name}, b.Status, b.Overdue})
			}
		}
	}
	for i, m := range o.OpenMessages {
		resp.OpenMessages[i] = openMessageJSON{m.ID, m.Name, m.Topic}
	}
	for i, t := range o.ShortRosters {
		resp.ShortRosters[i] = shortRosterJSON{namedJSON{t.ID, t.Slug, t.Name}, t.Players}
	}
	writeJSON(w, resp)
	return nil
}
