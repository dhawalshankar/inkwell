package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"inkwell/internal/secretbox"
	"inkwell/internal/twitch"
)

type twitchCall struct {
	Method, Path, Query, Bearer, ClientID, Body string
}

// fakeTwitch is Twitch's OAuth and Helix for channel teamliga1 (id 1001). Only
// the newest access token works; every refresh issues acc-<n+1>.
type fakeTwitch struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []twitchCall
	issued  int
	valid   string
	refresh string
}

func newFakeTwitch(t *testing.T) *fakeTwitch {
	f := &fakeTwitch{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeTwitch) issue(w http.ResponseWriter) {
	f.issued++
	f.valid, f.refresh = fmt.Sprintf("acc-%d", f.issued), fmt.Sprintf("ref-%d", f.issued)
	json.NewEncoder(w).Encode(map[string]any{"access_token": f.valid, "refresh_token": f.refresh, "expires_in": 3600,
		"scope": twitch.Scopes, "token_type": "bearer"})
}

func (f *fakeTwitch) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	call := twitchCall{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, ClientID: r.Header.Get("Client-Id"),
		Bearer: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	if r.URL.Path == "/oauth2/token" {
		call.Body = r.PostForm.Get("grant_type")
	}
	switch r.URL.Path {
	case "/oauth2/token":
		if r.PostForm.Get("client_id") != "cid" || r.PostForm.Get("client_secret") != "csecret" {
			http.Error(w, `{"message":"bad client"}`, http.StatusBadRequest)
			return
		}
		switch r.PostForm.Get("grant_type") {
		case "authorization_code":
			if r.PostForm.Get("code") != "good-code" || r.PostForm.Get("redirect_uri") != "https://liga.example/api/twitch/callback" {
				http.Error(w, `{"message":"Invalid authorization code"}`, http.StatusBadRequest)
				return
			}
		case "refresh_token":
			if r.PostForm.Get("refresh_token") != f.refresh {
				http.Error(w, `{"message":"Invalid refresh token"}`, http.StatusBadRequest)
				return
			}
		}
		f.calls = append(f.calls, call)
		f.issue(w)
		return
	case "/oauth2/validate":
		if r.Header.Get("Authorization") != "OAuth "+f.valid {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"client_id": "cid", "login": "teamliga1", "user_id": "1001", "expires_in": 3600})
		return
	}
	if call.Bearer != f.valid || call.ClientID != "cid" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Body != nil {
		var v map[string]any
		if json.NewDecoder(r.Body).Decode(&v) == nil {
			b, _ := json.Marshal(v)
			call.Body = string(b)
		}
	}
	f.calls = append(f.calls, call)
	switch r.Method + " " + r.URL.Path {
	case "PATCH /helix/channels":
		w.WriteHeader(http.StatusNoContent)
	case "POST /helix/channels/commercial":
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"length": 60, "message": "", "retry_after": 480}}})
	case "GET /helix/users":
		if r.URL.Query().Get("login") != "friend" {
			json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "2002", "login": "friend"}}})
	case "POST /helix/raids":
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"created_at": "2026-11-16T20:00:00Z", "is_mature": false}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeTwitch) last() twitchCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return twitchCall{}
	}
	return f.calls[len(f.calls)-1]
}

func (f *fakeTwitch) find(method, path string) []twitchCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []twitchCall
	for _, c := range f.calls {
		if c.Method == method && c.Path == path {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeTwitch) revoke() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.valid = "revoked"
}

type twitchFixture struct {
	casterFixture
	fake *fakeTwitch
}

func twitchAPI(t *testing.T) twitchFixture {
	t.Helper()
	f := casterAPI(t)
	box, err := secretbox.FromKey(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	fake := newFakeTwitch(t)
	f.a.WithSecrets(box).WithTwitch(&twitch.Client{ClientID: "cid", ClientSecret: "csecret", AuthBase: fake.URL, APIBase: fake.URL})
	return twitchFixture{f, fake}
}

type adminTwitchResp struct {
	Enabled  bool `json:"enabled"`
	Channels []struct {
		Channel     string  `json:"channel"`
		Login       *string `json:"login"`
		ConnectedAt *string `json:"connectedAt"`
	} `json:"channels"`
}

func adminTwitch(t *testing.T, f twitchFixture) adminTwitchResp {
	t.Helper()
	rec := get(t, f.a, "/api/admin/twitch", f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	return decode[adminTwitchResp](t, rec.Body.Bytes())
}

// startConnect follows the admin's connect link and returns the state Twitch would echo.
func startConnect(t *testing.T, f twitchFixture, who []string, channel string) string {
	t.Helper()
	rec := get(t, f.a, "/api/admin/twitch/connect/"+channel, append([]string{"Sec-Fetch-Site", "same-origin"}, who...)...)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || loc.Scheme+"://"+loc.Host != f.fake.URL || loc.Path != "/oauth2/authorize" {
		t.Fatalf("redirect %q", rec.Header().Get("Location"))
	}
	q := loc.Query()
	if q.Get("client_id") != "cid" || q.Get("redirect_uri") != "https://liga.example/api/twitch/callback" || q.Get("response_type") != "code" ||
		q.Get("scope") != "channel:manage:broadcast channel:edit:commercial channel:manage:raids" || len(q.Get("state")) < 20 {
		t.Fatalf("authorize query %v", q)
	}
	return q.Get("state")
}

func callback(t *testing.T, f twitchFixture, who []string, query string) string {
	t.Helper()
	rec := get(t, f.a, "/api/twitch/callback?"+query, who...)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("callback = %d %s", rec.Code, rec.Body)
	}
	return rec.Header().Get("Location")
}

func connectLtd1(t *testing.T, f twitchFixture) {
	t.Helper()
	state := startConnect(t, f, f.admin, "ltd1")
	if loc := callback(t, f, f.admin, "code=good-code&state="+state); loc != "/admin/streamer?twitch=ok" {
		t.Fatalf("callback to %q", loc)
	}
}

func TestTwitchConnect(t *testing.T) {
	f := twitchAPI(t)
	got := adminTwitch(t, f)
	if !got.Enabled || len(got.Channels) != 2 || got.Channels[0].Channel != "ltd1" || got.Channels[0].Login != nil {
		t.Fatalf("before %+v", got)
	}
	wantStatus(t, get(t, f.a, "/api/admin/twitch", f.streamer...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/admin/twitch/connect/ltd1", f.streamer...), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, "/api/admin/twitch/connect/own", f.admin...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, f.a, "/api/admin/twitch/connect/ltd1", append([]string{"Sec-Fetch-Site", "cross-site"}, f.admin...)...),
		http.StatusForbidden, "forbidden")

	const failed = "/admin/streamer?twitch=error"
	state := startConnect(t, f, f.admin, "ltd1")
	if loc := callback(t, f, f.admin, "code=good-code&state=forged"); loc != failed {
		t.Fatalf("forged state to %q", loc)
	}
	_, otherAdmin := loggedIn(t, f.s, "admin2@example.org", "admin")
	if loc := callback(t, f, cookieOf(otherAdmin), "code=good-code&state="+state); loc != failed {
		t.Fatalf("another admin's state to %q", loc)
	}
	if loc := callback(t, f, nil, "code=good-code&state="+state); loc != failed {
		t.Fatalf("logged out to %q", loc)
	}
	if loc := callback(t, f, f.admin, "error=access_denied&state="+state); loc != failed {
		t.Fatalf("denied to %q", loc)
	}
	if loc := callback(t, f, f.admin, "code=good-code&state="+state); loc != failed {
		t.Fatalf("a state used by the denial to %q", loc)
	}

	state = startConnect(t, f, f.admin, "ltd1")
	if loc := callback(t, f, f.admin, "code=bad-code&state="+state); loc != failed {
		t.Fatalf("bad code to %q", loc)
	}

	state = startConnect(t, f, f.admin, "ltd1")
	at(f.a, roomKickoff.Add(-3*time.Hour+11*time.Minute))
	if loc := callback(t, f, f.admin, "code=good-code&state="+state); loc != failed {
		t.Fatalf("expired state to %q", loc)
	}
	at(f.a, roomKickoff.Add(-3*time.Hour))

	state = startConnect(t, f, f.admin, "ltd1")
	if loc := callback(t, f, f.admin, "code=good-code&state="+state); loc != "/admin/streamer?twitch=ok" {
		t.Fatalf("callback to %q", loc)
	}
	if loc := callback(t, f, f.admin, "code=good-code&state="+state); loc != failed {
		t.Fatalf("reused state to %q", loc)
	}
	got = adminTwitch(t, f)
	if deref(got.Channels[0].Login) != "teamliga1" || deref(got.Channels[0].ConnectedAt) != "2026-11-16T15:30:00Z" || got.Channels[1].Login != nil {
		t.Fatalf("after %+v", got)
	}
	if hasAudit(t, f.s, "twitch.connect") == nil {
		t.Fatal("no twitch.connect audit")
	}
	assertNoTokenStored(t, f)
}

// assertNoTokenStored looks for the fake's tokens anywhere they could land.
func assertNoTokenStored(t *testing.T, f twitchFixture) {
	t.Helper()
	sealed := sqlString(t, f.s, "SELECT CAST(tokens AS TEXT) FROM twitch_channels WHERE channel = 'ltd1'")
	audit := sqlString(t, f.s, "SELECT group_concat(COALESCE(target, '') || COALESCE(detail, ''), ' ') FROM audit_log")
	if sqlString(t, f.s, "SELECT broadcaster_id FROM twitch_channels WHERE channel = 'ltd1'") != "1001" || sealed == "" ||
		strings.Contains(sealed, "acc-") || strings.Contains(sealed, "ref-") || strings.Contains(audit, "acc-") || strings.Contains(audit, "ref-") {
		t.Fatalf("plaintext token stored: %q / %q", sealed, audit)
	}
}

func TestTwitchActions(t *testing.T) {
	f := twitchAPI(t)
	at(f.a, roomKickoff.Add(-30*time.Minute))
	connectLtd1(t, f)
	const actions = "/api/streamer/matches/1/twitch/"

	rec := post(t, f.a, actions+"title", `{}`, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[struct{ Title string }](t, rec.Body.Bytes()); got.Title != "Lorcana Teamliga · Spieltag 1 · Crows vs Bears" {
		t.Fatalf("title %q", got.Title)
	}
	if c := f.fake.last(); c.Method != "PATCH" || c.Path != "/helix/channels" || c.Query != "broadcaster_id=1001" || c.Bearer != "acc-1" ||
		c.ClientID != "cid" || c.Body != `{"title":"Lorcana Teamliga · Spieltag 1 · Crows vs Bears"}` {
		t.Fatalf("title call %+v", c)
	}
	rec = post(t, f.a, actions+"title", `{"title":"Finale!"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if c := f.fake.last(); c.Body != `{"title":"Finale!"}` {
		t.Fatalf("custom title %+v", c)
	}
	rec = post(t, f.a, actions+"title", `{"title":"`+strings.Repeat("ä", 141)+`"}`, f.streamer...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"title"`) {
		t.Errorf("title error %s", rec.Body)
	}

	rec = post(t, f.a, actions+"commercial", `{"length":45}`, f.streamer...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	rec = post(t, f.a, actions+"commercial", `{"length":60}`, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[struct{ RetryAfter int }](t, rec.Body.Bytes()); got.RetryAfter != 480 {
		t.Fatalf("commercial %+v", got)
	}
	if c := f.fake.last(); c.Path != "/helix/channels/commercial" || c.Body != `{"broadcaster_id":"1001","length":60}` || c.Bearer != "acc-1" {
		t.Fatalf("commercial call %+v", c)
	}

	wantStatus(t, post(t, f.a, actions+"raid", `{"to":"no such login!"}`, f.streamer...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, f.a, actions+"raid", `{"to":"stranger"}`, f.streamer...), http.StatusNotFound, "not_found")
	rec = post(t, f.a, actions+"raid", `{"to":"Friend"}`, f.streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if c := f.fake.last(); c.Path != "/helix/raids" || c.Query != "from_broadcaster_id=1001&to_broadcaster_id=2002" || c.Bearer != "acc-1" {
		t.Fatalf("raid call %+v", c)
	}

	for _, action := range []string{"title", "commercial", "raid"} {
		wantStatus(t, post(t, f.a, actions+action, `{}`, f.otherStreamer...), http.StatusNotFound, "not_found")
		wantStatus(t, post(t, f.a, actions+action, `{}`, f.ma...), http.StatusForbidden, "forbidden")
		if e := hasAudit(t, f.s, "twitch."+action); e == nil {
			t.Errorf("no twitch.%s audit", action)
		}
	}

	at(f.a, roomKickoff.Add(31*time.Minute))
	wantStatus(t, post(t, f.a, actions+"title", `{}`, f.streamer...), http.StatusOK, "")
	if refreshes := f.fake.find("POST", "/oauth2/token"); len(refreshes) != 2 || refreshes[1].Body != "refresh_token" {
		t.Fatalf("token calls %+v", refreshes)
	}
	if c := f.fake.last(); c.Bearer != "acc-2" {
		t.Fatalf("after expiry %+v", c)
	}

	f.fake.revoke()
	wantStatus(t, post(t, f.a, actions+"commercial", `{"length":30}`, f.streamer...), http.StatusOK, "")
	if c := f.fake.last(); c.Bearer != "acc-3" || c.Path != "/helix/channels/commercial" {
		t.Fatalf("after a 401 %+v", c)
	}
	assertNoTokenStored(t, f)

	exec(t, f.s, "UPDATE streams SET channel = 'ltd2' WHERE match_id = 1")
	rec = post(t, f.a, actions+"title", `{}`, f.streamer...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Twitch ist nicht verbunden.") {
		t.Errorf("ltd2: %s", rec.Body)
	}
	exec(t, f.s, "UPDATE streams SET channel = 'own' WHERE match_id = 1")
	wantStatus(t, post(t, f.a, actions+"title", `{}`, f.streamer...), http.StatusConflict, "conflict")
}

func TestTwitchActionsOnlyAroundTheMatch(t *testing.T) {
	f := twitchAPI(t)
	connectLtd1(t, f)
	const title = "/api/streamer/matches/1/twitch/title"
	for _, tc := range []struct {
		at     time.Duration
		status int
	}{
		{-61 * time.Minute, http.StatusConflict},
		{-60 * time.Minute, http.StatusOK},
		{6*time.Hour - time.Minute, http.StatusOK},
		{6 * time.Hour, http.StatusConflict},
	} {
		at(f.a, roomKickoff.Add(tc.at))
		rec := post(t, f.a, title, `{}`, f.streamer...)
		if rec.Code != tc.status {
			t.Errorf("S%+v: %d %s", tc.at, rec.Code, rec.Body)
		}
		if tc.status == http.StatusConflict && !strings.Contains(rec.Body.String(), "einer Stunde vor bis sechs Stunden nach") {
			t.Errorf("S%+v: %s", tc.at, rec.Body)
		}
		wantStatus(t, post(t, f.a, title, `{}`, f.admin...), http.StatusOK, "")
	}
	exec(t, f.s, "UPDATE matches SET scheduled_at = NULL WHERE id = 1")
	wantStatus(t, post(t, f.a, title, `{}`, f.streamer...), http.StatusConflict, "conflict")
}

func TestTwitchOffWithoutConfig(t *testing.T) {
	f := casterAPI(t)
	rec := post(t, f.a, "/api/streamer/matches/1/twitch/title", `{}`, f.streamer...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Twitch ist nicht verbunden.") {
		t.Errorf("off: %s", rec.Body)
	}
	got := decode[adminTwitchResp](t, get(t, f.a, "/api/admin/twitch", f.admin...).Body.Bytes())
	if got.Enabled || len(got.Channels) != 2 {
		t.Fatalf("off %+v", got)
	}
	wantStatus(t, get(t, f.a, "/api/admin/twitch/connect/ltd1", append([]string{"Sec-Fetch-Site", "same-origin"}, f.admin...)...),
		http.StatusConflict, "conflict")
}

func TestTwitchDisconnect(t *testing.T) {
	f := twitchAPI(t)
	connectLtd1(t, f)
	wantStatus(t, post(t, f.a, "/api/admin/twitch/ltd1/disconnect", `{}`, f.streamer...), http.StatusForbidden, "forbidden")
	rec := post(t, f.a, "/api/admin/twitch/ltd1/disconnect", `{}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminTwitchResp](t, rec.Body.Bytes()); got.Channels[0].Login != nil {
		t.Fatalf("after disconnect %+v", got)
	}
	if n := sqlString(t, f.s, "SELECT count(*) FROM twitch_channels"); n != "0" {
		t.Fatalf("rows %s", n)
	}
	if hasAudit(t, f.s, "twitch.disconnect") == nil {
		t.Fatal("no twitch.disconnect audit")
	}
	wantStatus(t, post(t, f.a, "/api/streamer/matches/1/twitch/title", `{}`, f.streamer...), http.StatusConflict, "conflict")
}

func TestTwitchConnectionChangesThePublicStreamsETag(t *testing.T) {
	f := twitchAPI(t)
	etag := func() string { return get(t, f.a, "/api/public/streams").Header().Get("ETag") }
	before := etag()
	connectLtd1(t, f)
	connected := etag()
	if connected == before {
		t.Fatal("connecting kept the ETag")
	}
	wantStatus(t, post(t, f.a, "/api/admin/twitch/ltd1/disconnect", `{}`, f.admin...), http.StatusOK, "")
	if etag() == connected {
		t.Fatal("disconnecting kept the ETag")
	}
}
