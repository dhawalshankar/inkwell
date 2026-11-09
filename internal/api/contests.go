package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
)

// Giveaways (/gewinnspiel[/:slug]): entry with name, email and an answer if
// the contest asks a question, one per email; after the end admins draw the
// winners (crypto/rand) and mail them a link to /gewinnspiel/versand#<token>,
// where they leave a shipping address. The address is sealed like kit
// addresses and deleted once the prize is sent.

func (a *API) routeContests() {
	a.mux.Handle("GET /api/public/contests", handlerFunc(a.publicContests))
	a.mux.Handle("GET /api/public/contest/{slug}", handlerFunc(a.publicContest))
	a.mux.Handle("POST /api/public/contest/{slug}/enter", a.mutation(a.enterContest))
	a.mux.Handle("POST /api/contest-shipping", a.mutation(a.contestShipping))
	a.mux.Handle("POST /api/contest-shipping/save", a.mutation(a.saveContestShipping))
}

func (a *API) routeAdminContests(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/contests", admin(a.adminContests))
	a.mux.Handle("POST /api/admin/contests", admin(a.mutationUpTo(contestBodyLimit, a.adminCreateContest)))
	a.mux.Handle("POST /api/admin/contests/{id}", admin(a.mutationUpTo(contestBodyLimit, a.adminUpdateContest)))
	a.mux.Handle("POST /api/admin/contests/{id}/delete", admin(a.mutation(a.adminDeleteContest)))
	a.mux.Handle("GET /api/admin/contests/{id}/entries", admin(a.adminContestEntries))
	a.mux.Handle("POST /api/admin/contests/{id}/draw", admin(a.mutation(a.adminDrawContest)))
	a.mux.Handle("POST /api/admin/contests/{id}/notify", admin(a.mutation(a.adminNotifyWinners)))
	a.mux.Handle("POST /api/admin/contests/{id}/entries/{entry}/disqualified", admin(a.mutation(a.adminDisqualifyEntry)))
	a.mux.Handle("POST /api/admin/contests/{id}/entries/{entry}/address/reveal", admin(a.mutation(a.adminRevealContestAddress)))
	a.mux.Handle("POST /api/admin/contests/{id}/entries/{entry}/shipped", admin(a.mutation(a.adminShipContestPrize)))
}

const (
	contestWindow  = time.Hour
	contestPerAddr = 5
	contestOverall = 300

	maxContestTitle       = 200
	maxContestDescription = 20000
	maxContestPrize       = 200
	maxContestQuestion    = 300
	maxContestAnswer      = 200
	maxContestName        = 80
	maxContestWinners     = 100

	contestBodyLimit = utf8.UTFMax*maxContestDescription + 8<<10
)

type publicContestJSON struct {
	ID          int64   `json:"id"`
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Prize       *string `json:"prize"`
	Question    *string `json:"question"`
	Winners     int     `json:"winners"`
	StartsAt    string  `json:"startsAt"`
	EndsAt      string  `json:"endsAt"`
	Phase       string  `json:"phase"`
}

func toPublicContest(c store.Contest, now time.Time) publicContestJSON {
	return publicContestJSON{c.ID, c.Slug, c.Title, c.Description, c.Prize, c.Question, c.Winners, c.StartsAt, c.EndsAt, c.Phase(now)}
}

// publicContests is the original's bare array; the open contest comes first,
// since the original's menu links the first one.
func (a *API) publicContests(w http.ResponseWriter, r *http.Request) error {
	now := a.now()
	list, err := a.store.PublicContests(r.Context(), now)
	if err != nil {
		return err
	}
	out := make([]publicContestJSON, len(list))
	for i, c := range list {
		out[i] = toPublicContest(c, now)
	}
	slices.SortStableFunc(out, func(x, y publicContestJSON) int {
		return boolOrder(y.Phase == "open") - boolOrder(x.Phase == "open")
	})
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, out)
	return nil
}

func boolOrder(b bool) int {
	if b {
		return 1
	}
	return 0
}

var errNoContest = NotFound("Dieses Gewinnspiel gibt es nicht (mehr).")

// publicContestResponse keeps the original's entries and myVote, which
// belonged to its art contests; entries here are personal data and stay private.
type publicContestResponse struct {
	Contest publicContestJSON `json:"contest"`
	Entries []struct{}        `json:"entries"`
	MyVote  *int64            `json:"myVote"`
}

func (a *API) publicContest(w http.ResponseWriter, r *http.Request) error {
	now := a.now()
	c, err := a.store.PublicContest(r.Context(), r.PathValue("slug"), now)
	if errors.Is(err, store.ErrNoContest) {
		return errNoContest
	}
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, publicContestResponse{toPublicContest(c, now), []struct{}{}, nil})
	return nil
}

type entryRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Answer  string `json:"answer"`
	Consent bool   `json:"consent"`
	Website string `json:"website"`
}

func (a *API) enterContest(w http.ResponseWriter, r *http.Request) error {
	var req entryRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Website != "" {
		writeJSON(w, contactResponse{true})
		return nil
	}
	now := a.now()
	c, err := a.store.PublicContest(r.Context(), r.PathValue("slug"), now)
	if errors.Is(err, store.ErrNoContest) {
		return errNoContest
	}
	if err != nil {
		return err
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	email := store.NormalizeEmail(req.Email)
	answer := strings.TrimSpace(req.Answer)
	switch {
	case name == "":
		return BadRequest("Bitte gib deinen Namen ein.").On("name")
	case utf8.RuneCountInString(name) > maxContestName:
		return BadRequest(fmt.Sprintf("Der Name darf höchstens %d Zeichen lang sein.", maxContestName)).On("name")
	case !strings.Contains(email, "@") || len(email) > maxContactEmail || strings.ContainsAny(email, " \t\r\n"):
		return BadRequest("Bitte gib eine E-Mail-Adresse ein, unter der wir dich im Gewinnfall erreichen.").On("email")
	case c.Question != nil && answer == "":
		return BadRequest("Bitte beantworte die Frage.").On("answer")
	case utf8.RuneCountInString(answer) > maxContestAnswer:
		return BadRequest(fmt.Sprintf("Die Antwort darf höchstens %d Zeichen lang sein.", maxContestAnswer)).On("answer")
	case !req.Consent:
		return BadRequest("Bitte stimm der Datenschutzerklärung zu, damit wir deine Teilnahme speichern dürfen.").On("consent")
	}
	if !a.limits.take(now, contestWindow, limitKey{"contest-ip:" + clientIP(r), contestPerAddr}, limitKey{"contest", contestOverall}) {
		return tooMany
	}
	var ans *string
	if c.Question != nil {
		ans = &answer
	}
	switch err := a.store.EnterContest(r.Context(), c.Slug, name, email, ans, now); {
	case errors.Is(err, store.ErrAlreadyEntered):
		return Conflict("Mit dieser E-Mail-Adresse machst du schon mit. Viel Glück!").On("email")
	case errors.Is(err, store.ErrContestClosed):
		return Conflict("Dieses Gewinnspiel nimmt keine Teilnahmen mehr an.")
	case err != nil:
		return err
	}
	writeJSON(w, contactResponse{true})
	return nil
}

var errNoShipLink = NotFound("Dieser Link gilt nicht (mehr).")

type shippingJSON struct {
	Enabled    bool    `json:"enabled"`
	Contest    string  `json:"contest"`
	Prize      *string `json:"prize"`
	Name       string  `json:"name"`
	HasAddress bool    `json:"hasAddress"`
	AddressAt  *string `json:"addressAt"`
}

func toShipping(e store.ShippingEntry, enabled bool) shippingJSON {
	return shippingJSON{enabled, e.ContestTitle, e.Prize, e.Name, e.Address != nil, e.AddressAt}
}

// contestAddressContext binds a sealed address to its entry.
func contestAddressContext(entryID int64) []byte {
	return []byte("contest-entry:" + strconv.FormatInt(entryID, 10))
}

func (a *API) contestShipping(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	e, err := a.store.ShippingByToken(r.Context(), req.Token)
	if errors.Is(err, store.ErrNoShipToken) {
		return errNoShipLink
	}
	if err != nil {
		return err
	}
	writeJSON(w, toShipping(e, a.secrets != nil))
	return nil
}

func (a *API) saveContestShipping(w http.ResponseWriter, r *http.Request) error {
	if a.secrets == nil {
		return errKitOff
	}
	var req struct {
		Token   string      `json:"token"`
		Address addressJSON `json:"address"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := checkAddress(&req.Address); err != nil {
		return err
	}
	plain, err := json.Marshal(req.Address)
	if err != nil {
		return err
	}
	e, err := a.store.SaveShipping(r.Context(), req.Token, func(id int64) []byte {
		return a.secrets.Seal(plain, contestAddressContext(id))
	}, a.now())
	if errors.Is(err, store.ErrNoShipToken) {
		return errNoShipLink
	}
	if err != nil {
		return err
	}
	writeJSON(w, toShipping(e, true))
	return nil
}

type adminContestJSON struct {
	ID            int64   `json:"id"`
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	Prize         *string `json:"prize"`
	Question      *string `json:"question"`
	CorrectAnswer *string `json:"correctAnswer"`
	Winners       int     `json:"winners"`
	StartsAt      string  `json:"startsAt"`
	EndsAt        string  `json:"endsAt"`
	Published     bool    `json:"published"`
	Phase         string  `json:"phase"`
	DrawnAt       *string `json:"drawnAt"`
	Entries       int     `json:"entries"`
	Drawn         int     `json:"drawn"`
}

func toAdminContest(c store.Contest, now time.Time) adminContestJSON {
	return adminContestJSON{c.ID, c.Slug, c.Title, c.Description, c.Prize, c.Question, c.CorrectAnswer, c.Winners, c.StartsAt, c.EndsAt,
		c.Published, c.Phase(now), c.DrawnAt, c.Entries, c.Drawn}
}

type adminContestsResponse struct {
	ID              int64              `json:"id,omitempty"`
	Contests        []adminContestJSON `json:"contests"`
	ShippingEnabled bool               `json:"shippingEnabled"`
	Mail            bool               `json:"mail"`
}

func (a *API) writeAdminContests(w http.ResponseWriter, r *http.Request, id int64) error {
	list, err := a.store.Contests(r.Context())
	if err != nil {
		return err
	}
	now := a.now()
	out := adminContestsResponse{ID: id, Contests: make([]adminContestJSON, len(list)), ShippingEnabled: a.secrets != nil, Mail: a.mailOn()}
	for i, c := range list {
		out.Contests[i] = toAdminContest(c, now)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminContests(w http.ResponseWriter, r *http.Request) error {
	return a.writeAdminContests(w, r, 0)
}

type contestRequest struct {
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	Prize         *string `json:"prize"`
	Question      *string `json:"question"`
	CorrectAnswer *string `json:"correctAnswer"`
	Winners       int     `json:"winners"`
	StartsAt      string  `json:"startsAt"`
	EndsAt        string  `json:"endsAt"`
	Published     bool    `json:"published"`
}

// reservedContestSlugs are the pages below /gewinnspiel/ that a contest
// would hide behind: the SPA routes /gewinnspiel/versand to the winners'
// shipping form before /gewinnspiel/:slug.
var reservedContestSlugs = map[string]bool{"versand": true}

func (req contestRequest) settings() (store.ContestSettings, error) {
	c := store.ContestSettings{Slug: strings.TrimSpace(req.Slug), Title: strings.Join(strings.Fields(req.Title), " "),
		Description: strings.TrimSpace(req.Description), Winners: req.Winners, Published: req.Published}
	var ok bool
	var err error
	switch {
	case len(c.Slug) > maxTeamSlug || !teamSlug.MatchString(c.Slug):
		return c, BadRequest("Die Adresse besteht aus Kleinbuchstaben, Ziffern und einzelnen Bindestrichen (höchstens " + strconv.Itoa(maxTeamSlug) + " Zeichen).").On("slug")
	case reservedContestSlugs[c.Slug]:
		return c, BadRequest("Diese Adresse ist für eine andere Seite reserviert.").On("slug")
	case c.Title == "":
		return c, BadRequest("Bitte gib dem Gewinnspiel einen Titel.").On("title")
	case utf8.RuneCountInString(c.Title) > maxContestTitle:
		return c, BadRequest(fmt.Sprintf("Der Titel hat höchstens %d Zeichen.", maxContestTitle)).On("title")
	case utf8.RuneCountInString(c.Description) > maxContestDescription:
		return c, BadRequest(fmt.Sprintf("Die Beschreibung hat höchstens %d Zeichen.", maxContestDescription)).On("description")
	case c.Winners < 1 || c.Winners > maxContestWinners:
		return c, BadRequest(fmt.Sprintf("Es gibt 1 bis %d Gewinner.", maxContestWinners)).On("winners")
	}
	if c.StartsAt, ok = parsePublishedAt(req.StartsAt); !ok {
		return c, BadRequest("Bitte gib den Beginn an.").On("startsAt")
	}
	if c.EndsAt, ok = parsePublishedAt(req.EndsAt); !ok || c.EndsAt <= c.StartsAt {
		return c, BadRequest("Das Ende muss nach dem Beginn liegen.").On("endsAt")
	}
	if c.Prize, err = trimmedText(req.Prize, "prize", "Der Preis", maxContestPrize); err != nil {
		return c, err
	}
	if c.Question, err = trimmedText(req.Question, "question", "Die Frage", maxContestQuestion); err != nil {
		return c, err
	}
	if c.CorrectAnswer, err = trimmedText(req.CorrectAnswer, "correctAnswer", "Die richtige Antwort", maxContestAnswer); err != nil {
		return c, err
	}
	if c.CorrectAnswer != nil && c.Question == nil {
		return c, BadRequest("Eine richtige Antwort braucht eine Frage.").On("correctAnswer")
	}
	return c, nil
}

func contestError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoContest):
		return NotFound("Dieses Gewinnspiel gibt es nicht.")
	case errors.Is(err, store.ErrContestSlug):
		return Conflict("Ein anderes Gewinnspiel hat schon diese Adresse.").On("slug")
	case errors.Is(err, store.ErrNoContestEntry):
		return NotFound("Diese Teilnahme gibt es nicht.")
	case errors.Is(err, store.ErrContestNotEnded):
		return Conflict("Das Gewinnspiel läuft noch. Gezogen wird erst nach dem Ende.")
	case errors.Is(err, store.ErrNoEntriesToDraw):
		return Conflict("Es gibt keine gültige Teilnahme mehr, die gezogen werden kann, oder alle Gewinner stehen fest.")
	case errors.Is(err, store.ErrNoOneToNotify):
		return Conflict("Es gibt keinen Gewinner, der noch auf seinen Preis wartet.")
	case errors.Is(err, store.ErrNoContestAddress):
		return errNoKit
	case errors.Is(err, store.ErrNotWinner):
		return Conflict("Diese Teilnahme hat nicht gewonnen.")
	}
	return err
}

func (a *API) adminCreateContest(w http.ResponseWriter, r *http.Request) error {
	var req contestRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	c, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateContest(r.Context(), c, &accountFrom(r).ID, a.now())
	if err != nil {
		return contestError(err)
	}
	return a.writeAdminContests(w, r, id)
}

func pathContest(r *http.Request) (int64, error) {
	return pathID(r, "id", "Dieses Gewinnspiel gibt es nicht.")
}

func (a *API) adminUpdateContest(w http.ResponseWriter, r *http.Request) error {
	id, err := pathContest(r)
	if err != nil {
		return err
	}
	var req contestRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	c, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateContest(r.Context(), id, c, &accountFrom(r).ID, a.now()); err != nil {
		return contestError(err)
	}
	return a.writeAdminContests(w, r, id)
}

func (a *API) adminDeleteContest(w http.ResponseWriter, r *http.Request) error {
	id, err := pathContest(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteContest(r.Context(), id, &accountFrom(r).ID); err != nil {
		return contestError(err)
	}
	return a.writeAdminContests(w, r, 0)
}

type adminEntryJSON struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Answer       *string `json:"answer"`
	CreatedAt    string  `json:"createdAt"`
	Valid        bool    `json:"valid"`
	Disqualified bool    `json:"disqualified"`
	Winner       bool    `json:"winner"`
	WonAt        *string `json:"wonAt"`
	NotifiedAt   *string `json:"notifiedAt"`
	HasAddress   bool    `json:"hasAddress"`
	AddressAt    *string `json:"addressAt"`
	ShippedAt    *string `json:"shippedAt"`
}

type adminEntriesResponse struct {
	Contest         adminContestJSON `json:"contest"`
	Entries         []adminEntryJSON `json:"entries"`
	ShippingEnabled bool             `json:"shippingEnabled"`
	Mail            bool             `json:"mail"`
}

func (a *API) writeEntries(w http.ResponseWriter, r *http.Request, id int64) error {
	c, err := a.store.Contest(r.Context(), id)
	if err != nil {
		return contestError(err)
	}
	list, err := a.store.ContestEntries(r.Context(), id)
	if err != nil {
		return err
	}
	out := adminEntriesResponse{Contest: toAdminContest(c, a.now()), Entries: make([]adminEntryJSON, len(list)), ShippingEnabled: a.secrets != nil, Mail: a.mailOn()}
	for i, e := range list {
		out.Entries[i] = adminEntryJSON{e.ID, e.Name, e.Email, e.Answer, e.CreatedAt, e.Valid(c), e.DisqualifiedAt != nil, e.WonAt != nil,
			e.WonAt, e.NotifiedAt, e.HasAddress, e.AddressAt, e.ShippedAt}
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminContestEntries(w http.ResponseWriter, r *http.Request) error {
	id, err := pathContest(r)
	if err != nil {
		return err
	}
	return a.writeEntries(w, r, id)
}

func (a *API) adminDrawContest(w http.ResponseWriter, r *http.Request) error {
	id, err := pathContest(r)
	if err != nil {
		return err
	}
	if _, err := a.store.DrawWinners(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		return contestError(err)
	}
	return a.writeEntries(w, r, id)
}

const WinnerMailSubject = "Inkwell: Du hast gewonnen!"

func WinnerMailBody(name, contest, link string) string {
	return fmt.Sprintf(`Hallo %s,

beim Gewinnspiel „%s“ bist du als Gewinner gezogen worden. Glückwunsch!

Damit wir dir deinen Preis schicken können, trag bitte hier deine
Versandadresse ein:

%s

Wir nutzen die Adresse nur für den Versand und löschen sie, sobald der
Preis unterwegs ist.
`, name, contest, link)
}

type winnerLinkJSON struct {
	EntryID int64  `json:"entryId"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Mailed  bool   `json:"mailed"`
}

func (a *API) sendMail(ctx context.Context, to, subject, body string) bool {
	if !a.mailOn() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := a.mail.Send(ctx, to, subject, body); err != nil {
		log.Printf("mail: %v", err)
		return false
	}
	return true
}

// adminNotifyWinners mails each waiting winner a new shipping link and gives
// the admin the links too, to pass on by hand where no mail went out.
func (a *API) adminNotifyWinners(w http.ResponseWriter, r *http.Request) error {
	if a.secrets == nil {
		return errKitOff
	}
	id, err := pathContest(r)
	if err != nil {
		return err
	}
	c, err := a.store.Contest(r.Context(), id)
	if err != nil {
		return contestError(err)
	}
	links, err := a.store.NotifyWinners(r.Context(), id, &accountFrom(r).ID, a.now())
	if err != nil {
		return contestError(err)
	}
	out := struct {
		Links []winnerLinkJSON `json:"links"`
	}{make([]winnerLinkJSON, len(links))}
	for i, l := range links {
		url := a.publicURL + "/gewinnspiel/versand#" + l.Token
		out.Links[i] = winnerLinkJSON{l.EntryID, l.Name, url, a.sendMail(r.Context(), l.Email, WinnerMailSubject, WinnerMailBody(l.Name, c.Title, url))}
	}
	writeJSON(w, out)
	return nil
}

func pathEntry(r *http.Request) (int64, int64, error) {
	id, err := pathContest(r)
	if err != nil {
		return 0, 0, err
	}
	entry, err := pathID(r, "entry", "Diese Teilnahme gibt es nicht.")
	return id, entry, err
}

func (a *API) adminDisqualifyEntry(w http.ResponseWriter, r *http.Request) error {
	id, entry, err := pathEntry(r)
	if err != nil {
		return err
	}
	var req struct {
		Disqualified bool `json:"disqualified"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.SetEntryDisqualified(r.Context(), id, entry, req.Disqualified, &accountFrom(r).ID, a.now()); err != nil {
		return contestError(err)
	}
	return a.writeEntries(w, r, id)
}

func (a *API) adminRevealContestAddress(w http.ResponseWriter, r *http.Request) error {
	if a.secrets == nil {
		return errKitOff
	}
	id, entry, err := pathEntry(r)
	if err != nil {
		return err
	}
	sealed, err := a.store.RevealContestAddress(r.Context(), id, entry, &accountFrom(r).ID)
	if err != nil {
		return contestError(err)
	}
	plain, err := a.secrets.Open(sealed, contestAddressContext(entry))
	var addr addressJSON
	if err == nil {
		err = json.Unmarshal(plain, &addr)
	}
	if err != nil {
		return Conflict("Die Adresse lässt sich mit dem jetzigen Schlüssel nicht entschlüsseln. Schick dem Gewinner einen neuen Link.")
	}
	writeJSON(w, struct {
		Address addressJSON `json:"address"`
	}{addr})
	return nil
}

func (a *API) adminShipContestPrize(w http.ResponseWriter, r *http.Request) error {
	id, entry, err := pathEntry(r)
	if err != nil {
		return err
	}
	if err := a.store.ShipContestPrize(r.Context(), id, entry, &accountFrom(r).ID, a.now()); err != nil {
		return contestError(err)
	}
	return a.writeEntries(w, r, id)
}
