package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
	"inkwell/internal/swiss"
)

// /admin/qualifikation: the qualifier tournaments, their registrations, and
// running one: check-in, rounds, the timer, pairings, results and drops.

func (a *API) routeAdminQuali(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/quali", admin(a.adminTournaments))
	a.mux.Handle("POST /api/admin/quali", admin(a.mutation(a.adminCreateTournament)))
	a.mux.Handle("GET /api/admin/quali/{id}", admin(a.adminTournament))
	a.mux.Handle("POST /api/admin/quali/{id}", admin(a.mutation(a.adminUpdateTournament)))
	a.mux.Handle("POST /api/admin/quali/{id}/delete", admin(a.mutation(a.adminDeleteTournament)))
	a.mux.Handle("POST /api/admin/quali/{id}/rounds", admin(a.mutation(a.adminStartRound)))
	a.mux.Handle("POST /api/admin/quali/{id}/timer", admin(a.mutation(a.adminRoundTimer)))
	a.mux.Handle("POST /api/admin/quali/{id}/pairings", admin(a.mutation(a.adminReplacePairings)))
	a.mux.Handle("POST /api/admin/quali/{id}/finish", admin(a.mutation(a.adminFinishTournament)))
	a.mux.Handle("POST /api/admin/quali/{id}/rating-season", admin(a.mutation(a.adminSetRatingSeason)))
	a.mux.Handle("POST /api/admin/quali/registrations/{id}/approve", admin(a.mutation(a.adminApproveRegistration)))
	a.mux.Handle("POST /api/admin/quali/registrations/{id}/decline", admin(a.mutation(a.adminDeclineRegistration)))
	a.mux.Handle("POST /api/admin/quali/participants/{id}/checkin", admin(a.mutation(a.adminCheckIn)))
	a.mux.Handle("POST /api/admin/quali/participants/{id}/drop", admin(a.mutation(a.adminDrop)))
	a.mux.Handle("POST /api/admin/quali/pairings/{id}/result", admin(a.mutation(a.adminPairingResult)))
}

type adminTournamentJSON struct {
	ID                int64   `json:"id"`
	Slug              string  `json:"slug"`
	Name              string  `json:"name"`
	SeasonID          *int64  `json:"seasonId"`
	SeasonName        *string `json:"seasonName"`
	RatingSeasonID    *int64  `json:"ratingSeasonId"`
	RatingSeasonName  *string `json:"ratingSeasonName"`
	Format            string  `json:"format"`
	StartsAt          *string `json:"startsAt"`
	RegistrationUntil *string `json:"registrationUntil"`
	RegistrationOpen  bool    `json:"registrationOpen"`
	Public            bool    `json:"public"`
	RoundsTotal       int     `json:"roundsTotal"`
	RoundMinutes      int     `json:"roundMinutes"`
	Info              string  `json:"info"`
	Status            string  `json:"status"`
	CurrentRound      int     `json:"currentRound"`
	Participants      int     `json:"participants"`
	Pending           int     `json:"pending"`
	CreatedAt         string  `json:"createdAt"`
	FinishedAt        *string `json:"finishedAt"`
}

func toAdminTournament(t store.Tournament) adminTournamentJSON {
	return adminTournamentJSON{
		ID: t.ID, Slug: t.Slug, Name: t.Name, SeasonID: t.SeasonID, SeasonName: t.SeasonName,
		RatingSeasonID: t.RatingSeasonID, RatingSeasonName: t.RatingSeasonName, Format: t.Format, StartsAt: t.StartsAt,
		RegistrationUntil: t.RegistrationUntil, RegistrationOpen: t.RegistrationOpen, Public: t.Public,
		RoundsTotal: t.RoundsTotal, RoundMinutes: t.RoundMinutes, Info: deref(t.Info), Status: t.Status,
		CurrentRound: t.CurrentRound, Participants: t.Participants, Pending: t.Pending, CreatedAt: t.CreatedAt,
		FinishedAt: t.FinishedAt,
	}
}

type adminParticipantJSON struct {
	ID           int64       `json:"id"`
	Team         teamRefJSON `json:"team"`
	Seed         int         `json:"seed"`
	CheckedInAt  *string     `json:"checkedInAt"`
	DroppedAt    *string     `json:"droppedAt"`
	DroppedAfter *int        `json:"droppedAfter"`
	Players      int         `json:"players"`
	Decks        int         `json:"decks"`
}

type reportJSON struct {
	GamesA          int    `json:"gamesA"`
	GamesB          int    `json:"gamesB"`
	IntentionalDraw bool   `json:"intentionalDraw"`
	At              string `json:"at"`
}

func toReport(r *store.TReport) *reportJSON {
	if r == nil {
		return nil
	}
	return &reportJSON{r.GamesA, r.GamesB, r.IntentionalDraw, r.At}
}

type adminPairingJSON struct {
	pairingJSON
	ReportA *reportJSON `json:"reportA"`
	ReportB *reportJSON `json:"reportB"`
}

type adminRoundJSON struct {
	Round       int                `json:"round"`
	Status      string             `json:"status"`
	StartedAt   string             `json:"startedAt"`
	TimerEndsAt *string            `json:"timerEndsAt"`
	Pairings    []adminPairingJSON `json:"pairings"`
}

type registrationPlayerJSON struct {
	Name     string  `json:"name"`
	Nickname *string `json:"nickname"`
}

type adminRegistrationJSON struct {
	ID          int64                    `json:"id"`
	TeamName    string                   `json:"teamName"`
	Email       *string                  `json:"email"`
	ManagerName *string                  `json:"managerName"`
	Discord     *string                  `json:"discord"`
	Players     []registrationPlayerJSON `json:"players"`
	Status      string                   `json:"status"`
	CreatedAt   string                   `json:"createdAt"`
	DecidedAt   *string                  `json:"decidedAt"`
	Team        *teamRefJSON             `json:"team"`
}

type adminTournamentDetailJSON struct {
	Tournament    adminTournamentJSON     `json:"tournament"`
	Participants  []adminParticipantJSON  `json:"participants"`
	Rounds        []adminRoundJSON        `json:"rounds"`
	Standings     []standingJSON          `json:"standings"`
	Registrations []adminRegistrationJSON `json:"registrations"`
	Rating        adminRatingJSON         `json:"rating"`
	Conflicts     int                     `json:"conflicts"`
	// Whether the next round can be paired now, and why not.
	CanStartRound bool    `json:"canStartRound"`
	Blocked       *string `json:"blocked"`
	CanFinish     bool    `json:"canFinish"`
}

const (
	blockedOpen     = "open"
	blockedAll      = "all_played"
	blockedFew      = "too_few"
	blockedFinished = "finished"
)

func (a *API) writeAdminTournament(w http.ResponseWriter, r *http.Request, id int64) error {
	ctx := r.Context()
	st, err := a.store.TournamentState(ctx, id)
	if err != nil {
		return tournamentError(err)
	}
	regs, err := a.store.Registrations(ctx, id)
	if err != nil {
		return err
	}
	rating, err := a.store.TournamentRatingSeason(ctx, id)
	if err != nil {
		return err
	}
	out := adminTournamentDetailJSON{
		Tournament: toAdminTournament(st.Tournament), Rating: toAdminRating(rating), Participants: make([]adminParticipantJSON, len(st.Participants)),
		Rounds: make([]adminRoundJSON, len(st.Rounds)), Standings: toStandings(st), Registrations: make([]adminRegistrationJSON, len(regs)),
	}
	present := 0
	for i, p := range st.Participants {
		out.Participants[i] = adminParticipantJSON{p.ID, teamRefJSON{p.Team.Slug, p.Team.Name}, p.Seed, p.CheckedInAt,
			p.DroppedAt, p.DroppedAfter, p.Players, p.Decks}
		if p.DroppedAt == nil && (p.CheckedInAt != nil || st.CurrentRound > 0) {
			present++
		}
	}
	open := false
	for i, rd := range st.Rounds {
		ar := adminRoundJSON{Round: rd.No, Status: roundStatus(rd), StartedAt: rd.StartedAt, TimerEndsAt: rd.TimerEndsAt,
			Pairings: make([]adminPairingJSON, len(rd.Pairings))}
		for j, p := range rd.Pairings {
			ar.Pairings[j] = adminPairingJSON{toPairing(st, p), toReport(p.ReportA), toReport(p.ReportB)}
			if p.Status == "conflict" {
				out.Conflicts++
			}
		}
		out.Rounds[i] = ar
		open = !rd.Complete()
	}
	var blocked string
	switch {
	case st.Status == "complete":
		blocked = blockedFinished
	case open:
		blocked = blockedOpen
	case st.CurrentRound >= st.RoundsTotal:
		blocked = blockedAll
	case present < 2:
		blocked = blockedFew
	}
	out.CanStartRound = blocked == ""
	if blocked != "" {
		out.Blocked = &blocked
	}
	out.CanFinish = st.Status == "running" && !open
	for i, reg := range regs {
		ar := adminRegistrationJSON{ID: reg.ID, TeamName: reg.TeamName, Email: reg.Email, ManagerName: reg.ManagerName,
			Discord: reg.Discord, Players: make([]registrationPlayerJSON, len(reg.Players)), Status: reg.Status,
			CreatedAt: reg.CreatedAt, DecidedAt: reg.DecidedAt}
		for j, p := range reg.Players {
			ar.Players[j] = registrationPlayerJSON{p.Name, p.Nickname}
		}
		if reg.Team != nil {
			ar.Team = &teamRefJSON{reg.Team.Slug, reg.Team.Name}
		}
		out.Registrations[i] = ar
	}
	writeJSON(w, out)
	return nil
}

var errNoTournament = NotFound("Dieses Turnier gibt es nicht.")

func tournamentError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return errNoTournament
	case errors.Is(err, store.ErrNoParticipant):
		return NotFound("Dieses Team spielt nicht im Turnier.")
	case errors.Is(err, store.ErrNoPairing):
		return NotFound("Diese Begegnung gibt es nicht.")
	case errors.Is(err, store.ErrNoRegistration):
		return NotFound("Diese Anmeldung gibt es nicht.")
	case errors.Is(err, store.ErrTournamentStarted):
		return Conflict("Das Turnier hat schon begonnen.")
	case errors.Is(err, store.ErrTournamentNotRunning):
		return Conflict("Das Turnier läuft nicht (mehr).")
	case errors.Is(err, store.ErrRoundOpen):
		return Conflict("In der laufenden Runde fehlen noch Ergebnisse.")
	case errors.Is(err, store.ErrAllRoundsPlayed):
		return Conflict("Alle Runden sind gespielt. Beende das Turnier.")
	case errors.Is(err, store.ErrTooFewEntrants):
		return Conflict("Es braucht mindestens zwei eingecheckte Teams.")
	case errors.Is(err, store.ErrRoundsBelowPlayed):
		return BadRequest("So viele Runden sind schon gestartet.").On("roundsTotal")
	case errors.Is(err, store.ErrNoSeason):
		return BadRequest("Diese Saison gibt es nicht.").On("seasonId")
	case errors.Is(err, store.ErrPairingConfirmed):
		return Conflict("Das Ergebnis steht schon fest. Bei Fehlern hilft die Turnierleitung.")
	case errors.Is(err, store.ErrNotCurrentRound):
		return Conflict("Gemeldet wird nur in der laufenden Runde.")
	case errors.Is(err, store.ErrBadPairings):
		return BadRequest("Jedes Team, das noch dabei ist, braucht genau einen Platz.").On("pairings")
	case errors.Is(err, store.ErrPairingsPlayed):
		return Conflict("In dieser Runde wurde schon gemeldet. Die Paarungen bleiben.")
	case errors.Is(err, store.ErrBadResult):
		return BadRequest(fmt.Sprintf("Ein Match hat höchstens %d Spiele; 0:0 gibt es nur als abgesprochenes Unentschieden.", store.GamesPerMatch)).On("gamesA")
	case errors.Is(err, store.ErrRegistrationDecided):
		return Conflict("Über diese Anmeldung ist schon entschieden.")
	case errors.Is(err, store.ErrAlreadyParticipant):
		return Conflict("Dieses Team spielt schon mit.")
	case errors.Is(err, store.ErrAccountDisabled):
		return Conflict("Das Konto dieser E-Mail-Adresse ist gesperrt. Entsperre es zuerst.")
	case errors.Is(err, store.ErrBadEmail):
		return Conflict("Die Anmeldung hat keine E-Mail-Adresse mehr.")
	case errors.Is(err, store.ErrNoTeam):
		return BadRequest("Dieses Team gibt es nicht.").On("teamId")
	case errors.Is(err, store.ErrTeamNameTaken):
		return Conflict("Ein Team heißt schon so. Wähle es aus, wenn es dasselbe ist, oder bitte um einen anderen Namen.").On("teamId")
	case errors.Is(err, store.ErrRegistrationPlayers):
		return BadRequest("Die Auswahl passt nicht zu den gemeldeten Namen. Bitte neu laden.").On("players")
	case errors.Is(err, store.ErrNoPlayer):
		return BadRequest("Eine der ausgewählten Personen gibt es nicht mehr.").On("players")
	case errors.Is(err, store.ErrPlayerErased):
		return Conflict("Eine der ausgewählten Personen wurde gelöscht.").On("players")
	case errors.Is(err, store.ErrPlayerInTournament):
		return Conflict("Eine der ausgewählten Personen steht in diesem Turnier schon in einem Kader.").On("players")
	}
	return err
}

func (a *API) adminTournaments(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.Tournaments(r.Context())
	if err != nil {
		return err
	}
	out := make([]adminTournamentJSON, len(list))
	for i, t := range list {
		out[i] = toAdminTournament(t)
	}
	writeJSON(w, struct {
		Tournaments []adminTournamentJSON `json:"tournaments"`
	}{out})
	return nil
}

func pathTournament(r *http.Request) (int64, error) {
	return pathID(r, "id", "Dieses Turnier gibt es nicht.")
}

func (a *API) adminTournament(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	return a.writeAdminTournament(w, r, id)
}

type tournamentRequest struct {
	SeasonID          *int64  `json:"seasonId"`
	Name              string  `json:"name"`
	StartsAt          *string `json:"startsAt"`
	RegistrationUntil *string `json:"registrationUntil"`
	RegistrationOpen  bool    `json:"registrationOpen"`
	Public            *bool   `json:"public"`
	RoundsTotal       int     `json:"roundsTotal"`
	RoundMinutes      int     `json:"roundMinutes"`
	Info              *string `json:"info"`
}

const maxTournamentInfo = 5000

func optionalTime(p *string, field string) (*string, error) {
	v := optionalText(p)
	if v == nil {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *v)
	if err != nil {
		if t, err = time.ParseInLocation("2006-01-02T15:04", *v, berlin); err != nil {
			return nil, BadRequest("Gib Datum und Uhrzeit an.").On(field)
		}
	}
	s := t.UTC().Format(time.RFC3339)
	return &s, nil
}

func (req tournamentRequest) settings() (store.TournamentSettings, error) {
	t := store.TournamentSettings{SeasonID: req.SeasonID, Name: oneLine(req.Name), RegistrationOpen: req.RegistrationOpen,
		Public: req.Public == nil || *req.Public, RoundsTotal: req.RoundsTotal, RoundMinutes: req.RoundMinutes, Info: optionalText(req.Info)}
	if t.RoundMinutes == 0 {
		t.RoundMinutes = 90
	}
	var err error
	if t.StartsAt, err = optionalTime(req.StartsAt, "startsAt"); err != nil {
		return t, err
	}
	if t.RegistrationUntil, err = optionalTime(req.RegistrationUntil, "registrationUntil"); err != nil {
		return t, err
	}
	switch n := utf8.RuneCountInString(t.Name); {
	case n == 0:
		return t, BadRequest("Gib dem Turnier einen Namen.").On("name")
	case n > 100:
		return t, BadRequest("Der Name hat höchstens 100 Zeichen.").On("name")
	case t.RoundsTotal < 1 || t.RoundsTotal > 15:
		return t, BadRequest("Ein Turnier hat 1 bis 15 Runden.").On("roundsTotal")
	case t.RoundMinutes < 10 || t.RoundMinutes > 600:
		return t, BadRequest("Eine Runde dauert 10 bis 600 Minuten.").On("roundMinutes")
	case tooLong(t.Info, maxTournamentInfo):
		return t, BadRequest(fmt.Sprintf("Die Hinweise haben höchstens %d Zeichen.", maxTournamentInfo)).On("info")
	}
	return t, nil
}

func (a *API) adminCreateTournament(w http.ResponseWriter, r *http.Request) error {
	var req tournamentRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateTournament(r.Context(), t, &accountFrom(r).ID, a.now())
	if err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func (a *API) adminUpdateTournament(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	var req tournamentRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateTournament(r.Context(), id, t, &accountFrom(r).ID); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func (a *API) adminDeleteTournament(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteTournament(r.Context(), id, &accountFrom(r).ID); err != nil {
		return tournamentError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) adminStartRound(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	if err := a.store.StartRound(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func (a *API) adminRoundTimer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	var req struct {
		Minutes *int `json:"minutes"`
		Stop    bool `json:"stop"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	var ends *time.Time
	if !req.Stop {
		t, err := a.store.Tournament(r.Context(), id)
		if err != nil {
			return tournamentError(err)
		}
		minutes := t.RoundMinutes
		if req.Minutes != nil {
			minutes = *req.Minutes
		}
		if minutes < 1 || minutes > 600 {
			return BadRequest("Der Timer läuft 1 bis 600 Minuten.").On("minutes")
		}
		e := a.now().Add(time.Duration(minutes) * time.Minute)
		ends = &e
	}
	if err := a.store.SetRoundTimer(r.Context(), id, ends, &accountFrom(r).ID); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func (a *API) adminReplacePairings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	var req struct {
		Pairings []struct {
			A int64  `json:"a"`
			B *int64 `json:"b"`
		} `json:"pairings"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	pairs := make([]swiss.Pairing, len(req.Pairings))
	for i, p := range req.Pairings {
		pairs[i].A = p.A
		if p.B != nil {
			pairs[i].B = *p.B
		}
	}
	if err := a.store.ReplacePairings(r.Context(), id, pairs, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

func (a *API) adminFinishTournament(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTournament(r)
	if err != nil {
		return err
	}
	if err := a.store.FinishTournament(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, id)
}

type adminApprovalResponse struct {
	Team   teamRefJSON `json:"team"`
	Link   string      `json:"link"`
	Mailed bool        `json:"mailed"`
}

func (a *API) adminApproveRegistration(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Anmeldung gibt es nicht.")
	if err != nil {
		return err
	}
	var req struct {
		TeamID *int64 `json:"teamId"`
		// One entry per registered name, in order: the player they are, or null for a new one.
		Players []*int64 `json:"players"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	by := accountFrom(r)
	ap, err := a.store.ApproveRegistration(ctx, id, req.TeamID, req.Players, &by.ID, a.now())
	if err != nil {
		return tournamentError(err)
	}
	resp := adminApprovalResponse{Team: teamRefJSON{ap.Team.Slug, ap.Team.Name}}
	if ap.Token != "" {
		managed, err := a.store.ManagedTeams(ctx, ap.Manager.AccountID)
		if err != nil {
			return err
		}
		teams := make([]string, len(managed))
		for i, t := range managed {
			teams[i] = t.Name
		}
		acc, err := a.store.AccountByID(ctx, ap.Manager.AccountID)
		if err != nil {
			return err
		}
		resp.Link = a.ManagerInviteURL(ap.Token)
		resp.Mailed = a.sendLink(ctx, acc, ManagerInviteMailSubject, ManagerInviteMailBody(by.Name, teams, resp.Link))
	}
	writeJSON(w, resp)
	return nil
}

func (a *API) adminDeclineRegistration(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Anmeldung gibt es nicht.")
	if err != nil {
		return err
	}
	reg, err := a.store.Registration(r.Context(), id)
	if err != nil {
		return tournamentError(err)
	}
	if err := a.store.DeclineRegistration(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, reg.TournamentID)
}

func (a *API) participantTournament(r *http.Request) (int64, int64, error) {
	pid, err := pathID(r, "id", "Dieses Team spielt nicht im Turnier.")
	if err != nil {
		return 0, 0, err
	}
	tid, err := a.store.ParticipantTournament(r.Context(), pid)
	if err != nil {
		return 0, 0, tournamentError(err)
	}
	return pid, tid, nil
}

func (a *API) adminCheckIn(w http.ResponseWriter, r *http.Request) error {
	pid, tid, err := a.participantTournament(r)
	if err != nil {
		return err
	}
	var req struct {
		CheckedIn bool `json:"checkedIn"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetCheckedIn(r.Context(), pid, req.CheckedIn, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, tid)
}

func (a *API) adminDrop(w http.ResponseWriter, r *http.Request) error {
	pid, tid, err := a.participantTournament(r)
	if err != nil {
		return err
	}
	var req struct {
		Dropped bool `json:"dropped"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetDropped(r.Context(), pid, req.Dropped, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, tid)
}

type tResultRequest struct {
	GamesA          int  `json:"gamesA"`
	GamesB          int  `json:"gamesB"`
	IntentionalDraw bool `json:"intentionalDraw"`
	Clear           bool `json:"clear"`
}

func (req tResultRequest) report() store.TReport {
	if req.IntentionalDraw {
		return store.TReport{IntentionalDraw: true}
	}
	return store.TReport{GamesA: req.GamesA, GamesB: req.GamesB}
}

func (a *API) adminPairingResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Begegnung gibt es nicht.")
	if err != nil {
		return err
	}
	var req tResultRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	st, _, err := a.store.PairingState(r.Context(), id)
	if err != nil {
		return tournamentError(err)
	}
	var rep *store.TReport
	if !req.Clear {
		v := req.report()
		rep = &v
	}
	if err := a.store.SetResult(r.Context(), id, rep, &accountFrom(r).ID, a.now()); err != nil {
		return tournamentError(err)
	}
	return a.writeAdminTournament(w, r, st.ID)
}
