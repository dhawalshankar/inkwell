package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/auth"
	"inkwell/internal/mail"
	"inkwell/internal/store"
)

// The session cookie. With an https public URL it carries the __Host- prefix,
// which makes browsers insist on Secure, Path=/ and no Domain.
func (a *API) cookieName() string {
	if a.secure {
		return "__Host-inkwell_session"
	}
	return "inkwell_session"
}

func (a *API) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: a.cookieName(), Value: token, Path: "/", MaxAge: int(store.SessionMax / time.Second),
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (a *API) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: a.cookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (a *API) sessionToken(r *http.Request) string {
	c, err := r.Cookie(a.cookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

// account is the logged-in account, or nil.
func (a *API) account(r *http.Request) (*store.Account, error) {
	token := a.sessionToken(r)
	if token == "" {
		return nil, nil
	}
	acc, err := a.store.Session(r.Context(), token, a.now())
	if errors.Is(err, store.ErrNoAccount) {
		return nil, nil
	}
	return acc, err
}

type accountKey struct{}

// accountFrom is the account authed put in the request's context.
func accountFrom(r *http.Request) *store.Account {
	acc, _ := r.Context().Value(accountKey{}).(*store.Account)
	return acc
}

// authed lets only a logged-in account through, with role if it isn't empty
// (admins pass every role check). Its responses are never cached.
func (a *API) authed(role string, h handlerFunc) http.Handler {
	return handlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Cache-Control", "no-store")
		acc, err := a.account(r)
		if err != nil {
			return err
		}
		if acc == nil {
			return Unauthorized("Bitte melde dich an.")
		}
		if role != "" && !acc.HasRole(role) && !acc.HasRole("admin") {
			return Forbidden("Dafür fehlt deinem Konto die Berechtigung.")
		}
		return h(w, r.WithContext(context.WithValue(r.Context(), accountKey{}, acc)))
	})
}

// mutation guards a request that changes state: it must come from our own pages
// (Sec-Fetch-Site, else Origin) and carry JSON, which a cross-site form can't
// send without a CORS preflight that we never answer. With the SameSite=Lax
// cookie this is the CSRF protection; there are no CSRF tokens.
func (a *API) mutation(h handlerFunc) handlerFunc {
	return a.mutationUpTo(16<<10, h)
}

func (a *API) mutationUpTo(limit int64, h handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.sameSite(r); err != nil {
			return err
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			return &Error{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Erwartet JSON."}
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		return h(w, r)
	}
}

// sameSite refuses a request another site's page sent.
func (a *API) sameSite(r *http.Request) error {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return Forbidden("Anfrage von einer fremden Seite abgelehnt.")
	}
	if origin := r.Header.Get("Origin"); origin != "" && !a.ownOrigin(origin, r.Host) {
		return Forbidden("Anfrage von einer fremden Seite abgelehnt.")
	}
	return nil
}

// ownOrigin accepts the public URL's origin and the request's own host (the
// Vite dev proxy and tests, which reach us under another host).
func (a *API) ownOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if pub, err := url.Parse(a.publicURL); err == nil && u.Scheme == pub.Scheme && u.Host == pub.Host {
		return true
	}
	return u.Host == host
}

func decodeBody(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return BadRequest("Die Anfrage ist kein gültiges JSON.")
	}
	return nil
}

// clientIP is the address the request came from. Behind Pangolin the
// connection is from the proxy, which appends the client's address to
// X-Forwarded-For; earlier entries come from the client and can't be trusted,
// so the last one is used.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var tooMany = &Error{Status: http.StatusTooManyRequests, Code: "too_many_requests", Message: "Zu viele Versuche. Bitte warte ein paar Minuten."}

var errLinkInvalid = &Error{Status: http.StatusGone, Code: "link_invalid", Message: "Dieser Link ist ungültig, abgelaufen oder wurde schon benutzt."}

type accountJSON struct {
	ID    int64    `json:"id"`
	Email string   `json:"email"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

func toAccountJSON(acc *store.Account) *accountJSON {
	if acc == nil {
		return nil
	}
	return &accountJSON{ID: acc.ID, Email: acc.Email, Name: acc.Name, Roles: acc.Roles}
}

type meResponse struct {
	Account *accountJSON `json:"account"`
}

// me answers 200 with account null when nobody is logged in, so every page
// load of an anonymous visitor doesn't show up as a failed request.
func (a *API) me(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	acc, err := a.account(r)
	if err != nil {
		return err
	}
	if acc == nil && a.sessionToken(r) != "" {
		a.clearSession(w)
	}
	writeJSON(w, meResponse{toAccountJSON(acc)})
	return nil
}

// Login attempts, counted before the password is checked and taken back when
// it was right, so only failures remain. The tight limit is per email from one
// address: someone guessing from elsewhere can't lock the owner out. The
// per-email limit over all addresses is looser and only bounds guessing spread
// over many addresses.
const (
	loginWindow       = 15 * time.Minute
	loginPerEmailAddr = 5
	loginPerEmail     = 50
	loginPerIP        = 20
	// Reset mails: per address and per email, requests within the window.
	resetWindow   = time.Hour
	resetPerEmail = 3
	resetPerIP    = 10
)

func (a *API) login(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	email := store.NormalizeEmail(req.Email)
	if email == "" || req.Password == "" {
		return BadRequest("Bitte gib E-Mail und Passwort ein.")
	}
	now, ip := a.now(), clientIP(r)
	keys := []limitKey{
		{"login-email-ip:" + email + "|" + ip, loginPerEmailAddr},
		{"login-email:" + email, loginPerEmail},
		{"login-ip:" + ip, loginPerIP},
	}
	if !a.limits.take(now, loginWindow, keys...) {
		return tooMany
	}
	// undo takes the attempt back: it succeeded, or failed before checking anything.
	undo := func() {
		for _, k := range keys {
			a.limits.undo(k.key)
		}
	}

	acc, err := a.store.AccountByEmail(r.Context(), email)
	var ok bool
	switch {
	case errors.Is(err, store.ErrNoAccount) || (err == nil && (acc.PasswordHash == "" || acc.Disabled)):
		err = auth.VerifyDummy(r.Context(), req.Password)
	case err == nil:
		ok, err = auth.Verify(r.Context(), acc.PasswordHash, req.Password)
	}
	if err != nil {
		undo()
		return err
	}
	if !ok {
		// Recorded for unknown emails too, so a failure costs the same either
		// way and its timing doesn't tell whether the account exists.
		var by *int64
		if acc != nil {
			by = &acc.ID
		}
		if err := a.store.Audit(r.Context(), by, "account.login_failed", email, map[string]any{"ip": ip}); err != nil {
			return err
		}
		return Unauthorized("E-Mail oder Passwort stimmt nicht.")
	}
	undo()
	token, err := a.store.Login(r.Context(), acc.ID, now)
	if err != nil {
		return err
	}
	a.setSession(w, token)
	writeJSON(w, meResponse{toAccountJSON(acc)})
	return nil
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) error {
	if token := a.sessionToken(r); token != "" {
		if err := a.store.Logout(r.Context(), token); err != nil {
			return err
		}
	}
	a.clearSession(w)
	writeJSON(w, meResponse{nil})
	return nil
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	acc := accountFrom(r)
	now := a.now()
	// Counted before the check, like login, and taken back if it was right.
	key := fmt.Sprintf("password:%d", acc.ID)
	if !a.limits.take(now, loginWindow, limitKey{key, loginPerEmailAddr}) {
		return tooMany
	}
	ok, err := auth.Verify(r.Context(), acc.PasswordHash, req.Current)
	if err != nil {
		a.limits.undo(key)
		return err
	}
	if !ok {
		return &Error{Status: http.StatusBadRequest, Code: "wrong_password", Message: "Das aktuelle Passwort stimmt nicht."}
	}
	a.limits.undo(key)
	if err := auth.CheckPassword(req.Password); err != nil {
		return BadRequest(err.Error())
	}
	hash, err := auth.Hash(r.Context(), req.Password)
	if err != nil {
		return err
	}
	token, err := a.store.ChangePassword(r.Context(), acc.ID, hash, now)
	if err != nil {
		return err
	}
	a.setSession(w, token)
	writeJSON(w, meResponse{toAccountJSON(acc)})
	return nil
}

// resetRequest always answers the same, so it doesn't tell whether an account
// exists; the mail is sent in the background for the same reason.
func (a *API) resetRequest(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	email := store.NormalizeEmail(req.Email)
	if !strings.Contains(email, "@") {
		return BadRequest("Bitte gib deine E-Mail-Adresse ein.")
	}
	now := a.now()
	emailKey, ipKey := "reset-email:"+email, "reset-ip:"+clientIP(r)
	if !a.limits.take(now, resetWindow, limitKey{ipKey, resetPerIP}) {
		return tooMany
	}
	done := func() error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if !a.limits.take(now, resetWindow, limitKey{emailKey, resetPerEmail}) {
		return done()
	}

	acc, err := a.store.AccountByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNoAccount) || (err == nil && (acc.PasswordHash == "" || acc.Disabled)) {
		return done()
	}
	if err != nil {
		return err
	}
	if _, off := a.mail.(mail.Off); off {
		log.Printf("password reset requested for account %d, but mail is off (SMTP_HOST unset); `account reset` prints a link", acc.ID)
		return done()
	}
	token, err := a.store.ResetLink(r.Context(), acc.ID, &acc.ID, now)
	if err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := a.mail.Send(ctx, acc.Email, ResetMailSubject, ResetMailBody(acc.Name, a.ResetURL(token))); err != nil {
			log.Printf("reset mail for account %d: %v", acc.ID, err)
		}
	}()
	return done()
}

const ResetMailSubject = "Inkwell: Passwort zurücksetzen"

func ResetMailBody(name, link string) string {
	greeting := "Hallo,"
	if name != "" {
		greeting = "Hallo " + name + ","
	}
	return fmt.Sprintf(`%s

für dein Inkwell-Konto wurde ein neues Passwort angefordert. Über diesen Link
legst du es fest; er gilt eine Stunde und nur einmal:

%s

Wenn du das nicht warst, kannst du diese Mail ignorieren. Dein Passwort bleibt
dann, wie es ist.
`, greeting, link)
}

// Link tokens go in the URL's fragment, which browsers never send: opening the
// page doesn't put the token into a proxy's access log. The page reads it and
// sends it to the API in a request body (link, reset, signup).
func (a *API) ResetURL(token string) string  { return a.publicURL + "/passwort-reset#" + token }
func (a *API) InviteURL(token string) string { return a.publicURL + "/account-signup#" + token }
func (a *API) ManagerInviteURL(token string) string {
	return a.publicURL + "/manager-signup#" + token
}

type linkResponse struct {
	Kind  string `json:"kind"`
	Email string `json:"email"`
	Name  string `json:"name"`
	// The teams the account manages, for the manager signup page.
	Teams []teamRefJSON `json:"teams"`
}

type teamRefJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// link describes a valid invite or reset link, for the page that uses it. The
// token travels in the body rather than the path, so it stays out of access logs.
func (a *API) link(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Kind  string `json:"kind"`
		Token string `json:"token"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Kind != store.TokenInvite && req.Kind != store.TokenReset {
		return BadRequest("Unbekannte Art von Link.")
	}
	acc, err := a.store.TokenAccount(r.Context(), req.Kind, req.Token, a.now())
	if errors.Is(err, store.ErrBadToken) || errors.Is(err, store.ErrNoAccount) {
		return errLinkInvalid
	}
	if err != nil {
		return err
	}
	managed, err := a.store.ManagedTeams(r.Context(), acc.ID)
	if err != nil {
		return err
	}
	teams := make([]teamRefJSON, len(managed))
	for i, t := range managed {
		teams[i] = teamRefJSON{t.Slug, t.Name}
	}
	writeJSON(w, linkResponse{req.Kind, acc.Email, acc.Name, teams})
	return nil
}

const maxNameLen = 60

func (a *API) useLink(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req struct {
			Token    string `json:"token"`
			Name     string `json:"name"`
			Password string `json:"password"`
		}
		if err := decodeBody(r, &req); err != nil {
			return err
		}
		name := strings.Join(strings.Fields(req.Name), " ")
		if kind == store.TokenInvite {
			if name == "" {
				return BadRequest("Bitte gib deinen Namen ein.")
			}
			if utf8.RuneCountInString(name) > maxNameLen {
				return BadRequest(fmt.Sprintf("Der Name darf höchstens %d Zeichen lang sein.", maxNameLen))
			}
		} else {
			name = ""
		}
		if err := auth.CheckPassword(req.Password); err != nil {
			return BadRequest(err.Error())
		}
		// Checked before hashing, so a bad link doesn't cost a hash.
		if _, err := a.store.TokenAccount(r.Context(), kind, req.Token, a.now()); err != nil {
			if errors.Is(err, store.ErrBadToken) || errors.Is(err, store.ErrNoAccount) {
				return errLinkInvalid
			}
			return err
		}
		hash, err := auth.Hash(r.Context(), req.Password)
		if err != nil {
			return err
		}
		acc, token, err := a.store.UseToken(r.Context(), kind, req.Token, name, hash, a.now())
		if errors.Is(err, store.ErrBadToken) || errors.Is(err, store.ErrNoAccount) {
			return errLinkInvalid
		}
		if err != nil {
			return err
		}
		a.setSession(w, token)
		writeJSON(w, meResponse{toAccountJSON(acc)})
		return nil
	}
}
