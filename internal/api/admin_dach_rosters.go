package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/league"
	"inkwell/internal/roster"
	"inkwell/internal/store"
)

// The league officials' roster desk for dach2027 seasons (/admin/kader):
// every transfer (§9) goes through here, stints between windows get their
// eligibility ruling, and teams that dropped below six players are listed
// for review without blocking play. Both rules are provisional decisions
// awaiting the league council (docs/season-4.md).

func (a *API) routeAdminDACHRosters(admin func(handlerFunc) http.Handler) {
	const base = "/api/admin/dach-rosters"
	a.mux.Handle("GET "+base, admin(a.adminDACHRosters))
	a.mux.Handle("GET "+base+"/candidates", admin(a.adminDACHTransferCandidates))
	a.mux.Handle("POST "+base+"/transfers", admin(a.mutation(a.adminDACHTransfer)))
	a.mux.Handle("POST "+base+"/memberships/{id}/ruling", admin(a.mutation(a.adminDACHRuling)))
	a.mux.Handle("POST "+base+"/memberships/{id}/start", admin(a.mutation(a.adminDACHCorrectStart)))
	a.mux.Handle("POST "+base+"/memberships/{id}/void", admin(a.mutation(a.adminDACHVoid)))
	a.mux.Handle("POST "+base+"/players/{id}/attest", admin(a.mutation(a.adminDACHAttest)))
	a.mux.Handle("POST "+base+"/players/{id}/attest/withdraw", admin(a.mutation(a.adminDACHWithdrawAttestation)))
}

// Stakeholder decisions this page applies that the council hasn't sanctioned.
var dachRosterProvisional = []string{"transfer_authority", "departure_below_six"}

const maxRulingLength = 500

type adminDACHTeamJSON struct {
	Slug          string   `json:"slug"`
	Name          string   `json:"name"`
	Division      int      `json:"division"`
	Country       *string  `json:"country"`
	Active        int      `json:"active"`
	Eligible      int      `json:"eligible"`
	AdditionsUsed int      `json:"additionsUsed"`
	AdditionsLeft int      `json:"additionsLeft"`
	Managers      int      `json:"managers"`
	Issues        []string `json:"issues"`
	Review        bool     `json:"review"`
	LastDeparture *string  `json:"lastDeparture"`
	// The active players, for the departure a full receiving roster needs and
	// the missing attestations.
	Players []adminDACHPlayerJSON `json:"players"`
}

type adminDACHPlayerJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Attested bool   `json:"attested"`
}

type adminDACHPendingJSON struct {
	Team   teamRefJSON    `json:"team"`
	Member dachMemberJSON `json:"member"`
}

type adminDACHChangeJSON struct {
	MembershipID int64        `json:"membershipId"`
	Kind         string       `json:"kind"`
	Player       teamRefJSON  `json:"player"`
	From         *teamRefJSON `json:"from"`
	To           teamRefJSON  `json:"to"`
	JoinedAt     string       `json:"joinedAt"`
	Effective    *int         `json:"effective"`
	Earliest     int          `json:"earliest"`
	Ruling       *string      `json:"ruling"`
	LeftAt       *string      `json:"leftAt"`
	By           *string      `json:"by"`
	VoidedAt     *string      `json:"voidedAt"`
	VoidReason   *string      `json:"voidReason"`
}

type adminDACHRostersResponse struct {
	Seasons      []transitionSeasonJSON `json:"seasons"`
	Season       *int64                 `json:"season"`
	Provisional  []string               `json:"provisional"`
	Min          int                    `json:"min"`
	Max          int                    `json:"max"`
	MaxAdditions int                    `json:"maxAdditions"`
	MinEligible  int                    `json:"minEligible"`
	NextSlot     int                    `json:"nextSlot"`
	LastMatchday int                    `json:"lastMatchday"`
	Teams        []adminDACHTeamJSON    `json:"teams"`
	Pending      []adminDACHPendingJSON `json:"pending"`
	Changes      []adminDACHChangeJSON  `json:"changes"`
}

type adminDACHCandidateJSON struct {
	ID       int64       `json:"id"`
	Slug     string      `json:"slug"`
	Name     string      `json:"name"`
	Nickname *string     `json:"nickname"`
	Attested bool        `json:"attested"`
	Team     teamRefJSON `json:"team"`
	Division int         `json:"division"`
	Active   bool        `json:"active"`
	Voided   bool        `json:"voided"`
}

func dachSlotName(slot, last int) string {
	switch {
	case slot == roster.Preseason:
		return "Relegation"
	case slot > last:
		return "Finalrunde"
	}
	return fmt.Sprintf("Spieltag %d", slot)
}

func adminDACHError(err error) error {
	var early *store.SlotTooEarlyError
	var used *store.StintInUseError
	switch {
	case errors.As(err, &early):
		return Conflict(fmt.Sprintf("Nach dem Tag der Meldung ist der früheste Beginn: %s (§9). Verlegte Spiele früherer Spieltage zählen nicht.",
			dachSlotName(early.Earliest, early.LastMatchday))).On("slot")
	case errors.As(err, &used) && used.Played:
		return Conflict(fmt.Sprintf("Die Person hat für das Team schon gespielt (%s). War das falsch, berichtige zuerst das Ergebnis.", dachSlotName(used.Slot, used.LastMatchday)))
	case errors.As(err, &used):
		return Conflict(fmt.Sprintf("Die Person steht in einer Aufstellung des Teams (%s). Ersetze sie dort zuerst.", dachSlotName(used.Slot, used.LastMatchday)))
	case errors.Is(err, store.ErrNoTransfer):
		return Conflict("Diese Person stand in dieser Saison in keinem Kader. Eine Erstmeldung oder Nachnominierung trägt das Team selbst ein.").On("player")
	case errors.Is(err, store.ErrInitialMembership):
		return Conflict("Die Person gehört zum Erstkader. Der gilt ab Saisonstart und verbraucht keine Nachnominierung.")
	case errors.Is(err, store.ErrMembershipVoided):
		return Conflict("Diese Meldung ist schon zurückgenommen.")
	case errors.Is(err, store.ErrLaterTransfer):
		return Conflict("Die Person hat von diesem Team aus noch einmal gewechselt. Nimm zuerst den späteren Wechsel zurück.")
	case errors.Is(err, store.ErrSlotUnchanged):
		return Conflict("Die Meldung gilt schon ab diesem Spieltag.").On("slot")
	case errors.Is(err, store.ErrNoTeam):
		return NotFound("Kein solches Team.").On("team")
	case errors.Is(err, store.ErrNoMembership):
		return NotFound("Keine solche Kadermeldung.")
	case errors.Is(err, store.ErrAlreadyRuled):
		return Conflict("Für diese Meldung steht der erste Spieltag schon fest.")
	case errors.Is(err, store.ErrBadSlot):
		return BadRequest("Diesen Spieltag gibt es in der Saison nicht.").On("slot")
	}
	return dachRosterError(err)
}

// dachSeasons lists the dach2027 seasons and picks one: want if given, else
// the current season if it plays dach2027, else the latest that does.
func (a *API) dachSeasons(r *http.Request, want string) ([]transitionSeasonJSON, *int64, error) {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := []transitionSeasonJSON{}
	var pick *int64
	for _, se := range seasons {
		f, err := a.store.SeasonCompetitionFormat(ctx, se.ID)
		if err != nil {
			return nil, nil, err
		}
		if f != league.FormatDACH2027 {
			continue
		}
		out = append(out, transitionSeasonJSON{se.ID, se.Name, se.Current, string(f)})
		if pick == nil || se.Current {
			pick = &out[len(out)-1].ID
		}
	}
	if want != "" {
		id, err := strconv.ParseInt(want, 10, 64)
		if err != nil {
			return nil, nil, BadRequest("Ungültige Saison.").On("season")
		}
		found := false
		for _, se := range out {
			found = found || se.ID == id
		}
		if !found {
			return nil, nil, errNotDACHSeason.On("season")
		}
		pick = &id
	}
	return out, pick, nil
}

func (a *API) writeAdminDACHRosters(w http.ResponseWriter, r *http.Request, want string) error {
	seasons, season, err := a.dachSeasons(r, want)
	if err != nil {
		return err
	}
	resp := adminDACHRostersResponse{
		Seasons: seasons, Season: season, Provisional: dachRosterProvisional,
		Min: roster.DACH2027.MinPlayers, Max: roster.DACH2027.MaxPlayers, MaxAdditions: roster.DACH2027.MaxAdditions,
		MinEligible: league.DuelTables,
		Teams:       []adminDACHTeamJSON{}, Pending: []adminDACHPendingJSON{}, Changes: []adminDACHChangeJSON{},
	}
	if season == nil {
		writeJSON(w, resp)
		return nil
	}
	ov, err := a.store.DACHRosterOverview(r.Context(), *season, a.now())
	if err != nil {
		return adminDACHError(err)
	}
	resp.NextSlot, resp.LastMatchday = ov.NextSlot, ov.LastMatchday
	for _, t := range ov.Teams {
		tj := adminDACHTeamJSON{
			Slug: t.Team.Slug, Name: t.Team.Name, Division: t.Division, Country: t.Roster.Country,
			Active: len(t.Roster.Active), Eligible: t.Eligible, AdditionsUsed: t.Roster.AdditionsUsed,
			AdditionsLeft: t.Roster.AdditionsLeft, Managers: t.Roster.Managers, Issues: []string{},
			LastDeparture: t.LastDeparture, Players: []adminDACHPlayerJSON{},
		}
		for _, m := range t.Roster.Active {
			tj.Players = append(tj.Players, adminDACHPlayerJSON{m.PlayerID, m.Name, m.Attested})
		}
		for _, is := range t.Roster.Issues {
			tj.Issues = append(tj.Issues, string(is))
			tj.Review = tj.Review || is == roster.IssueBelowMinimumReview
		}
		resp.Teams = append(resp.Teams, tj)
	}
	for _, p := range ov.Pending {
		resp.Pending = append(resp.Pending, adminDACHPendingJSON{teamRefJSON{p.Team.Slug, p.Team.Name}, dachMembers([]store.DACHMember{p.Member})[0]})
	}
	for _, c := range ov.Changes {
		cj := adminDACHChangeJSON{
			MembershipID: c.MembershipID, Kind: string(c.Kind), Player: teamRefJSON{c.Player.Slug, c.Player.Name}, To: teamRefJSON{c.To.Slug, c.To.Name},
			JoinedAt: c.JoinedAt, Effective: c.Effective, Earliest: c.Earliest, Ruling: c.Ruling, LeftAt: c.LeftAt, By: c.By,
			VoidedAt: c.VoidedAt, VoidReason: c.VoidReason,
		}
		if c.From.ID != 0 {
			cj.From = &teamRefJSON{c.From.Slug, c.From.Name}
		}
		resp.Changes = append(resp.Changes, cj)
	}
	writeJSON(w, resp)
	return nil
}

func (a *API) adminDACHRosters(w http.ResponseWriter, r *http.Request) error {
	return a.writeAdminDACHRosters(w, r, r.URL.Query().Get("season"))
}

func (a *API) adminDACHTransferCandidates(w http.ResponseWriter, r *http.Request) error {
	_, season, err := a.dachSeasons(r, r.URL.Query().Get("season"))
	if err != nil {
		return err
	}
	out := []adminDACHCandidateJSON{}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if season != nil && utf8.RuneCountInString(q) >= minCandidateQuery {
		list, err := a.store.DACHTransferCandidates(r.Context(), *season, q)
		if err != nil {
			return adminDACHError(err)
		}
		for _, c := range list {
			out = append(out, adminDACHCandidateJSON{c.ID, c.Slug, c.Name, c.Nickname, c.Attested, teamRefJSON{c.Team.Slug, c.Team.Name}, c.Division, c.Active, c.Voided})
		}
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminDACHTransfer(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season       *int64 `json:"season"`
		Player       *int64 `json:"player"`
		Team         string `json:"team"`
		Departing    *int64 `json:"departing"`
		AttestMinAge bool   `json:"attestMinAge"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Season == nil {
		return BadRequest("Bitte wähle eine Saison.").On("season")
	}
	if req.Player == nil {
		return BadRequest("Bitte wähle eine Person.").On("player")
	}
	if req.Team == "" {
		return BadRequest("Bitte wähle das aufnehmende Team.").On("team")
	}
	ctx := r.Context()
	seasonParam := strconv.FormatInt(*req.Season, 10)
	if _, _, err := a.dachSeasons(r, seasonParam); err != nil {
		return err
	}
	teamID, err := a.store.TeamID(ctx, req.Team)
	if err != nil {
		return adminDACHError(err)
	}
	// Only a player with a stint on another team this season transfers;
	// anyone else is an ordinary registration the team makes itself.
	stint, err := a.store.DACHLatestStint(ctx, *req.Season, *req.Player)
	if errors.Is(err, store.ErrNoRoster) {
		return adminDACHError(store.ErrNoTransfer)
	}
	if err != nil {
		return adminDACHError(err)
	}
	if stint.Team.ID == teamID {
		if stint.Active {
			return adminDACHError(roster.ErrAlreadyOnTeam)
		}
		return Conflict("Die Person kehrt in ihr bisheriges Team zurück. Das ist kein Wechsel; das Team trägt sie selbst wieder ein.").On("team")
	}
	j := store.DACHJoin{SeasonID: *req.Season, TeamID: teamID, PlayerID: *req.Player, Departing: req.Departing, AttestMinAge: req.AttestMinAge, Transfer: true}
	if _, err := a.store.JoinDACHRoster(ctx, j, &accountFrom(r).ID, a.now()); err != nil {
		return adminDACHError(err)
	}
	return a.writeAdminDACHRosters(w, r, seasonParam)
}

func (a *API) adminDACHRuling(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return adminDACHError(store.ErrNoMembership)
	}
	var req struct {
		Season *int64 `json:"season"`
		Slot   *int   `json:"slot"`
		Ruling string `json:"ruling"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Season == nil {
		return BadRequest("Bitte wähle eine Saison.").On("season")
	}
	if req.Slot == nil {
		return BadRequest("Bitte wähle den ersten Spieltag.").On("slot")
	}
	ruling := strings.TrimSpace(req.Ruling)
	if ruling == "" || utf8.RuneCountInString(ruling) > maxRulingLength {
		return BadRequest("Bitte begründe die Entscheidung (höchstens 500 Zeichen).").On("ruling")
	}
	seasonParam := strconv.FormatInt(*req.Season, 10)
	if _, _, err := a.dachSeasons(r, seasonParam); err != nil {
		return err
	}
	if err := a.store.RuleDACHEffective(r.Context(), id, *req.Slot, ruling, &accountFrom(r).ID, a.now()); err != nil {
		return adminDACHError(err)
	}
	return a.writeAdminDACHRosters(w, r, seasonParam)
}

func correctionReason(s string) (string, error) {
	reason := strings.TrimSpace(s)
	if reason == "" || utf8.RuneCountInString(reason) > maxRulingLength {
		return "", BadRequest("Bitte gib einen Grund an (höchstens 500 Zeichen).").On("reason")
	}
	return reason, nil
}

func (a *API) adminDACHCorrectStart(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season *int64 `json:"season"`
		Slot   *int   `json:"slot"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Slot == nil {
		return BadRequest("Bitte wähle den ersten Spieltag.").On("slot")
	}
	reason, err := correctionReason(req.Reason)
	if err != nil {
		return err
	}
	return a.correctMembership(w, r, req.Season, func(id int64) error {
		return a.store.CorrectDACHStart(r.Context(), id, *req.Slot, reason, &accountFrom(r).ID, a.now())
	})
}

func (a *API) adminDACHVoid(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season *int64 `json:"season"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	reason, err := correctionReason(req.Reason)
	if err != nil {
		return err
	}
	return a.correctMembership(w, r, req.Season, func(id int64) error {
		return a.store.VoidDACHAddition(r.Context(), id, reason, &accountFrom(r).ID, a.now())
	})
}

func (a *API) correctMembership(w http.ResponseWriter, r *http.Request, season *int64, correct func(id int64) error) error {
	if season == nil {
		return BadRequest("Bitte wähle eine Saison.").On("season")
	}
	seasonParam := strconv.FormatInt(*season, 10)
	if _, _, err := a.dachSeasons(r, seasonParam); err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return adminDACHError(store.ErrNoMembership)
	}
	if err := correct(id); err != nil {
		return adminDACHError(err)
	}
	return a.writeAdminDACHRosters(w, r, seasonParam)
}

// adminDACHAttest records a new attestation, for instance after a withdrawal.
func (a *API) adminDACHAttest(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season *int64 `json:"season"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	return a.changeAttestation(w, r, req.Season, func(stint store.DACHTransferCandidate) error {
		return a.store.AttestMinimumAge(r.Context(), *req.Season, stint.Team.ID, stint.ID, &accountFrom(r).ID, a.now())
	})
}

func (a *API) adminDACHWithdrawAttestation(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Season *int64 `json:"season"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	reason, err := correctionReason(req.Reason)
	if err != nil {
		return err
	}
	return a.changeAttestation(w, r, req.Season, func(stint store.DACHTransferCandidate) error {
		return a.store.WithdrawAttestation(r.Context(), *req.Season, stint.Team.ID, stint.ID, reason, &accountFrom(r).ID, a.now())
	})
}

func (a *API) changeAttestation(w http.ResponseWriter, r *http.Request, season *int64, change func(store.DACHTransferCandidate) error) error {
	if season == nil {
		return BadRequest("Bitte wähle eine Saison.").On("season")
	}
	seasonParam := strconv.FormatInt(*season, 10)
	if _, _, err := a.dachSeasons(r, seasonParam); err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return adminDACHError(store.ErrNoPlayer)
	}
	stint, err := a.store.DACHLatestStint(r.Context(), *season, id)
	if err != nil {
		return adminDACHError(err)
	}
	if err := change(stint); err != nil {
		return adminDACHError(err)
	}
	return a.writeAdminDACHRosters(w, r, seasonParam)
}
