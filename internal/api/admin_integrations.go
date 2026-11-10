package api

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	netmail "net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/mail"
	"inkwell/internal/settings"
)

// /admin/integrationen: the SMTP server, the Discord webhooks and the Twitch
// app, set up by an admin instead of in the env file. A stored setting wins
// over the env file's values; "reset" drops it so those apply again.
// Passwords, webhook URLs and the client secret are write-only: the answer
// only says whether one is stored.

func (a *API) routeAdminIntegrations(admin func(handlerFunc) http.Handler) {
	base := "/api/admin/integrations"
	a.mux.Handle("GET "+base, admin(a.adminIntegrations))
	a.mux.Handle("POST "+base+"/mail", admin(a.mutation(a.saveMailSettings)))
	a.mux.Handle("POST "+base+"/mail/test", admin(a.mutation(a.testMail)))
	a.mux.Handle("POST "+base+"/discord", admin(a.mutation(a.saveDiscordSettings)))
	a.mux.Handle("POST "+base+"/discord/test", admin(a.mutation(a.testDiscord)))
	a.mux.Handle("POST "+base+"/twitch", admin(a.mutation(a.saveTwitchSettings)))
	a.mux.Handle("POST "+base+"/{key}/reset", admin(a.mutation(a.resetSettings)))
}

// Where an integration's values come from.
const (
	sourceSettings = "settings"
	sourceEnv      = "env"
	sourceLog      = "log"
	sourceOff      = "off"
)

type mailSettingsJSON struct {
	Source      string  `json:"source"`
	Host        string  `json:"host"`
	Port        string  `json:"port"`
	User        string  `json:"user"`
	From        string  `json:"from"`
	HasPassword bool    `json:"hasPassword"`
	UpdatedAt   *string `json:"updatedAt"`
	Error       *string `json:"error"`
}

type discordSettingsJSON struct {
	Source string `json:"source"`
	// Which purposes have a webhook of their own (default: the rest).
	Hooks     map[string]bool `json:"hooks"`
	Env       bool            `json:"env"`
	UpdatedAt *string         `json:"updatedAt"`
	Error     *string         `json:"error"`
}

type twitchSettingsJSON struct {
	Source      string  `json:"source"`
	ClientID    string  `json:"clientId"`
	HasSecret   bool    `json:"hasSecret"`
	RedirectURL string  `json:"redirectUrl"`
	UpdatedAt   *string `json:"updatedAt"`
	Error       *string `json:"error"`
}

type integrationsJSON struct {
	// INKWELL_SECRET_KEY is set: without it no secret can be stored.
	SecretKey bool                `json:"secretKey"`
	Mail      mailSettingsJSON    `json:"mail"`
	Discord   discordSettingsJSON `json:"discord"`
	Twitch    twitchSettingsJSON  `json:"twitch"`
}

var errNoSettings = Conflict("Die Einstellungen sind auf diesem Server aus.")

const unreadableSecrets = "Die gespeicherten Zugangsdaten sind mit einem anderen INKWELL_SECRET_KEY versiegelt. Trag sie neu ein."

func settingsError(err error) *string {
	if err == nil {
		return nil
	}
	msg := unreadableSecrets
	if !errors.Is(err, settings.ErrUnreadable) {
		msg = "Die Einstellung lässt sich nicht lesen."
		log.Printf("settings: %v", err)
	}
	return &msg
}

func (a *API) updatedAt(ctx context.Context, key string) *string {
	st, err := a.store.Setting(ctx, key)
	if err != nil || st == nil {
		return nil
	}
	return &st.UpdatedAt
}

func (a *API) integrations(ctx context.Context) integrationsJSON {
	s := a.settings
	out := integrationsJSON{SecretKey: a.secrets != nil}

	m, msec, found, err := settings.Load[settings.Mail, settings.MailSecrets](ctx, s, "mail")
	out.Mail = mailSettingsJSON{Source: sourceSettings, Host: m.Host, Port: m.Port, User: m.User, From: m.From,
		HasPassword: msec.Pass != "", UpdatedAt: a.updatedAt(ctx, "mail"), Error: settingsError(err)}
	if !found {
		out.Mail = mailSettingsJSON{Source: sourceOff}
		switch env := s.EnvMail.(type) {
		case mail.SMTP:
			out.Mail = mailSettingsJSON{Source: sourceEnv, Host: env.Host, Port: env.Port, User: env.User, From: env.From, HasPassword: env.Pass != ""}
		case mail.Log:
			out.Mail.Source = sourceLog
		}
	}

	_, hooks, found, err := settings.Load[struct{}, settings.DiscordSecrets](ctx, s, "discord")
	out.Discord = discordSettingsJSON{Source: sourceSettings, Hooks: map[string]bool{}, Env: s.EnvDiscord != "",
		UpdatedAt: a.updatedAt(ctx, "discord"), Error: settingsError(err)}
	for _, p := range settings.DiscordPurposes {
		out.Discord.Hooks[p] = hooks[p] != ""
	}
	if !found || len(hooks) == 0 && err == nil {
		out.Discord.Source = sourceOff
		if out.Discord.Env {
			out.Discord.Source = sourceEnv
		}
	}

	t, tsec, found, err := settings.Load[settings.Twitch, settings.TwitchSecrets](ctx, s, "twitch")
	out.Twitch = twitchSettingsJSON{Source: sourceSettings, ClientID: t.ClientID, HasSecret: tsec.ClientSecret != "",
		RedirectURL: a.twitchRedirectURI(), UpdatedAt: a.updatedAt(ctx, "twitch"), Error: settingsError(err)}
	if !found {
		out.Twitch = twitchSettingsJSON{Source: sourceOff, RedirectURL: a.twitchRedirectURI()}
		if a.twitch != nil {
			out.Twitch.Source, out.Twitch.ClientID, out.Twitch.HasSecret = sourceEnv, a.twitch.ClientID, a.twitch.ClientSecret != ""
		}
	}
	return out
}

func (a *API) adminIntegrations(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	writeJSON(w, a.integrations(r.Context()))
	return nil
}

// A secret field: absent or null keeps the stored one, "" removes it.
type secretField = *string

func saveError(err error) error {
	if errors.Is(err, settings.ErrNoKey) {
		return Conflict("Zugangsdaten lassen sich erst speichern, wenn der Server einen INKWELL_SECRET_KEY hat.")
	}
	if errors.Is(err, settings.ErrUnreadable) {
		return Conflict(unreadableSecrets)
	}
	return err
}

func (a *API) saveMailSettings(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	var req struct {
		settings.Mail
		Password secretField `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	m := settings.Mail{Host: strings.TrimSpace(req.Host), Port: strings.TrimSpace(req.Port), User: strings.TrimSpace(req.User), From: strings.TrimSpace(req.From)}
	if m.Port == "" {
		m.Port = "587"
	}
	switch {
	case m.Host == "" || len(m.Host) > 253 || strings.ContainsAny(m.Host, " /:@"):
		return BadRequest("Gib den Namen des SMTP-Servers an, z. B. smtp.example.org.").On("host")
	case !validPort(m.Port):
		return BadRequest("Der Port ist eine Zahl von 1 bis 65535 (meist 587, oder 465 für TLS).").On("port")
	case len(m.User) > 200:
		return BadRequest("Der Benutzername ist zu lang.").On("user")
	}
	if from, err := netmail.ParseAddress(m.From); err != nil || len(m.From) > 200 {
		return BadRequest("Gib die Absenderadresse an, z. B. Liga <liga@example.org>.").On("from")
	} else {
		m.From = from.String()
	}
	ctx := r.Context()
	_, sec, _, err := settings.Load[settings.Mail, settings.MailSecrets](ctx, a.settings, "mail")
	var changed []string
	if req.Password != nil {
		sec, err, changed = settings.MailSecrets{Pass: *req.Password}, nil, []string{"password"}
		if len(sec.Pass) > 500 {
			return BadRequest("Das Passwort ist zu lang.").On("password")
		}
	}
	if err != nil {
		return saveError(err)
	}
	if err := settings.Save(ctx, a.settings, "mail", m, sec, sec.Pass == "", changed, &accountFrom(r).ID, a.now()); err != nil {
		return saveError(err)
	}
	writeJSON(w, a.integrations(ctx))
	return nil
}

func validPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1 && n <= 65535
}

// testMail sends a test mail to the admin, through what the server would
// use now, and answers with the server's error if it fails.
func (a *API) testMail(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	acc := accountFrom(r)
	snd, err := a.settings.MailSender(ctx)
	if err != nil {
		return saveError(err)
	}
	if !mail.On(ctx, snd) {
		return Conflict("Es ist kein Mailserver eingerichtet.")
	}
	if err := snd.Send(ctx, acc.Email, TestMailSubject, TestMailBody(acc.Name, a.publicURL)); err != nil {
		return &Error{Status: http.StatusBadGateway, Code: "mail", Message: "Die Testmail ging nicht raus: " + err.Error()}
	}
	writeJSON(w, struct {
		To string `json:"to"`
	}{acc.Email})
	return nil
}

// Discord's webhook URLs: https://discord.com/api/webhooks/<id>/<token>.
func validWebhook(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || len(s) > 300 {
		return false
	}
	host := u.Hostname()
	if net.ParseIP(host) != nil {
		return false
	}
	return slices.Contains([]string{"discord.com", "discordapp.com", "canary.discord.com", "ptb.discord.com"}, host) &&
		strings.HasPrefix(u.Path, "/api/webhooks/")
}

func (a *API) saveDiscordSettings(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	var req struct {
		Hooks map[string]secretField `json:"hooks"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	_, hooks, _, err := settings.Load[struct{}, settings.DiscordSecrets](ctx, a.settings, "discord")
	if err != nil {
		// Unreadable hooks can only be replaced, all at once.
		hooks = settings.DiscordSecrets{}
	}
	if hooks == nil {
		hooks = settings.DiscordSecrets{}
	}
	var changed []string
	for p, v := range req.Hooks {
		if !slices.Contains(settings.DiscordPurposes, p) {
			return BadRequest("Diesen Discord-Kanal gibt es nicht.")
		}
		if v == nil {
			continue
		}
		u := strings.TrimSpace(*v)
		if u != "" && !validWebhook(u) {
			return BadRequest("Das ist keine Discord-Webhook-Adresse (https://discord.com/api/webhooks/…).").On("hooks." + p)
		}
		if u == "" {
			delete(hooks, p)
		} else {
			hooks[p] = u
		}
		changed = append(changed, p)
	}
	slices.Sort(changed)
	if err := settings.Save(ctx, a.settings, "discord", struct{}{}, hooks, len(hooks) == 0, changed, &accountFrom(r).ID, a.now()); err != nil {
		return saveError(err)
	}
	writeJSON(w, a.integrations(ctx))
	return nil
}

// testDiscord posts a test message through the webhook a purpose uses now.
func (a *API) testDiscord(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	var req struct {
		Purpose string `json:"purpose"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if !slices.Contains(settings.DiscordPurposes, req.Purpose) {
		return BadRequest("Diesen Discord-Kanal gibt es nicht.").On("purpose")
	}
	hook := a.settings.Webhook(r.Context(), req.Purpose)
	if hook == nil {
		return Conflict("Für diesen Zweck ist kein Discord-Webhook eingerichtet.")
	}
	if err := hook.Post(r.Context(), TestDiscordMessage(accountFrom(r).Name)); err != nil {
		return &Error{Status: http.StatusBadGateway, Code: "discord", Message: "Discord hat die Testnachricht nicht angenommen: " + err.Error()}
	}
	writeJSON(w, struct{}{})
	return nil
}

func (a *API) saveTwitchSettings(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	var req struct {
		ClientID     string      `json:"clientId"`
		ClientSecret secretField `json:"clientSecret"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t := settings.Twitch{ClientID: strings.TrimSpace(req.ClientID)}
	if t.ClientID == "" || len(t.ClientID) > 100 || strings.ContainsAny(t.ClientID, " /") {
		return BadRequest("Gib die Client-ID der Twitch-App an.").On("clientId")
	}
	ctx := r.Context()
	_, sec, _, err := settings.Load[settings.Twitch, settings.TwitchSecrets](ctx, a.settings, "twitch")
	var changed []string
	if req.ClientSecret != nil {
		sec, err, changed = settings.TwitchSecrets{ClientSecret: strings.TrimSpace(*req.ClientSecret)}, nil, []string{"clientSecret"}
		if len(sec.ClientSecret) > 200 {
			return BadRequest("Das Client-Secret ist zu lang.").On("clientSecret")
		}
	}
	if err != nil {
		return saveError(err)
	}
	if sec.ClientSecret == "" {
		return BadRequest("Gib das Client-Secret der Twitch-App an.").On("clientSecret")
	}
	if err := settings.Save(ctx, a.settings, "twitch", t, sec, false, changed, &accountFrom(r).ID, a.now()); err != nil {
		return saveError(err)
	}
	writeJSON(w, a.integrations(ctx))
	return nil
}

func (a *API) resetSettings(w http.ResponseWriter, r *http.Request) error {
	if a.settings == nil {
		return errNoSettings
	}
	key := r.PathValue("key")
	if !slices.Contains([]string{"mail", "discord", "twitch"}, key) {
		return NotFound("Diese Einstellung gibt es nicht.")
	}
	if err := a.store.ResetSetting(r.Context(), key, &accountFrom(r).ID); err != nil {
		return err
	}
	writeJSON(w, a.integrations(r.Context()))
	return nil
}

const TestMailSubject = "Inkwell: Testmail"

func TestMailBody(name, publicURL string) string {
	greeting := "Hallo,"
	if name != "" {
		greeting = "Hallo " + name + ","
	}
	return greeting + `

diese Mail kommt aus den Integrationen von Inkwell (` + publicURL + `/admin/integrationen).
Wenn du sie liest, ist der Mailserver richtig eingerichtet.`
}

func TestDiscordMessage(by string) string {
	return "Testnachricht aus Inkwell (" + by + "): Dieser Webhook ist richtig eingerichtet."
}
