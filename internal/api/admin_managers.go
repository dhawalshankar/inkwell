package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"inkwell/internal/store"
)

// A team's managers on the admin's teams page: who they are, adding one by
// email (with an invite if needed) and removing one.

func (a *API) routeAdminManagers(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/teams/{id}/managers", admin(a.adminManagers))
	a.mux.Handle("POST /api/admin/teams/{id}/managers", admin(a.mutation(a.adminAddManager)))
	a.mux.Handle("POST /api/admin/teams/{id}/managers/{account}/delete", admin(a.mutation(a.adminRemoveManager)))
}

type adminManagerJSON struct {
	AccountID int64  `json:"accountId"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	AddedAt   string `json:"addedAt"`
}

func toAdminManager(m store.Manager) adminManagerJSON {
	return adminManagerJSON{m.AccountID, m.Email, m.Name, m.Active, m.AddedAt}
}

// adminManagerAddResponse carries the invite link, if one was needed, like adminLinkResponse.
type adminManagerAddResponse struct {
	Manager adminManagerJSON `json:"manager"`
	Link    string           `json:"link"`
	Mailed  bool             `json:"mailed"`
}

func (a *API) adminManagers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	if _, err := a.store.TeamAdmin(r.Context(), id, 0); err != nil {
		return teamError(err)
	}
	list, err := a.store.Managers(r.Context(), id)
	if err != nil {
		return err
	}
	out := make([]adminManagerJSON, len(list))
	for i, m := range list {
		out[i] = toAdminManager(m)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminAddManager(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	by := accountFrom(r)
	m, token, err := a.store.AddManager(r.Context(), id, req.Email, &by.ID, a.now())
	switch {
	case errors.Is(err, store.ErrBadEmail):
		return BadRequest("Bitte gib eine E-Mail-Adresse ein.").On("email")
	case errors.Is(err, store.ErrAlreadyManager):
		return Conflict("Dieses Konto verwaltet das Team schon.").On("email")
	case errors.Is(err, store.ErrAccountDisabled):
		return Conflict("Dieses Konto ist gesperrt. Entsperre es zuerst.").On("email")
	case errors.Is(err, store.ErrStakeholderConflict):
		return stakeholderError(err)
	case err != nil:
		return teamError(err)
	}
	resp := adminManagerAddResponse{Manager: toAdminManager(m)}
	if token != "" {
		// The new invite replaces any earlier one, so its mail names every team.
		managed, err := a.store.ManagedTeams(r.Context(), m.AccountID)
		if err != nil {
			return err
		}
		teams := make([]string, len(managed))
		for i, t := range managed {
			teams[i] = t.Name
		}
		acc, err := a.store.AccountByID(r.Context(), m.AccountID)
		if err != nil {
			return err
		}
		resp.Link = a.ManagerInviteURL(token)
		resp.Mailed = a.sendLink(r.Context(), acc, ManagerInviteMailSubject, ManagerInviteMailBody(by.Name, teams, resp.Link))
	}
	writeJSON(w, resp)
	return nil
}

func (a *API) adminRemoveManager(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	account, err := pathID(r, "account", "Dieses Konto verwaltet das Team nicht.")
	if err != nil {
		return err
	}
	err = a.store.RemoveManager(r.Context(), id, account, &accountFrom(r).ID)
	if errors.Is(err, store.ErrNotManager) {
		return NotFound("Dieses Konto verwaltet das Team nicht.")
	}
	if err != nil {
		return teamError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const ManagerInviteMailSubject = "Inkwell: Einladung als Team-Manager"

func ManagerInviteMailBody(inviter string, teams []string, link string) string {
	team := strings.Join(teams, ", ")
	if n := len(teams); n > 1 {
		team = strings.Join(teams[:n-1], ", ") + " und " + teams[n-1]
	}
	who := "Du wurdest"
	if inviter != "" {
		who = inviter + " hat dich"
	}
	return fmt.Sprintf(`Hallo,

%s als Manager von %s zu Inkwell eingeladen. Über diesen Link
legst du deinen Namen und dein Passwort fest; er gilt sieben Tage und nur einmal:

%s

Danach findest du dein Team unter „Manager“ in deinem Konto.

Wenn du damit nichts anfangen kannst, ignoriere diese Mail einfach.
`, who, team, link)
}
