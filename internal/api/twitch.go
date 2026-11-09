package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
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

// Twitch (Phase 5): an admin connects the league's channels ltd1/ltd2, a
// streamer their own channel, through OAuth; the streamer of a match on one
// of them (or an admin) sets the title, runs a commercial or starts a raid.
// The Twitch app comes from /admin/integrationen, else the env file. Tokens
// are only ever kept sealed and never logged.

func (a *API) routeTwitch() {
	admin := func(h handlerFunc) http.Handler { return a.authed("admin", h) }
	streamer := func(h handlerFunc) http.Handler { return a.authed("streamer", h) }
	a.mux.Handle("GET /api/admin/twitch", admin(a.adminTwitch))
	a.mux.Handle("GET /api/admin/twitch/connect/{channel}", admin(a.twitchConnect))
	a.mux.Handle("POST /api/admin/twitch/{channel}/disconnect", admin(a.mutation(a.twitchDisconnect)))
	// A top-level redirect from Twitch, so neither a mutation nor authed's
	// JSON errors: the state, bound to the admin's session, is the check.
	a.mux.Handle("GET /api/twitch/callback", handlerFunc(a.twitchCallback))
	a.mux.Handle("GET /api/streamer/twitch/connect", streamer(a.streamerTwitchConnect))
	a.mux.Handle("POST /api/streamer/twitch/disconnect", streamer(a.mutation(a.streamerTwitchDisconnect)))
	match := "/api/streamer/matches/{id}/twitch"
	a.mux.Handle("POST "+match+"/title", streamer(a.mutation(a.twitchTitle)))
	a.mux.Handle("POST "+match+"/commercial", streamer(a.mutation(a.twitchCommercial)))
	a.mux.Handle("POST "+match+"/raid", streamer(a.mutation(a.twitchRaid)))
}

// WithTwitch sets the env file's Twitch app (or a test's); the Twitch
// features also need WithSecrets. An app stored in /admin/integrationen
// takes its place, keeping its base URLs.
func (a *API) WithTwitch(c *twitch.Client) *API {
	a.twitch = c
	return a
}

// twitchClient is the Twitch app to use now; nil turns Twitch off.
func (a *API) twitchClient(ctx context.Context) *twitch.Client {
	if a.secrets == nil {
		return nil
	}
	if a.settings != nil {
		id, secret, ok, err := a.settings.TwitchApp(ctx)
		if err != nil {
			log.Printf("twitch app: %v", err)
		}
		if ok {
			c := twitch.Client{}
			if a.twitch != nil {
				c = *a.twitch
			}
			c.ClientID, c.ClientSecret = id, secret
			return &c
		}
	}
	return a.twitch
}

func (a *API) twitchEnabled(ctx context.Context) bool { return a.twitchClient(ctx) != nil }

// twitchConn is a connected channel: a league channel, or (channel "own")
// a streamer's own.
type twitchConn struct {
	channel  string
	streamer int64
}

func (c twitchConn) aad() []byte {
	if c.channel == "own" {
		return []byte("streamer:" + strconv.FormatInt(c.streamer, 10))
	}
	return []byte(c.channel)
}

func (c twitchConn) String() string {
	if c.channel == "own" {
		return "streamer " + strconv.FormatInt(c.streamer, 10)
	}
	return c.channel
}

func (a *API) loadTwitch(ctx context.Context, c twitchConn) (store.TwitchChannel, error) {
	if c.channel == "own" {
		return a.store.StreamerTwitch(ctx, c.streamer)
	}
	return a.store.TwitchChannel(ctx, c.channel)
}

var (
	errTwitchOff    = Conflict("Twitch ist nicht verbunden.")
	errTwitchWindow = Conflict("Den Twitch-Kanal der Liga steuerst du nur von einer Stunde vor bis sechs Stunden nach Beginn des Matches.")
)

// A streamer may act on a league channel only around their match, so
// streaming a match doesn't hand them the channel for good.
const twitchAfter = 6 * time.Hour

const (
	maxTwitchTitle     = 140
	twitchAdminBack    = "/admin/streamer?"
	twitchStreamerBack = "/streamer/profil?"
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
	}{Enabled: a.twitchEnabled(r.Context()), Channels: []twitchChannelJSON{}}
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
	return a.startTwitchConnect(w, r, ch, nil)
}

var errTwitchUnset = Conflict("Twitch ist nicht eingerichtet: Ein Admin trägt die Twitch-App unter Integrationen ein.")

func (a *API) startTwitchConnect(w http.ResponseWriter, r *http.Request, channel string, streamerID *int64) error {
	client := a.twitchClient(r.Context())
	if client == nil {
		return errTwitchUnset
	}
	state, err := a.store.CreateTwitchState(r.Context(), channel, streamerID, accountFrom(r).ID, a.now())
	if err != nil {
		return err
	}
	http.Redirect(w, r, client.AuthorizeURL(a.twitchRedirectURI(), state), http.StatusSeeOther)
	return nil
}

// streamerTwitchConnect starts the connect of the streamer's own channel
// (an admin's with ?streamer=).
func (a *API) streamerTwitchConnect(w http.ResponseWriter, r *http.Request) error {
	if err := a.sameSite(r); err != nil {
		return err
	}
	st, err := a.currentStreamer(r)
	if err != nil {
		return err
	}
	return a.startTwitchConnect(w, r, "own", &st.ID)
}

func (a *API) streamerTwitchDisconnect(w http.ResponseWriter, r *http.Request) error {
	st, err := a.currentStreamer(r)
	if err != nil {
		return err
	}
	if err := a.store.DisconnectStreamerTwitch(r.Context(), st.ID, &accountFrom(r).ID); err != nil {
		return err
	}
	return a.writeStreamerProfile(w, r, st.ID)
}

func (a *API) twitchCallback(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	back, err := a.connectFromCallback(r)
	if err != nil {
		log.Printf("twitch callback: %v", err)
		http.Redirect(w, r, back+"twitch=error", http.StatusSeeOther)
		return nil
	}
	http.Redirect(w, r, back+"twitch=ok", http.StatusSeeOther)
	return nil
}

// connectFromCallback returns where to go back to, with the query's start:
// the admin's streamer page for a league channel, the streamer's profile for
// their own.
func (a *API) connectFromCallback(r *http.Request) (string, error) {
	back := twitchAdminBack
	ctx, q, now := r.Context(), r.URL.Query(), a.now()
	client := a.twitchClient(ctx)
	if client == nil {
		return back, errors.New("twitch is off")
	}
	acc, err := a.account(r)
	if err != nil {
		return back, err
	}
	if acc == nil {
		return back, errors.New("no session")
	}
	st, err := a.store.UseTwitchState(ctx, q.Get("state"), acc.ID, now)
	if err != nil {
		return back, err
	}
	conn := twitchConn{channel: st.Channel}
	if st.StreamerID != nil {
		conn.streamer = *st.StreamerID
		back = twitchStreamerBack
		if acc.HasRole("admin") {
			if st, err := a.store.StreamerByID(ctx, conn.streamer); err == nil {
				back += "streamer=" + url.QueryEscape(st.Slug) + "&"
			}
		}
	} else if !acc.HasRole("admin") {
		return back, errors.New("no admin session")
	}
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		return back, errors.New("twitch refused: " + e)
	}
	tok, err := client.Exchange(ctx, q.Get("code"), a.twitchRedirectURI(), now)
	if err != nil {
		return back, err
	}
	user, err := client.Validate(ctx, tok.Access)
	if err != nil {
		return back, err
	}
	sealed, err := a.sealTwitch(conn, tok)
	if err != nil {
		return back, err
	}
	c := store.TwitchChannel{Channel: conn.channel, BroadcasterID: user.ID, Login: user.Login,
		Tokens: sealed, ExpiresAt: tok.ExpiresAt.UTC().Format(time.RFC3339)}
	if conn.channel == "own" {
		return back, a.store.ConnectStreamerTwitch(ctx, conn.streamer, c, &acc.ID, now)
	}
	return back, a.store.ConnectTwitch(ctx, c, &acc.ID, now)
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

func (a *API) sealTwitch(c twitchConn, t twitch.Token) ([]byte, error) {
	b, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return a.secrets.Seal(b, c.aad()), nil
}

// withTwitchToken runs call with a working token of the channel: refreshed
// first when it has expired, and once more when Twitch refuses it anyway.
func (a *API) withTwitchToken(ctx context.Context, conn twitchConn, call func(client *twitch.Client, access, broadcasterID string) error) error {
	client := a.twitchClient(ctx)
	if client == nil {
		return errTwitchOff
	}
	c, err := a.loadTwitch(ctx, conn)
	if errors.Is(err, store.ErrNoTwitch) {
		return errTwitchOff
	}
	if err != nil {
		return err
	}
	plain, err := a.secrets.Open(c.Tokens, conn.aad())
	if err != nil {
		log.Printf("twitch %s: %v", conn, err)
		return errTwitchOff
	}
	var tok twitch.Token
	if err := json.Unmarshal(plain, &tok); err != nil {
		return err
	}
	now := a.now()
	refresh := func() error {
		fresh, err := client.Refresh(ctx, tok.Refresh, now)
		if err != nil {
			log.Printf("twitch %s: refresh: %v", conn, err)
			return errTwitchOff
		}
		if fresh.Refresh == "" {
			fresh.Refresh = tok.Refresh
		}
		sealed, err := a.sealTwitch(conn, fresh)
		if err != nil {
			return err
		}
		tok = fresh
		if conn.channel == "own" {
			return a.store.SaveStreamerTwitchTokens(ctx, conn.streamer, c.BroadcasterID, sealed, fresh.ExpiresAt)
		}
		return a.store.SaveTwitchTokens(ctx, conn.channel, c.BroadcasterID, sealed, fresh.ExpiresAt)
	}
	if !now.Before(tok.ExpiresAt.Add(-twitchTokenSlack)) {
		if err := refresh(); err != nil {
			return err
		}
	}
	err = call(client, tok.Access, c.BroadcasterID)
	if errors.Is(err, twitch.ErrUnauthorized) {
		if err := refresh(); err != nil {
			return err
		}
		err = call(client, tok.Access, c.BroadcasterID)
	}
	return twitchError(conn, err)
}

func twitchError(channel twitchConn, err error) error {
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

// twitchMatch is the match in the path and its channel, if the caller may
// act for its stream: a league channel, or the main streamer's own channel
// once they connected it. The time window holds for league channels only.
func (a *API) twitchMatch(r *http.Request) (int64, twitchConn, error) {
	id, stream, err := a.streamedMatch(r)
	if err != nil {
		return 0, twitchConn{}, err
	}
	if !a.twitchEnabled(r.Context()) || stream == nil || stream.Channel == nil {
		return 0, twitchConn{}, errTwitchOff
	}
	if *stream.Channel == "own" {
		return id, twitchConn{channel: "own", streamer: stream.StreamerID}, nil
	}
	if !slices.Contains(store.LeagueChannels, *stream.Channel) {
		return 0, twitchConn{}, errTwitchOff
	}
	conn := twitchConn{channel: *stream.Channel}
	if !accountFrom(r).HasRole("admin") {
		m, err := a.store.Match(r.Context(), id)
		if err != nil {
			return 0, twitchConn{}, err
		}
		if m == nil || m.ScheduledAt == nil {
			return 0, twitchConn{}, errTwitchWindow
		}
		start, err := time.Parse(time.RFC3339, *m.ScheduledAt)
		if err != nil {
			return 0, twitchConn{}, err
		}
		if now := a.now(); now.Before(start.Add(-draft.ListsBefore)) || !now.Before(start.Add(twitchAfter)) {
			return 0, twitchConn{}, errTwitchWindow
		}
	}
	return id, conn, nil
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
	err = a.withTwitchToken(r.Context(), ch, func(c *twitch.Client, access, broadcaster string) error {
		return c.SetTitle(r.Context(), access, broadcaster, title)
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.title", id, map[string]any{"channel": ch.channel, "title": title}); err != nil {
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
	err = a.withTwitchToken(r.Context(), ch, func(c *twitch.Client, access, broadcaster string) error {
		var err error
		retryAfter, err = c.StartCommercial(r.Context(), access, broadcaster, req.Length)
		return err
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.commercial", id, map[string]any{"channel": ch.channel, "length": req.Length}); err != nil {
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
	err = a.withTwitchToken(r.Context(), ch, func(c *twitch.Client, access, broadcaster string) error {
		target, err := c.UserByLogin(r.Context(), access, to)
		if err != nil {
			return err
		}
		return c.StartRaid(r.Context(), access, broadcaster, target.ID)
	})
	if err != nil {
		return err
	}
	if err := a.store.AuditTwitch(r.Context(), &accountFrom(r).ID, "twitch.raid", id, map[string]any{"channel": ch.channel, "to": to}); err != nil {
		return err
	}
	writeJSON(w, struct{}{})
	return nil
}
