package api

import (
	"net/http"

	"inkwell/internal/store"
)

// The history of league admins confirming a duel result for a team
// (season-4.md §3, provisional): who, for which team, match and revision,
// when and why. Admins only; the acting admin is named, never by email.

type duelAdminConfirmationJSON struct {
	ID          int64       `json:"id"`
	MatchID     int64       `json:"matchId"`
	Stage       string      `json:"stage"`
	MatchdayNo  *int        `json:"matchdayNo"`
	TeamA       teamRefJSON `json:"teamA"`
	TeamB       teamRefJSON `json:"teamB"`
	Team        teamRefJSON `json:"team"`
	Revision    int64       `json:"revision"`
	EventSeq    int64       `json:"eventSeq"`
	AdminID     *int64      `json:"adminId"`
	Admin       string      `json:"admin"`
	Reason      string      `json:"reason"`
	ConfirmedAt string      `json:"confirmedAt"`
}

type duelAdminConfirmationsResponse struct {
	Season  *managerSeasonJSON          `json:"season"`
	Entries []duelAdminConfirmationJSON `json:"entries"`
}

func (a *API) routeAdminDuelConfirmations(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/duel-confirmations", admin(a.adminDuelConfirmations))
}

func (a *API) adminDuelConfirmations(w http.ResponseWriter, r *http.Request) error {
	out := duelAdminConfirmationsResponse{Entries: []duelAdminConfirmationJSON{}}
	season, ok, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return err
	}
	if !ok {
		writeJSON(w, out)
		return nil
	}
	out.Season = &managerSeasonJSON{season.ID, season.Name}
	list, err := a.store.DuelAdminConfirmationHistory(r.Context(), season.ID)
	if err != nil {
		return err
	}
	for _, c := range list {
		team := c.TeamA
		if c.TeamID == c.TeamB.ID {
			team = c.TeamB
		}
		out.Entries = append(out.Entries, duelAdminConfirmationJSON{
			ID: c.ID, MatchID: c.MatchID, Stage: c.Stage, MatchdayNo: c.MatchdayNo,
			TeamA: matchTeamRef(c.TeamA), TeamB: matchTeamRef(c.TeamB), Team: matchTeamRef(team),
			Revision: c.Revision, EventSeq: c.EventSeq, AdminID: c.AccountID, Admin: c.Admin, Reason: c.Reason, ConfirmedAt: c.ConfirmedAt,
		})
	}
	writeJSON(w, out)
	return nil
}

func matchTeamRef(t store.MatchTeam) teamRefJSON { return teamRefJSON{t.Slug, t.Name} }
