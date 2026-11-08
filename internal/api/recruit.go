package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
)

// Recruit links (/r#<token>). The original took open applications from
// judges and streamers on /mitmachen (POST /api/recruit/{judge|streamer},
// which made an inactive account and answered a judge test token). Accounts
// here exist only by invite, so an application needs an admin's recruit link,
// and the admin invites the applicant afterwards. The path, the fields and
// testToken are the original's; token is added, password is gone.

func (a *API) routeRecruit() {
	a.mux.Handle("POST /api/recruit", a.mutation(a.recruitLink))
	a.mux.Handle("POST /api/recruit/{kind}", a.mutation(a.recruitApply))
}

func (a *API) routeAdminRecruit(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/recruit", admin(a.adminRecruit))
	a.mux.Handle("POST /api/admin/recruit/links", admin(a.mutation(a.adminCreateRecruitLink)))
	a.mux.Handle("POST /api/admin/recruit/links/{id}/revoke", admin(a.mutation(a.adminRevokeRecruitLink)))
	a.mux.Handle("POST /api/admin/recruit/applications/{id}/invite", admin(a.mutation(a.adminInviteApplicant)))
	a.mux.Handle("POST /api/admin/recruit/applications/{id}/decline", admin(a.mutation(a.adminDeclineApplication)))
	a.mux.Handle("POST /api/admin/recruit/applications/{id}/delete", admin(a.mutation(a.adminDeleteApplication)))
}

const (
	recruitWindow  = time.Hour
	recruitPerAddr = 5

	maxRecruitName    = 80
	maxRecruitMessage = 2000
	maxRecruitDiscord = 40
	maxRecruitLabel   = 100
	maxRecruitDays    = 365
)

var errNoRecruitLink = NotFound("Dieser Link gilt nicht (mehr).")

func (a *API) recruitLink(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	l, err := a.store.RecruitLinkByToken(r.Context(), req.Token, a.now())
	if errors.Is(err, store.ErrNoRecruitLink) {
		return errNoRecruitLink
	}
	if err != nil {
		return err
	}
	writeJSON(w, struct {
		Kind      string `json:"kind"`
		Label     string `json:"label"`
		ExpiresAt string `json:"expiresAt"`
	}{l.Kind, l.Label, l.ExpiresAt})
	return nil
}

type applyRequest struct {
	Token     string `json:"token"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Discord   string `json:"discordUsername"`
	StreamURL string `json:"streamUrl"`
	Message   string `json:"message"`
	Website   string `json:"website"`
}

func (req applyRequest) settings(kind string) (store.RecruitApplicationSettings, error) {
	app := store.RecruitApplicationSettings{Name: strings.Join(strings.Fields(req.Name), " "), Email: store.NormalizeEmail(req.Email),
		Discord: strings.TrimSpace(req.Discord)}
	if kind == "streamer" {
		app.StreamURL = nonEmpty(strings.TrimSpace(req.StreamURL))
	}
	app.Message = nonEmpty(strings.TrimSpace(req.Message))
	switch {
	case app.Name == "":
		return app, BadRequest("Bitte gib deinen Namen ein.").On("name")
	case utf8.RuneCountInString(app.Name) > maxRecruitName:
		return app, BadRequest(fmt.Sprintf("Der Name darf höchstens %d Zeichen lang sein.", maxRecruitName)).On("name")
	case !strings.Contains(app.Email, "@") || len(app.Email) > maxContactEmail || strings.ContainsAny(app.Email, " \t\r\n"):
		return app, BadRequest("Bitte gib eine E-Mail-Adresse ein; an sie geht die Einladung.").On("email")
	case app.Discord == "" || len(app.Discord) > maxRecruitDiscord || !discordName.MatchString(app.Discord):
		return app, BadRequest("Bitte gib deinen Discord-Namen an, ohne @.").On("discordUsername")
	case app.StreamURL != nil && !isHTTPS(*app.StreamURL, maxSponsorURL):
		return app, BadRequest("Der Kanal muss eine https-Adresse sein.").On("streamUrl")
	case tooLong(app.Message, maxRecruitMessage):
		return app, BadRequest(fmt.Sprintf("Die Nachricht darf höchstens %d Zeichen lang sein.", maxRecruitMessage)).On("message")
	}
	return app, nil
}

func (a *API) recruitApply(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	if !slices.Contains(store.RecruitKinds, kind) {
		return errNoRecruitLink
	}
	var req applyRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Website != "" {
		writeJSON(w, struct {
			OK bool `json:"ok"`
		}{true})
		return nil
	}
	app, err := req.settings(kind)
	if err != nil {
		return err
	}
	now := a.now()
	if !a.limits.take(now, recruitWindow, limitKey{"recruit-ip:" + clientIP(r), recruitPerAddr}) {
		return tooMany
	}
	testToken, err := a.store.Apply(r.Context(), req.Token, kind, app, now)
	if errors.Is(err, store.ErrNoRecruitLink) {
		return errNoRecruitLink
	}
	if err != nil {
		return err
	}
	out := struct {
		OK        bool    `json:"ok"`
		TestToken *string `json:"testToken"`
	}{true, nonEmpty(testToken)}
	writeJSON(w, out)
	return nil
}

type recruitLinkJSON struct {
	ID        int64   `json:"id"`
	Kind      string  `json:"kind"`
	Label     string  `json:"label"`
	MaxUses   *int    `json:"maxUses"`
	Uses      int     `json:"uses"`
	CreatedAt string  `json:"createdAt"`
	ExpiresAt string  `json:"expiresAt"`
	RevokedAt *string `json:"revokedAt"`
	Usable    bool    `json:"usable"`
}

type applicationJSON struct {
	ID        int64         `json:"id"`
	Kind      string        `json:"kind"`
	Name      string        `json:"name"`
	Email     string        `json:"email"`
	Discord   string        `json:"discord"`
	StreamURL *string       `json:"streamUrl"`
	Message   *string       `json:"message"`
	LinkLabel *string       `json:"linkLabel"`
	CreatedAt string        `json:"createdAt"`
	Status    string        `json:"status"`
	HandledAt *string       `json:"handledAt"`
	Test      *testLinkJSON `json:"test"`
}

type adminRecruitResponse struct {
	Links        []recruitLinkJSON `json:"links"`
	Applications []applicationJSON `json:"applications"`
	Mail         bool              `json:"mail"`
	Invite       string            `json:"invite,omitempty"`
	Mailed       bool              `json:"mailed,omitempty"`
}

func (a *API) recruitList(r *http.Request) (adminRecruitResponse, error) {
	links, err := a.store.RecruitLinks(r.Context())
	if err != nil {
		return adminRecruitResponse{}, err
	}
	apps, err := a.store.RecruitApplications(r.Context())
	if err != nil {
		return adminRecruitResponse{}, err
	}
	now := a.now()
	out := adminRecruitResponse{Links: make([]recruitLinkJSON, len(links)), Applications: make([]applicationJSON, len(apps)), Mail: a.mailOn()}
	for i, l := range links {
		out.Links[i] = recruitLinkJSON{l.ID, l.Kind, l.Label, l.MaxUses, l.Uses, l.CreatedAt, l.ExpiresAt, l.RevokedAt, l.Usable(now)}
	}
	for i, app := range apps {
		out.Applications[i] = applicationJSON{app.ID, app.Kind, app.Name, app.Email, app.Discord, app.StreamURL, app.Message, app.LinkLabel,
			app.CreatedAt, app.Status, app.HandledAt, nil}
		if app.Test != nil {
			t := a.toTestLink(*app.Test)
			out.Applications[i].Test = &t
		}
	}
	return out, nil
}

func (a *API) adminRecruit(w http.ResponseWriter, r *http.Request) error {
	out, err := a.recruitList(r)
	if err != nil {
		return err
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminCreateRecruitLink(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Kind    string `json:"kind"`
		Label   string `json:"label"`
		MaxUses *int   `json:"maxUses"`
		Days    int    `json:"days"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	label := strings.Join(strings.Fields(req.Label), " ")
	switch {
	case !slices.Contains(store.RecruitKinds, req.Kind):
		return BadRequest("Bitte wähl, wen der Link sucht.").On("kind")
	case label == "":
		return BadRequest("Bitte gib dem Link einen Namen, etwa wo du ihn teilst.").On("label")
	case utf8.RuneCountInString(label) > maxRecruitLabel:
		return BadRequest(fmt.Sprintf("Der Name hat höchstens %d Zeichen.", maxRecruitLabel)).On("label")
	case req.MaxUses != nil && (*req.MaxUses < 1 || *req.MaxUses > 1000):
		return BadRequest("Ein Link gilt für 1 bis 1000 Bewerbungen, oder ohne Grenze.").On("maxUses")
	case req.Days < 1 || req.Days > maxRecruitDays:
		return BadRequest(fmt.Sprintf("Ein Link gilt 1 bis %d Tage.", maxRecruitDays)).On("days")
	}
	now := a.now()
	l, token, err := a.store.CreateRecruitLink(r.Context(), req.Kind, label, req.MaxUses, now.AddDate(0, 0, req.Days), &accountFrom(r).ID, now)
	if err != nil {
		return err
	}
	writeJSON(w, struct {
		Link recruitLinkJSON `json:"link"`
		URL  string          `json:"url"`
	}{recruitLinkJSON{l.ID, l.Kind, l.Label, l.MaxUses, l.Uses, l.CreatedAt, l.ExpiresAt, l.RevokedAt, true}, a.publicURL + "/r#" + token})
	return nil
}

func (a *API) adminRevokeRecruitLink(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diesen Link gibt es nicht.")
	if err != nil {
		return err
	}
	if err := a.store.RevokeRecruitLink(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		if errors.Is(err, store.ErrNoRecruitLink) {
			return NotFound("Diesen Link gibt es nicht.")
		}
		return err
	}
	return a.adminRecruit(w, r)
}

func applicationError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoRecruitApplication):
		return NotFound("Diese Bewerbung gibt es nicht.")
	case errors.Is(err, store.ErrApplicationHandled):
		return Conflict("Diese Bewerbung ist schon bearbeitet.")
	}
	return err
}

func (a *API) adminInviteApplicant(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Bewerbung gibt es nicht.")
	if err != nil {
		return err
	}
	by := accountFrom(r)
	app, token, err := a.store.InviteApplicant(r.Context(), id, &by.ID, a.now())
	if err != nil {
		return applicationError(err)
	}
	out, err := a.recruitList(r)
	if err != nil {
		return err
	}
	if token != "" {
		out.Invite = a.InviteURL(token)
		out.Mailed = a.sendMail(r.Context(), app.Email, InviteMailSubject, InviteMailBody(by.Name, out.Invite))
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminDeclineApplication(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Bewerbung gibt es nicht.")
	if err != nil {
		return err
	}
	if err := a.store.DeclineApplication(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
		return applicationError(err)
	}
	return a.adminRecruit(w, r)
}

func (a *API) adminDeleteApplication(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Bewerbung gibt es nicht.")
	if err != nil {
		return err
	}
	if err := a.store.DeleteApplication(r.Context(), id, &accountFrom(r).ID); err != nil {
		return applicationError(err)
	}
	return a.adminRecruit(w, r)
}
