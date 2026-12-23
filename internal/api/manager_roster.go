package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// Managers keep their team's roster and its players' details for the current
// season (Phase 3 step 2). The store enforces Regelwerk §1.2's lock and caps.

type managerRosterPlayerJSON struct {
	ID           int64   `json:"id"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	Nickname     *string `json:"nickname"`
	Discord      *string `json:"discord"`
	PhotoURL     *string `json:"photoUrl"`
	PhotoConsent bool    `json:"photoConsent"`
	Role         string  `json:"role"`
	Played       bool    `json:"played"`
	CanRemove    bool    `json:"canRemove"`
}

type managerRosterResponse struct {
	Season *managerSeasonJSON `json:"season"`
	// "dach2027": the season's roster lives at /dach-roster instead.
	Format            string                    `json:"format"`
	Entered           bool                      `json:"entered"`
	Locked            bool                      `json:"locked"`
	LockedSince       *string                   `json:"lockedSince"`
	CaptainChangeUsed bool                      `json:"captainChangeUsed"`
	Min               int                       `json:"min"`
	Max               int                       `json:"max"`
	Players           []managerRosterPlayerJSON `json:"players"`
}

type rosterCandidateJSON struct {
	ID       int64        `json:"id"`
	Slug     string       `json:"slug"`
	Name     string       `json:"name"`
	Nickname *string      `json:"nickname"`
	LastTeam *teamRefJSON `json:"lastTeam"`
}

func (a *API) routeManagerRoster(manager func(handlerFunc) http.Handler) {
	const base = "/api/manager/team/{slug}/roster"
	a.mux.Handle("GET "+base, manager(a.managerRoster))
	a.mux.Handle("GET "+base+"/candidates", manager(a.managerRosterCandidates))
	a.mux.Handle("POST "+base+"/players", manager(a.mutation(a.managerCreateRosterPlayer)))
	a.mux.Handle("POST "+base+"/add", manager(a.mutation(a.managerAddRosterPlayer)))
	a.mux.Handle("POST "+base+"/{id}", manager(a.mutation(a.managerUpdateRosterPlayer)))
	a.mux.Handle("POST "+base+"/{id}/remove", manager(a.mutation(a.managerRemoveRosterPlayer)))
	a.mux.Handle("POST "+base+"/{id}/photo", manager(a.upload(a.managerUploadRosterPhoto)))
	a.mux.Handle("POST "+base+"/{id}/photo/delete", manager(a.mutation(a.managerDeleteRosterPhoto)))
	a.mux.Handle("POST "+base+"/{id}/photo-consent", manager(a.mutation(a.managerRosterPhotoConsent)))
}

const minCandidateQuery = 2

var errNotOnRoster = NotFound("Diese Person steht nicht im Kader des Teams.")

func rosterError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoSeason):
		return NotFound("Gerade läuft keine Saison.")
	case errors.Is(err, store.ErrNoRoster), errors.Is(err, store.ErrNoPlayer):
		return errNotOnRoster
	case errors.Is(err, store.ErrRosterLocked):
		return Conflict("Die Saison läuft: Kaderänderungen sind jetzt unzulässig (Regelwerk §1.2 (3)).")
	case errors.Is(err, store.ErrRosterFull):
		return Conflict(fmt.Sprintf("Der Kader ist voll (höchstens %d, Regelwerk §1.2).", store.MaxRoster))
	case errors.Is(err, store.ErrOnRoster):
		return Conflict("Diese Person steht in dieser Saison schon in einem Kader.").On("player")
	case errors.Is(err, store.ErrRosterInUse):
		return Conflict("Diese Person hat in dieser Saison schon gespielt oder ein Deck abgegeben und bleibt im Kader.")
	case errors.Is(err, store.ErrCaptainChangeUsed):
		return Conflict("Das Team hat den Kapitän in dieser Saison schon einmal gewechselt (Regelwerk §1.2 (5)).").On("role")
	case errors.Is(err, store.ErrCaptainStays):
		return Conflict("Die Saison läuft: Den Kapitän wechselst du, indem du eine andere Person zum Kapitän machst.").On("role")
	case errors.Is(err, store.ErrTeamNotEntered):
		return Conflict("Das Team spielt in dieser Saison nicht mit.")
	case errors.Is(err, store.ErrPlayerErased):
		return Conflict("Diese Person wurde gelöscht.").On("player")
	}
	return err
}

func (a *API) writeManagerRoster(w http.ResponseWriter, r *http.Request, teamID int64) error {
	ro, err := a.store.ManagerRoster(r.Context(), teamID, a.now())
	if err != nil {
		return err
	}
	out := managerRosterResponse{
		Entered: ro.Entered, Locked: ro.Locked, LockedSince: ro.LockedSince, CaptainChangeUsed: ro.CaptainChangeUsed,
		Min: store.MinRoster, Max: store.MaxRoster, Players: make([]managerRosterPlayerJSON, len(ro.Players)),
	}
	if ro.Season != nil {
		out.Season = &managerSeasonJSON{ro.Season.ID, ro.Season.Name}
		f, err := a.store.SeasonCompetitionFormat(r.Context(), ro.Season.ID)
		if err != nil {
			return err
		}
		out.Format = "legacy"
		if f == league.FormatDACH2027 {
			out.Format = string(f)
		}
	}
	for i, p := range ro.Players {
		out.Players[i] = managerRosterPlayerJSON{
			ID: p.ID, Slug: p.Slug, Name: p.Name, Nickname: p.Nickname, Discord: p.Discord,
			PhotoURL: photoURL(store.Player{Slug: p.Slug, Photo: p.ImagePath}), PhotoConsent: p.PhotoConsent,
			Role: p.Role, Played: p.Played, CanRemove: !ro.Locked && !p.Played,
		}
	}
	writeJSON(w, out)
	return nil
}

// legacyRosterWrite refuses a change to the legacy roster in a dach2027
// season, whose roster only the /dach-roster endpoints keep.
func (a *API) legacyRosterWrite(r *http.Request) error {
	season, ok, err := a.store.CurrentSeason(r.Context())
	if err != nil || !ok {
		return err
	}
	f, err := a.store.SeasonCompetitionFormat(r.Context(), season.ID)
	if err != nil {
		return err
	}
	if f == league.FormatDACH2027 {
		return Conflict("In dieser Saison gilt der Kader nach dem Ligakonzept 2027.")
	}
	return nil
}

func (a *API) managerRoster(w http.ResponseWriter, r *http.Request) error {
	id, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	return a.writeManagerRoster(w, r, id)
}

func (a *API) managerRosterCandidates(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.managedTeam(r); err != nil {
		return err
	}
	return writeCandidates(w, r, a.store.RosterCandidates)
}

func writeCandidates(w http.ResponseWriter, r *http.Request, find func(ctx context.Context, q string) ([]store.RosterCandidate, error)) error {
	out := []rosterCandidateJSON{}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) >= minCandidateQuery {
		list, err := find(r.Context(), q)
		if err != nil {
			return err
		}
		for _, c := range list {
			cj := rosterCandidateJSON{ID: c.ID, Slug: c.Slug, Name: c.Name, Nickname: c.Nickname}
			if c.LastTeam != nil {
				cj.LastTeam = &teamRefJSON{c.LastTeam.Slug, c.LastTeam.Name}
			}
			out = append(out, cj)
		}
	}
	writeJSON(w, out)
	return nil
}

// rosterPlayerRequest is what a manager sends about a player: their details
// (not the slug) and their role.
type rosterPlayerRequest struct {
	Name     *string `json:"name"`
	Nickname *string `json:"nickname"`
	Discord  *string `json:"discord"`
	Role     *string `json:"role"`
}

func checkRosterRole(role *string) (string, error) {
	if role == nil || !rosterRoles[*role] {
		return "", BadRequest("Die Rolle ist Kapitän, Spieler oder Ersatz.").On("role")
	}
	return *role, nil
}

func (req rosterPlayerRequest) data() (store.RosterPlayerData, string, error) {
	var d store.RosterPlayerData
	if req.Name != nil {
		d.Name = strings.TrimSpace(*req.Name)
	}
	d.Nickname, d.Discord = optionalText(req.Nickname), optionalText(req.Discord)
	if err := checkPlayerDetails(d.Name, d.Nickname, d.Discord); err != nil {
		return d, "", err
	}
	role, err := checkRosterRole(req.Role)
	return d, role, err
}

func (a *API) managerCreateRosterPlayer(w http.ResponseWriter, r *http.Request) error {
	teamID, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	if err := a.legacyRosterWrite(r); err != nil {
		return err
	}
	var req rosterPlayerRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	d, role, err := req.data()
	if err != nil {
		return err
	}
	if _, err := a.store.CreateRosterPlayer(r.Context(), teamID, d, role, a.now(), &accountFrom(r).ID); err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}

func (a *API) managerAddRosterPlayer(w http.ResponseWriter, r *http.Request) error {
	teamID, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	if err := a.legacyRosterWrite(r); err != nil {
		return err
	}
	var req struct {
		Player *int64  `json:"player"`
		Role   *string `json:"role"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Player == nil {
		return BadRequest("Bitte wähle eine Person.").On("player")
	}
	role, err := checkRosterRole(req.Role)
	if err != nil {
		return err
	}
	err = a.store.AddRosterPlayer(r.Context(), teamID, *req.Player, role, a.now(), &accountFrom(r).ID)
	if errors.Is(err, store.ErrNoPlayer) {
		return NotFound("Keine solche Person.").On("player")
	}
	if err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}

func (a *API) rosterPlayer(r *http.Request) (teamID, playerID int64, err error) {
	if teamID, err = a.managedTeam(r); err != nil {
		return 0, 0, err
	}
	if playerID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil {
		return 0, 0, errNotOnRoster
	}
	return teamID, playerID, nil
}

func (a *API) managerUpdateRosterPlayer(w http.ResponseWriter, r *http.Request) error {
	teamID, playerID, err := a.rosterPlayer(r)
	if err != nil {
		return err
	}
	var req rosterPlayerRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	d, role, err := req.data()
	if err != nil {
		return err
	}
	if err := a.store.UpdateRosterPlayer(r.Context(), teamID, playerID, d, role, a.now(), &accountFrom(r).ID); err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}

func (a *API) managerRemoveRosterPlayer(w http.ResponseWriter, r *http.Request) error {
	teamID, playerID, err := a.rosterPlayer(r)
	if err != nil {
		return err
	}
	if err := a.legacyRosterWrite(r); err != nil {
		return err
	}
	if err := a.store.RemoveRosterPlayer(r.Context(), teamID, playerID, a.now(), &accountFrom(r).ID); err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}

func (a *API) managerUploadRosterPhoto(w http.ResponseWriter, r *http.Request) error {
	if a.dataDir == "" {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Uploads sind nicht eingerichtet."}
	}
	teamID, playerID, err := a.rosterPlayer(r)
	if err != nil {
		return err
	}
	ro, err := a.store.ManagerRoster(r.Context(), teamID, a.now())
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ro.Players, func(p store.RosterMember) bool { return p.ID == playerID }) {
		return errNotOnRoster
	}
	rel, err := a.saveImage(r, photoDir, fmt.Sprintf("manager photo upload for player %d", playerID))
	if err != nil {
		return err
	}
	if _, err := a.store.SetRosterPhoto(r.Context(), teamID, playerID, &rel, a.now(), &accountFrom(r).ID); err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}

func (a *API) managerDeleteRosterPhoto(w http.ResponseWriter, r *http.Request) error {
	teamID, playerID, err := a.rosterPlayer(r)
	if err != nil {
		return err
	}
	old, err := a.store.SetRosterPhoto(r.Context(), teamID, playerID, nil, a.now(), &accountFrom(r).ID)
	if err != nil {
		return rosterError(err)
	}
	if old != nil {
		a.removeUnusedPhoto(r.Context(), *old)
	}
	return a.writeManagerRoster(w, r, teamID)
}

// photoConsentRequest is the body of the photo-consent routes. Recording the
// consent needs both statements; withdrawing needs neither.
type photoConsentRequest struct {
	Consent bool `json:"consent"`
	Over16  bool `json:"over16"`
}

func decodePhotoConsent(r *http.Request) (bool, error) {
	var req photoConsentRequest
	if err := decodeBody(r, &req); err != nil {
		return false, err
	}
	if req.Consent && !req.Over16 {
		return false, BadRequest("Fotos zeigen wir nur von Personen ab 16 Jahren. Bitte bestätige das Alter.").On("over16")
	}
	return req.Consent, nil
}

func (a *API) managerRosterPhotoConsent(w http.ResponseWriter, r *http.Request) error {
	teamID, playerID, err := a.rosterPlayer(r)
	if err != nil {
		return err
	}
	consent, err := decodePhotoConsent(r)
	if err != nil {
		return err
	}
	if err := a.store.SetTeamPlayerPhotoConsent(r.Context(), teamID, playerID, consent, &accountFrom(r).ID, a.now()); err != nil {
		return rosterError(err)
	}
	return a.writeManagerRoster(w, r, teamID)
}
