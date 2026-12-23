package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/league"
	"inkwell/internal/roster"
	"inkwell/internal/store"
)

// Rosters of a dach2027 season (Ligakonzept 2027 §§2, 9) for the team's
// managers and admins. The season is always the current one and the acting
// account always the session's: nothing in a request picks either, so no
// request reaches the store's system path (by nil).

type dachMemberJSON struct {
	ID           int64   `json:"id"`
	MembershipID int64   `json:"membershipId"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	JoinedAt     string  `json:"joinedAt"`
	Effective    *int    `json:"effective"`
	Ruling       *string `json:"ruling"`
	LeftAt       *string `json:"leftAt"`
	PhotoURL     *string `json:"photoUrl"`
	PhotoConsent bool    `json:"photoConsent"`
	Voided       bool    `json:"voided"`
	// Null for a former player: it says what holds now, on their new team.
	Attested *bool `json:"attested"`
}

type dachRosterResponse struct {
	Season        managerSeasonJSON `json:"season"`
	Division      int               `json:"division"`
	Country       *string           `json:"country"`
	Min           int               `json:"min"`
	Max           int               `json:"max"`
	MaxAdditions  int               `json:"maxAdditions"`
	AdditionsUsed int               `json:"additionsUsed"`
	AdditionsLeft int               `json:"additionsLeft"`
	LastMatchday  int               `json:"lastMatchday"`
	Active        []dachMemberJSON  `json:"active"`
	Former        []dachMemberJSON  `json:"former"`
	Issues        []string          `json:"issues"`
	CanEdit       bool              `json:"canEdit"`
	CanSetCountry bool              `json:"canSetCountry"`
	// Only an admin attests a player's age apart from a registration.
	CanAttest bool `json:"canAttest"`
}

type dachCandidateJSON struct {
	rosterCandidateJSON
	Attested bool `json:"attested"`
}

// teamMember lets in any logged-in account: dachTeam decides, so that a
// deputy without the manager role reaches these routes and no others.
func (a *API) teamMember(h handlerFunc) http.Handler { return a.authed("", h) }

func (a *API) routeManagerDACHRoster() {
	const base = "/api/manager/team/{slug}/dach-roster"
	member := a.teamMember
	a.mux.Handle("GET "+base, member(a.managerDACHRoster))
	a.mux.Handle("GET "+base+"/candidates", member(a.managerDACHCandidates))
	a.mux.Handle("POST "+base+"/join", member(a.mutation(a.managerDACHJoin)))
	a.mux.Handle("POST "+base+"/players", member(a.mutation(a.managerDACHCreatePlayer)))
	a.mux.Handle("POST "+base+"/attest", member(a.mutation(a.managerDACHAttest)))
	a.mux.Handle("POST "+base+"/country", member(a.mutation(a.managerDACHCountry)))
	a.mux.Handle("POST "+base+"/{id}/leave", member(a.mutation(a.managerDACHLeave)))
	a.mux.Handle("POST "+base+"/{id}/photo", member(a.upload(a.managerDACHUploadPhoto)))
	a.mux.Handle("POST "+base+"/{id}/photo/delete", member(a.mutation(a.managerDACHDeletePhoto)))
	a.mux.Handle("POST "+base+"/{id}/photo-consent", member(a.mutation(a.managerDACHPhotoConsent)))
}

var errNotDACHSeason = Conflict("Die laufende Saison spielt nicht nach dem Ligakonzept 2027.")

func dachRosterError(err error) error {
	switch {
	case errors.Is(err, store.ErrDeputyRemoval):
		return stakeholderError(err)
	case errors.Is(err, roster.ErrTransferNeedsOfficial):
		return Forbidden("Wechsel aus einem Team der anderen Liga trägt nur die Ligaleitung ein, auch wenn das alte Team die Person schon ausgetragen hat.").On("player")
	case errors.Is(err, roster.ErrForbidden):
		return Forbidden("Dafür fehlt dir die Berechtigung für dieses Team.")
	case errors.Is(err, store.ErrNotDACHSeason):
		return errNotDACHSeason
	case errors.Is(err, store.ErrTeamNotEntered):
		return Conflict("Das Team spielt in dieser Saison nicht mit.")
	case errors.Is(err, store.ErrNoRoster):
		return errNotOnRoster
	case errors.Is(err, store.ErrNoPlayer):
		return NotFound("Keine solche Person.").On("player")
	case errors.Is(err, store.ErrPlayerErased):
		return Conflict("Diese Person wurde gelöscht.").On("player")
	case errors.Is(err, roster.ErrNotAttested):
		return Conflict("Für diese Person ist nicht bestätigt, dass sie mindestens 13 Jahre alt ist (Ligakonzept §2).").On("attestMinAge")
	case errors.Is(err, roster.ErrRosterFull):
		return Conflict(fmt.Sprintf("Der Kader ist voll (höchstens %d, §9): Nenne eine Person, die im selben Zug geht.", roster.DACH2027.MaxPlayers)).On("departing")
	case errors.Is(err, roster.ErrAdditionsExhausted):
		return Conflict(fmt.Sprintf("Das Team hat seine %d Nachnominierungen dieser Saison verbraucht (§9).", roster.DACH2027.MaxAdditions))
	case errors.Is(err, roster.ErrSameDivision):
		return Conflict("Während der Saison wechselt eine Person nur in ein Team der anderen Liga (§9).").On("player")
	case errors.Is(err, roster.ErrAlreadyOnTeam):
		return Conflict("Diese Person steht schon im Kader.").On("player")
	case errors.Is(err, roster.ErrOnOtherRoster):
		return Conflict("Diese Person steht im Kader eines anderen Teams; dort muss sie zuerst ausgetragen werden.").On("player")
	case errors.Is(err, roster.ErrUnknownCountry):
		return BadRequest("Das Land ist Deutschland, Österreich oder die Schweiz.").On("country")
	case errors.Is(err, roster.ErrPolicyUndefined):
		return Conflict("Das Ligakonzept regelt diesen Fall nicht. Bitte wende dich an die Ligaleitung.")
	}
	return stakeholderError(err)
}

var errNoTeamAccess = Forbidden("Dafür fehlt deinem Konto die Berechtigung.")

// dachTeam is the current dach2027 season and the team in the path, if the
// account manages the team or its deputy grant there counts.
func (a *API) dachTeam(r *http.Request) (seasonID, teamID int64, err error) {
	seasonID, teamID, _, err = a.dachTeamAccess(r)
	return seasonID, teamID, err
}

// dachTeamAccess is dachTeam that also says whether the account comes in
// only as the team's deputy. Whoever may not open the team is answered as
// before deputies came in: not found for a manager, forbidden otherwise.
func (a *API) dachTeamAccess(r *http.Request) (seasonID, teamID int64, deputyOnly bool, err error) {
	acc := accountFrom(r)
	isManager := acc.HasRole("manager") || acc.HasRole("admin")
	denied := errNoTeamAccess
	if isManager {
		denied = errTeamNotFound
	}
	if teamID, err = a.store.TeamID(r.Context(), r.PathValue("slug")); errors.Is(err, store.ErrNoTeam) {
		return 0, 0, false, denied
	} else if err != nil {
		return 0, 0, false, err
	}
	managing := acc.HasRole("admin")
	if !managing && acc.HasRole("manager") {
		if managing, err = a.store.ManagesTeam(r.Context(), acc.ID, teamID); err != nil {
			return 0, 0, false, err
		}
	}
	season, ok, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return 0, 0, false, err
	}
	var f league.CompetitionFormat
	if ok {
		if f, err = a.store.SeasonCompetitionFormat(r.Context(), season.ID); err != nil {
			return 0, 0, false, err
		}
	}
	switch {
	case managing && !ok:
		return 0, 0, false, NotFound("Gerade läuft keine Saison.")
	case managing && f != league.FormatDACH2027:
		return 0, 0, false, errNotDACHSeason
	case managing:
		return season.ID, teamID, false, nil
	case !ok || f != league.FormatDACH2027:
		return 0, 0, false, denied
	}
	actor, err := a.store.DACHActor(r.Context(), acc.ID, season.ID, teamID, a.now())
	if err != nil {
		return 0, 0, false, err
	}
	if !actor.DeputyActive {
		return 0, 0, false, denied
	}
	return season.ID, teamID, true, nil
}

func dachMembers(in []store.DACHMember) []dachMemberJSON {
	out := make([]dachMemberJSON, len(in))
	for i, m := range in {
		out[i] = dachMemberJSON{
			ID: m.PlayerID, MembershipID: m.MembershipID, Slug: m.Slug, Name: m.Name, Kind: string(m.Kind),
			JoinedAt: m.JoinedAt, Effective: m.Effective, Ruling: m.Ruling, LeftAt: m.LeftAt,
			PhotoURL: photoURL(store.Player{Slug: m.Slug, Photo: m.ImagePath}), PhotoConsent: m.PhotoConsent, Voided: m.Voided,
		}
		if m.LeftAt == nil {
			out[i].Attested = &m.Attested
		}
	}
	return out
}

func (a *API) writeDACHRoster(w http.ResponseWriter, r *http.Request, seasonID, teamID int64) error {
	ro, err := a.store.DACHRoster(r.Context(), seasonID, teamID)
	if err != nil {
		return dachRosterError(err)
	}
	season, _, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return err
	}
	actor, err := a.store.DACHActor(r.Context(), accountFrom(r).ID, seasonID, teamID, a.now())
	if err != nil {
		return dachRosterError(err)
	}
	out := dachRosterResponse{
		Season: managerSeasonJSON{season.ID, season.Name}, Division: ro.Division, Country: ro.Country,
		Min: roster.DACH2027.MinPlayers, Max: roster.DACH2027.MaxPlayers, MaxAdditions: roster.DACH2027.MaxAdditions,
		AdditionsUsed: ro.AdditionsUsed, AdditionsLeft: ro.AdditionsLeft, LastMatchday: ro.LastMatchday,
		Active: dachMembers(ro.Active), Former: dachMembers(ro.Former), Issues: make([]string, len(ro.Issues)),
		CanEdit: actor.Can(roster.PermRoster), CanSetCountry: actor.CanAppointDeputies(), CanAttest: actor.Admin,
	}
	for i, is := range ro.Issues {
		out.Issues[i] = string(is)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) managerDACHRoster(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHCandidates(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, deputyOnly, err := a.dachTeamAccess(r)
	if err != nil {
		return err
	}
	if deputyOnly {
		if err := a.store.AuthorizeDACH(r.Context(), accountFrom(r).ID, seasonID, teamID, roster.PermRoster, a.now()); err != nil {
			return dachRosterError(err)
		}
	}
	out := []dachCandidateJSON{}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) >= minCandidateQuery {
		list, err := a.store.DACHCandidates(r.Context(), seasonID, q)
		if err != nil {
			return dachRosterError(err)
		}
		for _, c := range list {
			cj := dachCandidateJSON{rosterCandidateJSON{ID: c.ID, Slug: c.Slug, Name: c.Name, Nickname: c.Nickname}, c.Attested}
			if c.LastTeam != nil {
				cj.LastTeam = &teamRefJSON{c.LastTeam.Slug, c.LastTeam.Name}
			}
			out = append(out, cj)
		}
	}
	writeJSON(w, out)
	return nil
}

type dachJoinRequest struct {
	Departing    *int64 `json:"departing"`
	AttestMinAge bool   `json:"attestMinAge"`
}

func (req dachJoinRequest) join(seasonID, teamID int64) store.DACHJoin {
	return store.DACHJoin{SeasonID: seasonID, TeamID: teamID, Departing: req.Departing, AttestMinAge: req.AttestMinAge}
}

func (a *API) managerDACHJoin(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		dachJoinRequest
		Player *int64 `json:"player"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Player == nil {
		return BadRequest("Bitte wähle eine Person.").On("player")
	}
	j := req.join(seasonID, teamID)
	j.PlayerID = *req.Player
	if _, err := a.store.JoinDACHRoster(r.Context(), j, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHCreatePlayer(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		dachJoinRequest
		Name     *string `json:"name"`
		Nickname *string `json:"nickname"`
		Discord  *string `json:"discord"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	var d store.RosterPlayerData
	if req.Name != nil {
		d.Name = strings.TrimSpace(*req.Name)
	}
	d.Nickname, d.Discord = optionalText(req.Nickname), optionalText(req.Discord)
	if err := checkPlayerDetails(d.Name, d.Nickname, d.Discord); err != nil {
		return err
	}
	if _, _, err := a.store.CreateDACHPlayer(r.Context(), req.join(seasonID, teamID), d, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHLeave(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	playerID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errNotOnRoster
	}
	if err := a.store.LeaveDACHRoster(r.Context(), seasonID, teamID, playerID, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHAttest(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		Player *int64 `json:"player"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Player == nil {
		return BadRequest("Bitte wähle eine Person.").On("player")
	}
	if err := a.store.AttestMinimumAge(r.Context(), seasonID, teamID, *req.Player, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHCountry(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, err := a.dachTeam(r)
	if err != nil {
		return err
	}
	var req struct {
		Country string `json:"country"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetTeamCountry(r.Context(), seasonID, teamID, roster.Country(req.Country), &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

// dachPhotoPlayer is the player whose photo the request is about, if the
// account may edit the team's roster.
func (a *API) dachPhotoPlayer(r *http.Request) (seasonID, teamID, playerID int64, err error) {
	if seasonID, teamID, err = a.dachTeam(r); err != nil {
		return 0, 0, 0, err
	}
	if playerID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil {
		return 0, 0, 0, errNotOnRoster
	}
	actor, err := a.store.DACHActor(r.Context(), accountFrom(r).ID, seasonID, teamID, a.now())
	if err != nil {
		return 0, 0, 0, dachRosterError(err)
	}
	if !actor.Can(roster.PermRoster) {
		return 0, 0, 0, errNoTeamAccess
	}
	return seasonID, teamID, playerID, nil
}

func (a *API) managerDACHPhotoConsent(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, playerID, err := a.dachPhotoPlayer(r)
	if err != nil {
		return err
	}
	consent, err := decodePhotoConsent(r)
	if err != nil {
		return err
	}
	if err := a.store.SetDACHPlayerPhotoConsent(r.Context(), seasonID, teamID, playerID, consent, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHUploadPhoto(w http.ResponseWriter, r *http.Request) error {
	if a.dataDir == "" {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Uploads sind nicht eingerichtet."}
	}
	seasonID, teamID, playerID, err := a.dachPhotoPlayer(r)
	if err != nil {
		return err
	}
	ro, err := a.store.DACHRoster(r.Context(), seasonID, teamID)
	if err != nil {
		return dachRosterError(err)
	}
	if !slices.ContainsFunc(ro.Active, func(m store.DACHMember) bool { return m.PlayerID == playerID }) {
		return errNotOnRoster
	}
	rel, err := a.saveImage(r, photoDir, fmt.Sprintf("manager photo upload for player %d", playerID))
	if err != nil {
		return err
	}
	if _, err := a.store.SetDACHPlayerPhoto(r.Context(), seasonID, teamID, playerID, &rel, &accountFrom(r).ID, a.now()); err != nil {
		return dachRosterError(err)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}

func (a *API) managerDACHDeletePhoto(w http.ResponseWriter, r *http.Request) error {
	seasonID, teamID, playerID, err := a.dachPhotoPlayer(r)
	if err != nil {
		return err
	}
	old, err := a.store.SetDACHPlayerPhoto(r.Context(), seasonID, teamID, playerID, nil, &accountFrom(r).ID, a.now())
	if err != nil {
		return dachRosterError(err)
	}
	if old != nil {
		a.removeUnusedPhoto(r.Context(), *old)
	}
	return a.writeDACHRoster(w, r, seasonID, teamID)
}
