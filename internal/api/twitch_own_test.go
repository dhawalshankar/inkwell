package api

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type streamerTwitchResp struct {
	TwitchConnection struct {
		Enabled bool    `json:"enabled"`
		Login   *string `json:"login"`
	} `json:"twitchConnection"`
}

// connectOwn connects sam's own channel (the fake's teamliga1) from the
// streamer dashboard and returns where the callback sent them.
func connectOwn(t *testing.T, f twitchFixture, who []string, query string) string {
	t.Helper()
	rec := get(t, f.a, "/api/streamer/twitch/connect"+query, append([]string{"Sec-Fetch-Site", "same-origin"}, who...)...)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || loc.Path != "/oauth2/authorize" {
		t.Fatalf("redirect %q", rec.Header().Get("Location"))
	}
	return callback(t, f, who, "code=good-code&state="+loc.Query().Get("state"))
}

func TestStreamerConnectsTheirOwnTwitch(t *testing.T) {
	f := twitchAPI(t)
	me := decode[streamerTwitchResp](t, get(t, f.a, "/api/streamer/me", f.streamer...).Body.Bytes())
	if !me.TwitchConnection.Enabled || me.TwitchConnection.Login != nil {
		t.Fatalf("before %+v", me)
	}
	wantStatus(t, get(t, f.a, "/api/streamer/twitch/connect", append([]string{"Sec-Fetch-Site", "cross-site"}, f.streamer...)...),
		http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/streamer/twitch/connect", append([]string{"Sec-Fetch-Site", "same-origin"}, f.ma...)...),
		http.StatusForbidden, "forbidden")

	if loc := connectOwn(t, f, f.streamer, ""); loc != "/streamer/profil?twitch=ok" {
		t.Fatalf("callback to %q", loc)
	}
	me = decode[streamerTwitchResp](t, get(t, f.a, "/api/streamer/me", f.streamer...).Body.Bytes())
	if deref(me.TwitchConnection.Login) != "teamliga1" {
		t.Fatalf("after %+v", me)
	}
	if n := sqlString(t, f.s, "SELECT count(*) FROM twitch_channels"); n != "0" {
		t.Fatalf("a streamer's connect made a league channel: %s", n)
	}
	sealed := sqlString(t, f.s, "SELECT CAST(tokens AS TEXT) FROM streamer_twitch WHERE streamer_id = 901")
	if sealed == "" || strings.Contains(sealed, "acc-") || strings.Contains(sealed, "ref-") {
		t.Fatalf("tokens stored as %q", sealed)
	}
	if e := hasAudit(t, f.s, "twitch.connect"); e == nil {
		t.Fatal("no twitch.connect audit")
	}

	// The buttons act on the own channel, with no time window.
	exec(t, f.s, "UPDATE streams SET channel = 'own' WHERE match_id = 1")
	at(f.a, roomKickoff.Add(-24*time.Hour))
	wantStatus(t, post(t, f.a, "/api/streamer/matches/1/twitch/title", `{"title":"Probe"}`, f.streamer...), http.StatusOK, "")
	if c := f.fake.last(); c.Path != "/helix/channels" || c.Query != "broadcaster_id=1001" || c.Body != `{"title":"Probe"}` {
		t.Fatalf("title call %+v", c)
	}
	// Kim streams nothing; her own channel isn't sam's stream.
	wantStatus(t, post(t, f.a, "/api/streamer/matches/1/twitch/title", `{}`, f.otherStreamer...), http.StatusNotFound, "not_found")

	rec := post(t, f.a, "/api/streamer/twitch/disconnect", `{}`, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[streamerTwitchResp](t, rec.Body.Bytes()); got.TwitchConnection.Login != nil {
		t.Fatalf("after disconnect %+v", got)
	}
	wantStatus(t, post(t, f.a, "/api/streamer/matches/1/twitch/title", `{}`, f.streamer...), http.StatusConflict, "conflict")
}

func TestAdminConnectsAStreamersTwitch(t *testing.T) {
	f := twitchAPI(t)
	if loc := connectOwn(t, f, f.admin, "?streamer=sam"); loc != "/streamer/profil?streamer=sam&twitch=ok" {
		t.Fatalf("callback to %q", loc)
	}
	if n := sqlString(t, f.s, "SELECT login FROM streamer_twitch WHERE streamer_id = 901"); n != "teamliga1" {
		t.Fatalf("login %q", n)
	}
}

func TestOwnTwitchOffWithoutApp(t *testing.T) {
	f := casterAPI(t)
	me := decode[streamerTwitchResp](t, get(t, f.a, "/api/streamer/me", f.streamer...).Body.Bytes())
	if me.TwitchConnection.Enabled {
		t.Fatalf("enabled without an app: %+v", me)
	}
	rec := get(t, f.a, "/api/streamer/twitch/connect", append([]string{"Sec-Fetch-Site", "same-origin"}, f.streamer...)...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
}
