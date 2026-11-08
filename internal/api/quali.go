package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/decks"
	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The qualifier's public side (Phase 6 steps 1-2): /qualifikation with the
// registration form, and /quali-turnier with standings, pairings and decks.
// The shapes of /api/public/tournament-current[/decks] are the original's.

func (a *API) routeQuali() {
	a.mux.Handle("GET /api/public/tournament-current", a.cached(handlerFunc(a.tournamentCurrent)))
	a.mux.Handle("GET /api/public/tournament-current/decks", a.cached(handlerFunc(a.tournamentDecks)))
	a.mux.Handle("GET /api/public/tournament-current/team/{slug}", a.cached(handlerFunc(a.tournamentTeam)))
	a.mux.Handle("POST /api/quali/register", a.mutation(a.qualiRegister))
}

type tournamentJSON struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Status         string `json:"status"`
	CurrentRound   int    `json:"currentRound"`
	RoundsTotal    int    `json:"roundsTotal"`
	GamesPerMatch  int    `json:"gamesPerMatch"`
	PublicVisible  bool   `json:"publicVisible"`
	TimerEndsAt    *int64 `json:"timerEndsAt"`
	DecksPublished bool   `json:"decksPublished"`

	SeasonName        *string `json:"seasonName"`
	StartsAt          *string `json:"startsAt"`
	RegistrationUntil *string `json:"registrationUntil"`
	// Set while an admin takes registrations; the deadline in
	// registrationUntil also has to be ahead.
	RegistrationOpen bool    `json:"registrationOpen"`
	RoundMinutes     int     `json:"roundMinutes"`
	Info             *string `json:"info"`
	Participants     int     `json:"participants"`
}

type standingJSON struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Seed        int     `json:"seed"`
	Rank        int     `json:"rank"`
	Wins        int     `json:"wins"`
	Losses      int     `json:"losses"`
	Draws       int     `json:"draws"`
	Byes        int     `json:"byes"`
	MatchPoints int     `json:"matchPoints"`
	OMW         float64 `json:"omw"`
	GW          float64 `json:"gw"`
	OGW         float64 `json:"ogw"`
	Played      int     `json:"played"`
	Dropped     bool    `json:"dropped"`

	Slug        string  `json:"slug"`
	LogoURL     *string `json:"logoUrl"`
	GamesWon    int     `json:"gamesWon"`
	GamesPlayed int     `json:"gamesPlayed"`
	CheckedIn   bool    `json:"checkedIn"`
}

type pairingJSON struct {
	ReportConflict  bool    `json:"reportConflict"`
	ID              int64   `json:"id"`
	Table           *int    `json:"table"`
	TeamA           string  `json:"teamA"`
	AParticipantID  int64   `json:"aParticipantId"`
	BParticipantID  *int64  `json:"bParticipantId"`
	TeamB           *string `json:"teamB"`
	AGameWins       int     `json:"aGameWins"`
	BGameWins       int     `json:"bGameWins"`
	IntentionalDraw bool    `json:"intentionalDraw"`
	ResultStatus    string  `json:"resultStatus"`
	Outcome         *string `json:"outcome"`
	// The original links a match to its draft room; ours has none.
	MatchID    *int64  `json:"matchId"`
	DraftPhase *string `json:"draftPhase"`
	Spectator  any     `json:"spectator"`

	SlugA string  `json:"slugA"`
	SlugB *string `json:"slugB"`
}

type roundJSON struct {
	Round    int           `json:"round"`
	Status   string        `json:"status"`
	Pairings []pairingJSON `json:"pairings"`

	StartedAt   string `json:"startedAt"`
	TimerEndsAt *int64 `json:"timerEndsAt"`
}

type tournamentCurrentJSON struct {
	Tournament *tournamentJSON `json:"tournament"`
	Standings  []standingJSON  `json:"standings"`
	Rounds     []roundJSON     `json:"rounds"`
}

func millis(s *string) *int64 {
	if s == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil
	}
	ms := t.UnixMilli()
	return &ms
}

func toTournament(st *store.TournamentState) *tournamentJSON {
	t := st.Tournament
	out := &tournamentJSON{
		ID: t.ID, Name: t.Name, Slug: t.Slug, Status: t.Status, CurrentRound: t.CurrentRound, RoundsTotal: t.RoundsTotal,
		GamesPerMatch: store.GamesPerMatch, PublicVisible: t.Public, DecksPublished: t.Status == "complete",
		SeasonName: t.SeasonName, StartsAt: t.StartsAt, RegistrationUntil: t.RegistrationUntil,
		RegistrationOpen: t.RegistrationOpen && t.Status == "setup", RoundMinutes: t.RoundMinutes, Info: t.Info,
		Participants: len(st.Participants),
	}
	if n := len(st.Rounds); n > 0 && t.Status == "running" {
		out.TimerEndsAt = millis(st.Rounds[n-1].TimerEndsAt)
	}
	return out
}

func toStandings(st *store.TournamentState) []standingJSON {
	out := make([]standingJSON, 0, len(st.Standings))
	for _, s := range st.Standings {
		p := st.Participant(s.ID)
		out = append(out, standingJSON{
			ID: s.ID, Name: p.Team.Name, Seed: s.Seed, Rank: s.Rank, Wins: s.Wins, Losses: s.Losses, Draws: s.Draws,
			Byes: s.Byes, MatchPoints: s.MatchPoints, OMW: s.OMW, GW: s.GW, OGW: s.OGW, Played: s.Played, Dropped: s.Dropped,
			Slug: p.Team.Slug, LogoURL: teamLogoURL(p.Team.Slug, p.LogoPath), GamesWon: s.GamesWon, GamesPlayed: s.GamesPlayed,
			CheckedIn: p.CheckedInAt != nil,
		})
	}
	return out
}

func outcome(p store.TPairing) *string {
	var o string
	switch {
	case p.Bye():
		o = "bye"
	case p.Status != "confirmed":
		return nil
	case *p.GamesA > *p.GamesB:
		o = "a"
	case *p.GamesA < *p.GamesB:
		o = "b"
	default:
		o = "draw"
	}
	return &o
}

// toPairing shows a result only once it is confirmed; reports stay between
// the teams and the admins.
func toPairing(st *store.TournamentState, p store.TPairing) pairingJSON {
	a := st.Participant(p.A)
	out := pairingJSON{
		ReportConflict: p.Status == "conflict", ID: p.ID, Table: p.Table, TeamA: a.Team.Name, AParticipantID: p.A,
		BParticipantID: p.B, ResultStatus: p.Status, Outcome: outcome(p), SlugA: a.Team.Slug,
	}
	if p.B != nil {
		b := st.Participant(*p.B)
		out.TeamB, out.SlugB = &b.Team.Name, &b.Team.Slug
	}
	if p.Status == "confirmed" {
		out.AGameWins, out.BGameWins, out.IntentionalDraw = *p.GamesA, *p.GamesB, p.IntentionalDraw
	}
	return out
}

func roundStatus(r store.TRound) string {
	if r.Complete() {
		return "complete"
	}
	return "running"
}

func toRounds(st *store.TournamentState) []roundJSON {
	out := make([]roundJSON, 0, len(st.Rounds))
	for _, r := range st.Rounds {
		rj := roundJSON{Round: r.No, Status: roundStatus(r), Pairings: make([]pairingJSON, 0, len(r.Pairings)),
			StartedAt: r.StartedAt, TimerEndsAt: millis(r.TimerEndsAt)}
		for _, p := range r.Pairings {
			rj.Pairings = append(rj.Pairings, toPairing(st, p))
		}
		out = append(out, rj)
	}
	return out
}

func (a *API) currentTournamentState(ctx context.Context) (*store.TournamentState, error) {
	t, err := a.store.CurrentTournament(ctx)
	if err != nil || t == nil {
		return nil, err
	}
	return a.store.TournamentState(ctx, t.ID)
}

func (a *API) tournamentCurrent(w http.ResponseWriter, r *http.Request) error {
	st, err := a.currentTournamentState(r.Context())
	if err != nil {
		return err
	}
	out := tournamentCurrentJSON{Standings: []standingJSON{}, Rounds: []roundJSON{}}
	if st != nil {
		out.Tournament, out.Standings, out.Rounds = toTournament(st), toStandings(st), toRounds(st)
	}
	writeJSON(w, out)
	return nil
}

type tDeckCardJSON struct {
	CardID   *string `json:"cardId"`
	FullName string  `json:"fullName"`
	Count    int     `json:"count"`
	Ink      *string `json:"ink"`
	Cost     *int    `json:"cost"`
	ImageURL *string `json:"imageUrl"`
}

type tDeckJSON struct {
	ID         int64           `json:"id"`
	PlayerName string          `json:"playerName"`
	DeckName   *string         `json:"deckName"`
	Inks       string          `json:"inks"`
	CardCount  *int            `json:"cardCount"`
	Cards      []tDeckCardJSON `json:"cards"`

	PlayerSlug string `json:"playerSlug"`
	Ink        string `json:"ink"`
}

type tTeamDecksJSON struct {
	TeamName string      `json:"teamName"`
	Decks    []tDeckJSON `json:"decks"`

	Slug string `json:"slug"`
}

type tournamentRefJSON struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type tournamentDecksJSON struct {
	Tournament *tournamentRefJSON `json:"tournament"`
	// Until the tournament is finished only the inks are public, from round 1 on.
	Closed bool             `json:"closed"`
	Teams  []tTeamDecksJSON `json:"teams"`
}

func (a *API) buildDeckCards(ctx context.Context, list string) ([]tDeckCardJSON, int, error) {
	parsed := decks.Parse(list)
	keys := make([]string, len(parsed.Lines))
	for i, l := range parsed.Lines {
		keys[i] = l.Key
	}
	cards, err := a.store.CardsByKey(ctx, keys)
	if err != nil {
		return nil, 0, err
	}
	built := decks.Build(parsed, cards)
	out := []tDeckCardJSON{}
	for _, g := range built.Groups {
		for _, e := range g.Entries {
			dc := newDeckCard(e)
			out = append(out, tDeckCardJSON{CardID: dc.CardID, FullName: dc.Name, Count: dc.Count, Ink: dc.Ink, Cost: dc.Cost, ImageURL: dc.ImageURL})
		}
	}
	return out, built.Total, nil
}

func (a *API) tournamentDecks(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	st, err := a.currentTournamentState(ctx)
	if err != nil {
		return err
	}
	out := tournamentDecksJSON{Closed: true, Teams: []tTeamDecksJSON{}}
	if st == nil {
		writeJSON(w, out)
		return nil
	}
	out.Tournament = &tournamentRefJSON{st.Name, st.Slug}
	out.Closed = st.Status != "complete"
	if st.Status == "setup" {
		writeJSON(w, out)
		return nil
	}
	list, err := a.store.TournamentDecks(ctx, st.ID)
	if err != nil {
		return err
	}
	for _, d := range list {
		if n := len(out.Teams); n == 0 || out.Teams[n-1].Slug != d.Team.Slug {
			out.Teams = append(out.Teams, tTeamDecksJSON{TeamName: d.Team.Name, Slug: d.Team.Slug, Decks: []tDeckJSON{}})
		}
		dj := tDeckJSON{ID: d.ID, PlayerName: d.Player.Name, Inks: strings.Join(league.Inks(d.Inks), ","), Cards: []tDeckCardJSON{},
			PlayerSlug: d.Player.Slug, Ink: d.Inks}
		if !out.Closed {
			cards, total, err := a.buildDeckCards(ctx, d.List)
			if err != nil {
				return err
			}
			dj.DeckName, dj.Cards, dj.CardCount = d.Name, cards, &total
		}
		team := &out.Teams[len(out.Teams)-1]
		team.Decks = append(team.Decks, dj)
	}
	writeJSON(w, out)
	return nil
}

type tPlayerJSON struct {
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Nickname *string `json:"nickname"`
	PhotoURL *string `json:"photoUrl"`
}

type tournamentTeamJSON struct {
	Team    teamRefJSON   `json:"team"`
	LogoURL *string       `json:"logoUrl"`
	Players []tPlayerJSON `json:"players"`
}

func (a *API) tournamentTeam(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	st, err := a.currentTournamentState(ctx)
	if err != nil {
		return err
	}
	var p *store.TParticipant
	if st != nil {
		for i := range st.Participants {
			if st.Participants[i].Team.Slug == r.PathValue("slug") {
				p = &st.Participants[i]
			}
		}
	}
	if p == nil {
		return NotFound("Dieses Team spielt nicht im Turnier.")
	}
	roster, err := a.store.TournamentRoster(ctx, p.ID)
	if err != nil {
		return err
	}
	out := tournamentTeamJSON{Team: teamRefJSON{p.Team.Slug, p.Team.Name}, LogoURL: teamLogoURL(p.Team.Slug, p.LogoPath),
		Players: make([]tPlayerJSON, len(roster))}
	for i, pl := range roster {
		out.Players[i] = tPlayerJSON{pl.Slug, pl.Name, pl.Nickname, photoURL(store.Player{Slug: pl.Slug, Photo: pl.ImagePath})}
	}
	writeJSON(w, out)
	return nil
}

const (
	maxQualiTeamName = 60
	minQualiTeamName = 2
	maxQualiDiscord  = 40
	minQualiPlayers  = 5
)

type qualiRegisterRequest struct {
	TeamName        string                     `json:"teamName"`
	Email           string                     `json:"email"`
	ManagerName     string                     `json:"managerName"`
	DiscordUsername string                     `json:"discordUsername"`
	Players         []store.RegistrationPlayer `json:"players"`
	// The honeypot, as on the contact form.
	Website string `json:"website"`
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (req qualiRegisterRequest) registration() (store.QualiRegistration, error) {
	reg := store.QualiRegistration{TeamName: oneLine(req.TeamName)}
	email, name, discord := store.NormalizeEmail(req.Email), oneLine(req.ManagerName), strings.TrimSpace(req.DiscordUsername)
	switch n := utf8.RuneCountInString(reg.TeamName); {
	case n < minQualiTeamName:
		return reg, BadRequest("Bitte gib den Namen eures Teams ein.").On("teamName")
	case n > maxQualiTeamName:
		return reg, BadRequest(fmt.Sprintf("Der Teamname darf höchstens %d Zeichen lang sein.", maxQualiTeamName)).On("teamName")
	}
	switch {
	case !strings.Contains(email, "@") || len(email) > maxContactEmail || strings.ContainsAny(email, " \t\r\n"):
		return reg, BadRequest("Bitte gib eine E-Mail-Adresse ein. An sie geht die Einladung als Manager.").On("email")
	case name == "":
		return reg, BadRequest("Bitte gib den Namen der Person ein, die das Team führt.").On("managerName")
	case utf8.RuneCountInString(name) > maxContactName:
		return reg, BadRequest(fmt.Sprintf("Der Name darf höchstens %d Zeichen lang sein.", maxContactName)).On("managerName")
	case utf8.RuneCountInString(discord) > maxQualiDiscord || strings.ContainsAny(discord, " \t\r\n"):
		return reg, BadRequest(fmt.Sprintf("Der Discord-Name hat höchstens %d Zeichen und keine Leerzeichen.", maxQualiDiscord)).On("discordUsername")
	case len(req.Players) < minQualiPlayers || len(req.Players) > store.MaxTRoster:
		return reg, BadRequest(fmt.Sprintf("Ein Team meldet %d bis %d Spielerinnen und Spieler.", minQualiPlayers, store.MaxTRoster)).On("players")
	}
	reg.Email, reg.ManagerName = &email, &name
	if discord != "" {
		reg.Discord = &discord
	}
	seen := map[string]bool{}
	for i, p := range req.Players {
		field := fmt.Sprintf("players.%d", i)
		pn := oneLine(p.Name)
		nick := optionalText(p.Nickname)
		if nick != nil {
			v := oneLine(*nick)
			nick = &v
		}
		switch {
		case pn == "":
			return reg, BadRequest("Bitte gib einen Namen ein.").On(field + ".name")
		case tooLong(&pn, maxPlayerName):
			return reg, BadRequest(fmt.Sprintf("Der Name ist zu lang (höchstens %d Zeichen).", maxPlayerName)).On(field + ".name")
		case seen[strings.ToLower(pn)]:
			return reg, BadRequest("Dieser Name steht schon im Kader.").On(field + ".name")
		case tooLong(nick, maxNickname):
			return reg, BadRequest(fmt.Sprintf("Der Spitzname hat höchstens %d Zeichen.", maxNickname)).On(field + ".nickname")
		}
		seen[strings.ToLower(pn)] = true
		reg.Players = append(reg.Players, store.RegistrationPlayer{Name: pn, Nickname: nick})
	}
	return reg, nil
}

func (a *API) qualiRegister(w http.ResponseWriter, r *http.Request) error {
	var req qualiRegisterRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Website != "" {
		writeJSON(w, contactResponse{true})
		return nil
	}
	reg, err := req.registration()
	if err != nil {
		return err
	}
	ctx := r.Context()
	t, err := a.store.CurrentTournament(ctx)
	if err != nil {
		return err
	}
	now := a.now()
	if t == nil || !t.RegistrationOpenAt(now) {
		return Conflict("Für das Turnier kann sich gerade kein Team anmelden.")
	}
	if !a.limits.take(now, contactWindow, limitKey{"quali-ip:" + clientIP(r), contactPerAddr}, limitKey{"quali", contactOverall}) {
		return tooMany
	}
	_, err = a.store.AddRegistration(ctx, t.ID, reg, now)
	switch {
	case errors.Is(err, store.ErrTeamRegistered):
		return Conflict("Ein Team mit diesem Namen ist schon angemeldet.").On("teamName")
	case errors.Is(err, store.ErrRegistrationClosed):
		return Conflict("Für das Turnier kann sich gerade kein Team anmelden.")
	case err != nil:
		return err
	}
	if a.mailOn() {
		go a.mailAdmins(QualiMailSubject, QualiMailBody(t.Name, a.publicURL+"/admin/qualifikation"))
	}
	writeJSON(w, contactResponse{true})
	return nil
}

const QualiMailSubject = "Inkwell: Neue Anmeldung zur Qualifikation"

func QualiMailBody(tournament, link string) string {
	return fmt.Sprintf(`Hallo,

für „%s“ hat sich ein Team angemeldet. Annehmen oder ablehnen kannst du die
Anmeldung hier:

%s
`, tournament, link)
}
