package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"inkwell/internal/roster"
	"inkwell/internal/store"
)

// Off-roster staff and deputies a team designates to observe its tables in a
// dach2027 season (season-4.md §3, provisional). Designating grants nothing
// beyond observing. As with the roster, the season is the current one and
// the actor the session's account.

type dachStaffJSON struct {
	AccountID    int64  `json:"accountId"`
	Role         string `json:"role"`
	Name         string `json:"name"`
	DesignatedAt string `json:"designatedAt"`
}

type dachStaffResponse struct {
	Season  managerSeasonJSON `json:"season"`
	Staff   []dachStaffJSON   `json:"staff"`
	CanEdit bool              `json:"canEdit"`
}

func (a *API) routeManagerDACHStaff() {
	const base = "/api/manager/team/{slug}/dach-staff"
	member := a.teamMember
	a.mux.Handle("GET "+base, member(a.managerDACHStaff))
	a.mux.Handle("POST "+base, member(a.mutation(a.managerDACHDesignateStaff)))
	a.mux.Handle("POST "+base+"/{account}/revoke", member(a.mutation(a.managerDACHRevokeStaff)))
}

// An unknown and a disabled account answer alike, so the form says no more
// about an address than that it can't be designated.
var errStaffAccount = BadRequest("Zu dieser E-Mail-Adresse gibt es kein aktives Konto. Die Person muss sich zuerst registrieren.").On("email")

func dachStaffError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoAccount), errors.Is(err, store.ErrAccountDisabled):
		return errStaffAccount
	case errors.Is(err, store.ErrStaffName):
		return BadRequest("Der Anzeigename hat 1 bis 60 sichtbare Zeichen.").On("name")
	case errors.Is(err, store.ErrStaffRole):
		return BadRequest("Die Rolle ist Staff oder beobachtende Stellvertretung.").On("role")
	case errors.Is(err, store.ErrStaffRedundant):
		return Conflict("Diese Person ist schon Manager, Kaderspieler oder Stellvertretung des Teams und kann ohnehin beobachten.").On("email")
	case errors.Is(err, store.ErrStakeholderConflict):
		return Conflict("Diese Person gehört in dieser Saison zu einem anderen Team.").On("email")
	case errors.Is(err, store.ErrNoStaff):
		return NotFound("Diese Person ist nicht als Staff benannt.")
	case errors.Is(err, store.ErrDuelRosterUnavailable):
		return Conflict("Die Kader nach dem Ligakonzept 2027 sind noch nicht eingerichtet.")
	}
	return dachRosterError(err)
}

func (a *API) writeDACHStaff(w http.ResponseWriter, r *http.Request, seasonID, teamID int64) error {
	season, _, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return err
	}
	actor, err := a.store.DACHActor(r.Context(), accountFrom(r).ID, seasonID, teamID, a.now())
	if err != nil {
		return dachStaffError(err)
	}
	list, err := a.store.TeamStaff(r.Context(), seasonID, teamID)
	if err != nil {
		return err
	}
	out := dachStaffResponse{Season: managerSeasonJSON{season.ID, season.Name}, Staff: make([]dachStaffJSON, len(list)), CanEdit: actor.CanAppointDeputies()}
	for i, st := range list {
		out.Staff[i] = dachStaffJSON{AccountID: st.AccountID, Role: string(st.Role), Name: st.Name, DesignatedAt: st.DesignatedAt}
	}
	writeJSON(w, out)
	return nil
}

func (a *API) managerDACHStaff(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	return a.writeDACHStaff(w, r, seasonID, teamID)
}

func (a *API) managerDACHDesignateStaff(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
		Name  string `json:"name"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	email := store.NormalizeEmail(req.Email)
	if email == "" || !strings.Contains(email, "@") {
		return BadRequest("Bitte gib die E-Mail-Adresse des Kontos an.").On("email")
	}
	// Check the actor before looking the address up, so that only someone
	// who may designate learns whether it has an account.
	actor, err := a.store.DACHActor(r.Context(), accountFrom(r).ID, seasonID, teamID, a.now())
	if err != nil {
		return dachStaffError(err)
	}
	if !actor.CanAppointDeputies() {
		return dachStaffError(roster.ErrForbidden)
	}
	acc, err := a.store.AccountByEmail(r.Context(), email)
	if err != nil {
		return dachStaffError(err)
	}
	if acc.Disabled {
		return errStaffAccount
	}
	if _, err := a.store.DesignateStaff(r.Context(), seasonID, teamID, acc.ID, store.StaffRole(req.Role), req.Name, &accountFrom(r).ID, a.now()); err != nil {
		return dachStaffError(err)
	}
	return a.writeDACHStaff(w, r, seasonID, teamID)
}

func (a *API) managerDACHRevokeStaff(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	accountID, err := strconv.ParseInt(r.PathValue("account"), 10, 64)
	if err != nil {
		return dachStaffError(store.ErrNoStaff)
	}
	if err := a.store.RevokeStaff(r.Context(), seasonID, teamID, accountID, &accountFrom(r).ID, a.now()); err != nil {
		return dachStaffError(err)
	}
	return a.writeDACHStaff(w, r, seasonID, teamID)
}
