package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/draft"
	"inkwell/internal/store"
	"inkwell/internal/twitch"
)

// The league's Twitch channels (Phase 5): an admin connects ltd1/ltd2
// through OAuth; the streamer of a match on one of them (or an admin) sets
// the title, runs a commercial or starts a raid. Tokens are only ever kept
// sealed and never logged.

func (a *API) routeTwitch() {
	admin := func(h handlerFunc) http.Handler { return a.authed("admin", h) }
	streamer := func(h handlerFunc) http.Handler { return a.authed("streamer", h) }
	a.mux.Handle("GET /api/admin/twitch", admin(a.adminTwitch))
	a.mux.Handle("GET /api/admin/twitch/connect/{channel}", admin(a.twitchConnect))
	a.mux.Handle("POST /api/admin/twitch/{channel}/disconnect", admin(a.mutation(a.twitchDisconnect)))
	// A top-level redirect from Twitch, so neither a mutation nor authed's
	// JSON errors: the state, bound to the admin's session, is the check.
	a.mux.Handle("GET /api/twitch/callback", handlerFunc(a.twitchCallback))
	match := "/api/streamer/matches/{id}/twitch"
	a.mux.Handle("POST "+match+"/title", streamer(a.mutation(a.twitchTitle)))
	a.mux.Handle("POST "+match+"/commercial", streamer(a.mutation(a.twitchCommercial)))
	a.mux.Handle("POST "+match+"/raid", streamer(a.mutation(a.twitchRaid)))
}

// WithTwitch turns on the Twitch features; they also need WithSecrets.
func (a *API) WithTwitch(c *twitch.Client) *API {
	a.twitch = c
	return a
}

func (a *API) twitchEnabled() bool { return a.twitch != nil && a.secrets != nil }

var (
	errTwitchOff    = Conflict("Twitch ist nicht verbunden.")
	errTwitchWindow = Conflict("Den Twitch-Kanal der Liga steuerst du nur von einer Stunde vor bis sechs Stunden nach Beginn des Matches.")
)

// A streamer may act on a league channel only around their match, so
// streaming a match doesn't hand them the channel for good.
const twitchAfter = 6 * time.Hour

const (
	maxTwitchTitle = 140
	twitchOK       = "/admin/streamer?twitch=ok"
	twitchFailed   = "/admin/streamer?twitch=error"
	// Refresh this long before Twitch would refuse the token.
	twitchTokenSlack = time.Minute
)

var (
	commercialLengths = []int{30, 60, 90, 120, 150, 180}
	twitchLogin       = regexp.MustCompile(`^[a-z0-9_]{1,25}$`)
)

func (a *API) twitchRedirectURI() string { return a.publicURL + "/api/twitch/callback" }

type twitchChannelJSON struct {
	Channel     string  `json:"channel"`
	Login       *string `json:"login"`
	ConnectedAt *string `json:"connectedAt"`
}

func (a *API) adminTwitch(w http.ResponseWriter, r *http.Request) error {
	connected, err := a.store.ConnectedTwitch(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Enabled  bool                `json:"enabled"`
		Channels []twitchChannelJSON `json:"channels"`
	}{Enabled: a.twitchEnabled(), Channels: []twitchChannelJSON{}}
	for _, ch := range store.LeagueChannels {
		c := twitchChannelJSON{Channel: ch}
		if tc, ok := connected[ch]; ok {
			c.Login, c.ConnectedAt = &tc.Login, &tc.ConnectedAt
		}
		out.Channels = append(out.Channels, c)
	}
	writeJSON(w, out)
	return nil
}

func pathChannel(r *http.Request) (string, error) {
	ch := r.PathValue("channel")
	if !slices.Contains(store.LeagueChannels, ch) {
		return "", NotFound("Diesen Ligakanal gibt es nicht.")
	}
	return ch, nil
}

func (a *API) twitchConnect(w http.ResponseWriter, r *http.Request) error {
	if err := a.sameSite(r); err != nil {
		return err
	}
	ch, err := pathChannel(r)
	if err != nil {
		return err
	}
	if !a.twitchEnabled() {
		return Conflict("Twitch ist nicht eingerichtet.")
	}
	state, err := a.store.CreateTwitchState(r.Context(), ch, accountFrom(r).ID, a.now())
	if err != nil {
		return err
	}
	http.Redirect(w, r, a.twitch.AuthorizeURL(a.twitchRedirectURI(), state), http.StatusSeeOther)
	return nil
}

func (a *API) twitchCallback(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	if err := a.connectFromCallback(r); err != nil {
		log.Printf("twitch callback: %v", err)
		http.Redirect(w, r, twitchFailed, http.StatusSeeOther)
		return nil
	}
	http.Redirect(w, r, twitchOK, http.StatusSeeOther)
	return nil
}

func (a *API) connectFromCallback(r *http.Request) error {
	if !a.twitchEnabled() {
		return errors.New("twitch is off")
	}
	acc, err := a.account(r)
	if err != nil {
		return err
	}
	if acc == nil || !acc.HasRole("admin") {
		return errors.New("no admin session")
	}
	ctx, q, now := r.Context(), r.URL.Query(), a.now()
	ch, err := a.store.UseTwitchState(ctx, q.Get("state"), acc.ID, now)
	if err != nil {
		return err
	}
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		return errors.New("twitch refused: " + e)
	}
	tok, err := a.twitch.Exchange(ctx, q.Get("code"), a.twitchRedirectURI(), now)
	if err != nil {
		return err
	}
	user, err := a.twitch.Validate(ctx, tok.Access)
	if err != nil {
		return err
	}
	sealed, err := a.sealTwitch(ch, tok)
	if err != nil {
		return err
	}
	return a.store.ConnectTwitch(ctx, store.TwitchChannel{Channel: ch, BroadcasterID: user.ID, Login: user.Login,
		Tokens: sealed, ExpiresAt: tok.ExpiresAt.UTC().Format(time.RFC3339)}, &acc.ID, now)
}

func (a *API) twitchDisconnect(w http.ResponseWriter, r *http.Request) error {
	ch, err := pathChannel(r)
	if err != nil {
		return err
	}
	if err := a.store.DisconnectTwitch(r.Context(), ch, &accountFrom(r).ID); err != nil {
		return err
	}
	return a.adminTwitch(w, r)
}

func (a *API) sealTwitch(channel string, t twitch.Token) ([]byte, error) {
	b, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return a.secrets.Seal(b, []byte(channel)), nil
}

// withTwitchToken runs call with a working token of the channel: refreshed
// first when it has expired, and once more when Twitch refuses it anyway.
func (a *API) withTwitchToken(ctx context.Context, channel string, call func(access, broadcasterID string) error) error {
	c, err := a.store.TwitchChannel(ctx, channel)
	if errors.Is(err, store.ErrNoTwitch) {
		return errTwitchOff
	}
	if err != nil {
		return err
	}
	plain, err := a.secrets.Open(c.Tokens, []byte(channel))
	if err != nil {
		log.Printf("twitch %s: %v", channel, err)
		return errTwitchOff
	}
	var tok twitch.Token
	if err := json.Unmarshal(plain, &tok); err != nil {
		return err
	}
	now := a.now()
	refresh := func() error {
		fresh, err := a.twitch.Refresh(ctx, tok.Refresh, now)
		if err != nil {
			log.Printf("twitch %s: refresh: %v", channel, err)
			return errTwitchOff
		}
		if fresh.Refresh == "" {
			fresh.Refresh = tok.Refresh
		}
		sealed, err := a.sealTwitch(channel, fresh)
		if err != nil {
			return err
		}
		tok = fresh
		return a.store.SaveTwitchTokens(ctx, channel, c.BroadcasterID, sealed, fresh.ExpiresAt)
	}
	if !now.Before(tok.ExpiresAt.Add(-twitchTokenSlack)) {
		if err := refresh(); err != nil {
			return err
		}
	}
	err = call(tok.Access, c.BroadcasterID)
	if errors.Is(err, twitch.ErrUnauthorized) {
		if err := refresh(); err != nil {
			return err
		}
		err = call(tok.Access, c.BroadcasterID)
	}
	return twitchError(channel, err)
}

func twitchError(channel string, err error) error {
	var apiErr *twitch.APIError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, twitch.ErrNoUser):
		return NotFound("Diesen Twitch-Kanal gibt es nicht.").On("to")
	case errors.Is(err, twitch.ErrUnauthorized):
		log.Printf("twitch %s: %v", channel, err)
		return errTwitchOff
	case errors.As(err, &apiErr):
		log.Printf("twitch %s: %v", channel, err)
		return &Error{Status: http.StatusBadGateway, Code: "twitch", Message: "Twitch hat die Anfrage abgelehnt.", Details: apiErr.Message}
	}
	log.Printf("twitch %s: %v", channel, err)
	return &Error{Status: http.StatusBadGateway, Code: "twitch", Message: "Twitch ist gerade nicht erreichbar. Versuch es gleich noch einmal."}
}

// twitchMatch is the match in the path and its league channel, if the
// caller may act for its stream and the channel is connected.
func (a *API) twitchMatch(r *http.Request) (int64, string, error) {
	id, stream, err := a.streamedMatch(r)
	if err != nil {
		return 0, "", err
	}
	if !a.twitchEnabled() || stream == nil || stream.Channel == nil || !slices.Contains(store.LeagueChannels, *stream.Channel) {
		return 0, "", errTwitchOff
	}
	if !accountFrom(r).HasRole("admin") {
		m, err := a.store.Match(r.Context(), id)
		if err != nil {
			return 0, "", err
		}
		if m == nil || m.ScheduledAt == nil {
			return 0, "", errTwitchWindow
		}
		start, err := time.Parse(time.RFC3339, *m.ScheduledAt)
		if err != nil {
			return 0, "", err
		}
		if now := a.now(); now.Before(start.Add(-draft.ListsBefore)) || !now.Before(start.Add(twitchAfter)) {
			return 0, "", errTwitchWindow
		}
	}
	return id, *stream.Channel, nil
}

func (a *API) defaultTitle(ctx context.Context, matchID int64) (string, error) {
	m, err := a.store.Match(ctx, matchID)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", errMatchNotFound
	}
	title := "Lorcana Teamliga"
	if l := stageLabel(m.Stage); l != nil {
		title += " · " + *l
	} else if m.MatchdayNo != nil {
		title += " · Spieltag " + strconv.Itoa(*m.MatchdayNo)
	}
	title += " · " + m.TeamA.Name + " vs " + m.TeamB.Name
	if utf8.RuneCountInString(title) > maxTwitchTitle {
		title = string([]rune(title)[:maxTwitchTitle])
	}
	return title, nil
}

func (a *API) twitchTitle(w http.ResponseWriter, r *http.Request) error {
	id, ch, err := a.twitchMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		Title *string `json:"title"`
	}
	if err := decodeOptional(r, &req); err != nil {
		return err
	}
	title := ""
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
	}
	if utf8.RuneCountInString(title) > maxTwitchTitle {
		return BadRequest("Der Titel ist höchstens 140 Zeichen lang.").On("title")
	}
	if title == "" {
		if title, err = a.defaultTitle(r.Context(), id); err != nil {
			return err
		}
	}
	err = a.withTwitchToken(r.Context(), ch, func(access, broadcaster string) error {
		return a.twitch.SetTitle(r.Context(), access, broadcaster, title)
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.title", id, map[string]any{"channel": ch, "title": title}); err != nil {
		return err
	}
	writeJSON(w, struct {
		Title string `json:"title"`
	}{title})
	return nil
}

func (a *API) twitchCommercial(w http.ResponseWriter, r *http.Request) error {
	id, ch, err := a.twitchMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		Length int `json:"length"`
	}
	if err := decodeOptional(r, &req); err != nil {
		return err
	}
	if !slices.Contains(commercialLengths, req.Length) {
		return BadRequest("Eine Werbepause dauert 30, 60, 90, 120, 150 oder 180 Sekunden.").On("length")
	}
	var retryAfter int
	err = a.withTwitchToken(r.Context(), ch, func(access, broadcaster string) error {
		var err error
		retryAfter, err = a.twitch.StartCommercial(r.Context(), access, broadcaster, req.Length)
		return err
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.commercial", id, map[string]any{"channel": ch, "length": req.Length}); err != nil {
		return err
	}
	writeJSON(w, struct {
		RetryAfter int `json:"retryAfter"`
	}{retryAfter})
	return nil
}

func (a *API) twitchRaid(w http.ResponseWriter, r *http.Request) error {
	id, ch, err := a.twitchMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		To string `json:"to"`
	}
	if err := decodeOptional(r, &req); err != nil {
		return err
	}
	to := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(req.To), "@"))
	if !twitchLogin.MatchString(to) {
		return BadRequest("Gib den Twitch-Namen des Kanals an, den du raiden willst.").On("to")
	}
	err = a.withTwitchToken(r.Context(), ch, func(access, broadcaster string) error {
		target, err := a.twitch.UserByLogin(r.Context(), access, to)
		if err != nil {
			return err
		}
		return a.twitch.StartRaid(r.Context(), access, broadcaster, target.ID)
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.raid", id, map[string]any{"channel": ch, "to": to}); err != nil {
		return err
	}
	writeJSON(w, struct{}{})
	return nil
}
