package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const crowsLinks = `"homepage":"https://crows.example","instagram":"https://instagram.example/crows","twitch":"https://twitch.example/crows",
	"youtube":"https://youtube.example/crows","twitterX":"https://x.example/crows"`

func TestAdminTeamLinks(t *testing.T) {
	a, _, _, c := teamSeason(t)
	created := decode[adminTeamJSON](t, post(t, a, "/api/admin/teams", teamBody, c...).Body.Bytes())
	path := "/api/admin/teams/" + strconv.FormatInt(created.ID, 10)
	body := strings.TrimSuffix(teamBody, "}") + "," + crowsLinks + "}"

	rec := post(t, a, path, body, c...)
	wantStatus(t, rec, http.StatusOK, "")
	team := decode[adminTeamJSON](t, rec.Body.Bytes())
	if deref(team.Homepage) != "https://crows.example" || deref(team.Instagram) == "" || deref(team.Twitch) == "" ||
		deref(team.YouTube) == "" || deref(team.TwitterX) != "https://x.example/crows" || team.Consent != nil {
		t.Fatalf("with links = %+v", team)
	}
	if e := lastAudit(t, a, c); e.Action != "team.update" || !strings.Contains(string(e.Detail), `"homepage":"https://crows.example"`) {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	for _, field := range []string{"homepage", "instagram", "twitch", "youtube", "twitterX"} {
		bad := strings.TrimSuffix(teamBody, "}") + `,"` + field + `":"http://plain.example"}`
		rec := post(t, a, path, bad, c...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+field+`"`) {
			t.Fatalf("%s: %s", field, rec.Body)
		}
	}
	long := strings.TrimSuffix(teamBody, "}") + `,"homepage":"https://x.example/` + strings.Repeat("a", 300) + `"}`
	wantStatus(t, post(t, a, path, long, c...), http.StatusBadRequest, "bad_request")

	rec = post(t, a, path, strings.TrimSuffix(teamBody, "}")+`,"homepage":"","twitch":"https://twitch.example/crows"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	team = decode[adminTeamJSON](t, rec.Body.Bytes())
	if team.Homepage != nil || team.Instagram != nil || deref(team.Twitch) != "https://twitch.example/crows" || team.TwitterX != nil {
		t.Fatalf("cleared = %+v", team)
	}
}

func TestManagerTeamLinks(t *testing.T) {
	a, _, c := managerLeague(t)
	path := "/api/manager/team/crows/profile"
	rec := post(t, a, path, `{"discord":"","founded":"2023",`+crowsLinks+`}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[managerDashboardJSON](t, rec.Body.Bytes())
	if d.Team.Homepage != "https://crows.example" || d.Team.TwitterX != "https://x.example/crows" || d.Team.YouTube == "" || d.Team.Consent != nil {
		t.Fatalf("with links = %+v", d.Team)
	}
	rec = post(t, a, path, `{"discord":"","founded":"2023","youtube":"ftp://youtube.example"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"youtube"`) {
		t.Fatalf("no field: %s", rec.Body)
	}
	rec = post(t, a, path, `{"discord":"","founded":"2023","instagram":"https://instagram.example/crows"}`, c...)
	d = decode[managerDashboardJSON](t, rec.Body.Bytes())
	if d.Team.Homepage != "" || d.Team.Instagram != "https://instagram.example/crows" || d.Team.TwitterX != "" {
		t.Fatalf("cleared = %+v", d.Team)
	}
}

func TestTeamConsentGatesLinksAndDiscord(t *testing.T) {
	a, s, c := managerLeague(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	ac := []string{"Cookie", cookie + "=" + admin}
	wantStatus(t, post(t, a, "/api/manager/team/crows/profile", `{"discord":"https://discord.example/crows","founded":"2023",`+crowsLinks+`}`, c...),
		http.StatusOK, "")

	before := get(t, a, "/api/public/team/crows")
	pub := decode[teamDetailResponse](t, before.Body.Bytes())
	if pub.Discord != nil || pub.Socials != (teamSocials{}) {
		t.Fatalf("before consent: discord %v socials %+v", pub.Discord, pub.Socials)
	}
	if strings.Contains(before.Body.String(), "crows.example") {
		t.Fatal(before.Body)
	}

	wantStatus(t, post(t, a, "/api/manager/team/crows/consent", `{}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/manager/team/bears/consent", `{"consent":true}`, c...), http.StatusNotFound, "not_found")
	if got := sqlString(t, s, "SELECT count(*) FROM teams WHERE publish_consent_at IS NOT NULL"); got != "0" {
		t.Fatalf("consented teams = %s", got)
	}

	rec := post(t, a, "/api/manager/team/crows/consent", `{"consent":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	d := decode[managerDashboardJSON](t, rec.Body.Bytes())
	if d.Team.Consent == nil || d.Team.Consent.At == "" {
		t.Fatalf("consent = %+v", d.Team.Consent)
	}
	if e := lastAudit(t, a, ac); e.Action != "team.consent" || *e.Target != "Soot Crows" {
		t.Fatalf("audit = %s", e.Action)
	}
	after := get(t, a, "/api/public/team/crows")
	if after.Header().Get("ETag") == before.Header().Get("ETag") {
		t.Fatal("ETag unchanged after consent")
	}
	pub = decode[teamDetailResponse](t, after.Body.Bytes())
	if deref(pub.Discord) != "https://discord.example/crows" || deref(pub.Socials.Homepage) != "https://crows.example" ||
		deref(pub.Socials.Twitter) != "https://x.example/crows" || deref(pub.Socials.Youtube) == "" || deref(pub.Socials.Instagram) == "" ||
		deref(pub.Socials.Twitch) == "" {
		t.Fatalf("after consent: discord %v socials %+v", pub.Discord, pub.Socials)
	}

	admins := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams", ac...).Body.Bytes())
	for _, team := range admins.Teams {
		if team.Slug == "crows" && (team.Consent == nil || deref(team.Consent.By) != "Name m@example.org") {
			t.Fatalf("admin sees consent %+v", team.Consent)
		}
	}

	// Only the team's own managers agree; an admin may only withdraw.
	if d := decode[managerDashboardJSON](t, get(t, a, "/api/manager/team/bears", ac...).Body.Bytes()); d.Team.CanConsent {
		t.Fatal("admin offered to agree for bears")
	}
	if d := decode[managerDashboardJSON](t, get(t, a, "/api/manager/team/crows", c...).Body.Bytes()); !d.Team.CanConsent {
		t.Fatal("crows' manager not offered to agree")
	}
	wantStatus(t, post(t, a, "/api/manager/team/bears/consent", `{"consent":true}`, ac...), http.StatusForbidden, "forbidden")
	// An admin who is one of the team's managers (an audited step) may agree.
	_, manAdmin := loggedIn(t, s, "admin2@example.org", "admin")
	exec(t, s, "INSERT INTO team_managers (team_id, account_id, added_at) SELECT 2, id, '2026-01-01T00:00:00Z' FROM accounts WHERE email = 'admin2@example.org'")
	ma := []string{"Cookie", cookie + "=" + manAdmin}
	if d := decode[managerDashboardJSON](t, get(t, a, "/api/manager/team/bears", ma...).Body.Bytes()); !d.Team.CanConsent {
		t.Fatal("admin managing bears not offered to agree")
	}
	wantStatus(t, post(t, a, "/api/manager/team/bears/consent", `{"consent":true}`, ma...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/manager/team/bears/consent", `{"consent":false}`, ma...), http.StatusOK, "")
	if got := sqlString(t, s, "SELECT publish_consent_at IS NULL FROM teams WHERE slug = 'bears'"); got != "1" {
		t.Fatal("admin gave consent for bears")
	}
	rec = post(t, a, "/api/manager/team/crows/consent", `{"consent":false}`, ac...)
	wantStatus(t, rec, http.StatusOK, "")
	if d := decode[managerDashboardJSON](t, rec.Body.Bytes()); d.Team.Consent != nil {
		t.Fatalf("withdrawn = %+v", d.Team.Consent)
	}
	if e := lastAudit(t, a, ac); e.Action != "team.consent_withdraw" {
		t.Fatalf("audit = %s", e.Action)
	}
	pub = decode[teamDetailResponse](t, get(t, a, "/api/public/team/crows").Body.Bytes())
	if pub.Discord != nil || pub.Socials != (teamSocials{}) {
		t.Fatalf("after withdrawal: discord %v socials %+v", pub.Discord, pub.Socials)
	}
}

func TestPlayerPhotoNeedsOwnConsent(t *testing.T) {
	a, s, c := managerLeague(t)
	a.WithDataDir(t.TempDir())
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	ac := []string{"Cookie", cookie + "=" + admin}
	_, bearsSession := loggedIn(t, s, "b@example.org", "manager")
	exec(t, s, "INSERT INTO team_managers (team_id, account_id, added_at) SELECT 2, id, '2026-01-01T00:00:00Z' FROM accounts WHERE email = 'b@example.org'")
	bears := []string{"Cookie", cookie + "=" + bearsSession}
	wantStatus(t, postImage(t, a, "/api/admin/players/1/photo", "image/png", pngBytes(t, 8, 8), ac...), http.StatusOK, "")

	imageURL := func() any {
		return getJSON[map[string]any](t, a, "/api/player/ann")["player"].(map[string]any)["imageUrl"]
	}
	if got := imageURL(); got != nil {
		t.Fatalf("player page imageUrl before consent = %v", got)
	}
	team := decode[teamDetailResponse](t, get(t, a, "/api/public/team/crows").Body.Bytes())
	if team.Players[0].ImageURL != nil || team.Captain == nil || team.Captain.ImageURL != nil {
		t.Fatalf("team page before consent = %+v %+v", team.Players, team.Captain)
	}
	wantStatus(t, get(t, a, "/media/players/ann"), http.StatusNotFound, "")
	wantStatus(t, get(t, a, "/media/players/ann", bears...), http.StatusNotFound, "")
	for _, who := range [][]string{c, ac} {
		rec := get(t, a, "/media/players/ann", who...)
		wantStatus(t, rec, http.StatusOK, "")
		if rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("hidden photo served with %s", rec.Header())
		}
	}
	roster := get(t, a, "/api/manager/team/crows/roster", c...)
	if !strings.Contains(roster.Body.String(), "/media/players/ann?v=") {
		t.Fatalf("manager roster lost the photo: %s", roster.Body)
	}

	wantStatus(t, post(t, a, "/api/manager/team/crows/consent", `{"consent":true}`, c...), http.StatusOK, "")
	if got := imageURL(); got != nil {
		t.Fatalf("player page imageUrl after the team's consent = %v", got)
	}
	wantStatus(t, post(t, a, "/api/manager/team/bears/roster/1/photo-consent", `{"consent":true,"over16":true}`, bears...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/1/photo-consent", `{"consent":true}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/1/photo-consent", `{"consent":true,"over16":true}`, c...), http.StatusOK, "")
	if got, _ := imageURL().(string); !strings.HasPrefix(got, "/media/players/ann?v=") {
		t.Fatalf("player page imageUrl after consent = %v", got)
	}
	rec := get(t, a, "/media/players/ann")
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "public, no-cache" {
		t.Fatalf("public photo served with %s", rec.Header())
	}

	// Ann moves to bears for a new current season: her consent goes with
	// her, and only her new team's managers may withdraw it.
	exec(t, s, `UPDATE seasons SET is_current = 0;
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (2, 'Saison 3', '2027-09-01', 1);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (2, 2, 1);
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (2, 1, 2, 'player')`)
	wantStatus(t, get(t, a, "/media/players/ann"), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/manager/team/crows/roster/1/photo-consent", `{"consent":false}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/manager/team/bears/roster/1/photo-consent", `{"consent":false}`, bears...), http.StatusOK, "")
	if got := imageURL(); got != nil {
		t.Fatalf("imageUrl after the withdrawal = %v", got)
	}
	wantStatus(t, get(t, a, "/media/players/ann"), http.StatusNotFound, "")
	wantStatus(t, get(t, a, "/media/players/ann", bears...), http.StatusOK, "")
}

func TestStreamerConsentGatesProfile(t *testing.T) {
	a, s, streamer, admin, _, _ := streamerAPI(t)
	a.WithDataDir(t.TempDir())
	wantStatus(t, post(t, a, "/api/streamer/profile", `{"name":"Demo-Streamer","bio":"Hallo","twitch":"https://www.twitch.tv/demo","public":true}`, streamer...),
		http.StatusOK, "")
	wantStatus(t, postImage(t, a, "/api/streamer/photo", "image/png", pngBytes(t, 8, 8), streamer...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/streamer/consent", `{"consent":false}`, streamer...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/streamer/consent", `{}`, streamer...), http.StatusBadRequest, "bad_request")

	p := decode[publicStreamerResp](t, get(t, a, "/api/public/streamers/demo-streamer").Body.Bytes())
	if p.Name != "Demo-Streamer" || p.PhotoURL != nil || p.Bio != nil || p.Twitch != nil || p.Stats == nil || p.Stats.Streams == 0 {
		t.Fatalf("before consent = %+v", p)
	}
	list := get(t, a, "/api/public/streamers")
	if strings.Contains(list.Body.String(), "Hallo") || strings.Contains(list.Body.String(), "twitch.tv/demo") {
		t.Fatal(list.Body)
	}
	wantStatus(t, get(t, a, "/media/streamers/demo-streamer"), http.StatusNotFound, "")
	for _, who := range [][]string{streamer, admin} {
		wantStatus(t, get(t, a, "/media/streamers/demo-streamer", who...), http.StatusOK, "")
	}
	me := get(t, a, "/api/streamer/me", streamer...)
	if !strings.Contains(me.Body.String(), `"consent":null`) {
		t.Fatalf("own profile = %s", me.Body)
	}

	rec := post(t, a, "/api/streamer/consent", `{"consent":true}`, streamer...)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"consent":{"at":"`) {
		t.Fatalf("after consent = %s", rec.Body)
	}
	if got := sqlString(t, s, "SELECT action FROM audit_log ORDER BY id DESC LIMIT 1"); got != "streamer.consent" {
		t.Fatalf("audit = %s", got)
	}
	p = decode[publicStreamerResp](t, get(t, a, "/api/public/streamers/demo-streamer").Body.Bytes())
	if p.PhotoURL == nil || deref(p.Bio) != "Hallo" || deref(p.Twitch) != "https://www.twitch.tv/demo" {
		t.Fatalf("after consent = %+v", p)
	}
	wantStatus(t, get(t, a, "/media/streamers/demo-streamer"), http.StatusOK, "")

	exec(t, s, "UPDATE streamers SET public = 0 WHERE slug = 'demo-streamer'")
	wantStatus(t, get(t, a, "/media/streamers/demo-streamer"), http.StatusNotFound, "")
	wantStatus(t, get(t, a, "/media/streamers/demo-streamer", streamer...), http.StatusOK, "")
	exec(t, s, "UPDATE streamers SET public = 1 WHERE slug = 'demo-streamer'")

	// An admin may hide the profile again, but not agree in the streamer's place.
	pick := "/api/streamer/consent?streamer=demo-streamer"
	wantStatus(t, post(t, a, pick, `{"consent":false}`, admin...), http.StatusOK, "")
	if got := sqlString(t, s, "SELECT action FROM audit_log ORDER BY id DESC LIMIT 1"); got != "streamer.consent_withdraw" {
		t.Fatalf("audit = %s", got)
	}
	wantStatus(t, post(t, a, pick, `{"consent":true}`, admin...), http.StatusForbidden, "forbidden")
	if me := get(t, a, "/api/streamer/me?streamer=demo-streamer", admin...); !strings.Contains(me.Body.String(), `"canConsent":false`) {
		t.Fatalf("admin's view = %s", me.Body)
	}
	if me := get(t, a, "/api/streamer/me", streamer...); !strings.Contains(me.Body.String(), `"canConsent":true`) {
		t.Fatalf("streamer's view = %s", me.Body)
	}
	wantStatus(t, post(t, a, "/api/streamer/consent", `{"consent":true}`, streamer...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/streamer/consent", `{"consent":false}`, streamer...), http.StatusOK, "")
	if got := sqlString(t, s, "SELECT action FROM audit_log ORDER BY id DESC LIMIT 1"); got != "streamer.consent_withdraw" {
		t.Fatalf("audit = %s", got)
	}
	wantStatus(t, get(t, a, "/media/streamers/demo-streamer"), http.StatusNotFound, "")
}

func TestPublicListsHidePhotosWithoutConsent(t *testing.T) {
	a, s, c := managerLeague(t)
	exec(t, s, `UPDATE players SET image_path = 'private/players/ann.png' WHERE slug = 'ann';
		INSERT INTO players (id, slug, name, image_path) VALUES (9, 'zed', 'Zed', 'private/players/zed.png');
		INSERT INTO tournaments (id, slug, name, rounds_total, created_at) VALUES (1, 'quali', 'Quali', 3, '2026-09-01T00:00:00Z');
		INSERT INTO participants (id, tournament_id, team_id, seed, created_at) VALUES (1, 1, 1, 1, '2026-09-01T00:00:00Z');
		INSERT INTO t_roster (participant_id, player_id, added_at) VALUES (1, 1, '2026-09-01T00:00:00Z'), (1, 9, '2026-09-01T00:00:00Z')`)
	quali := "/api/public/tournament-current/team/crows"
	if rec := get(t, a, quali); !strings.Contains(rec.Body.String(), `"Zed"`) || strings.Contains(rec.Body.String(), "/media/players/zed") {
		t.Fatalf("qualifier-only player before consent: %s", rec.Body)
	}
	paths := []string{"/api/players/index", "/api/public/elo", "/api/public/tournament-current/team/crows"}
	for _, path := range paths {
		rec := get(t, a, path)
		wantStatus(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"Ann"`) || strings.Contains(rec.Body.String(), "/media/players/ann") {
			t.Fatalf("%s before consent: %s", path, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/manager/team/crows/consent", `{"consent":true}`, c...), http.StatusOK, "")
	exec(t, s, "INSERT INTO player_photo_consents (player_id, consented_at) VALUES (1, '2026-12-19T12:00:00Z'), (9, '2026-12-19T12:00:00Z')")
	for _, path := range paths {
		if rec := get(t, a, path); !strings.Contains(rec.Body.String(), "/media/players/ann?v=ann") {
			t.Fatalf("%s after consent: %s", path, rec.Body)
		}
	}
	if rec := get(t, a, quali); !strings.Contains(rec.Body.String(), "/media/players/zed?v=zed") {
		t.Fatalf("qualifier-only player after consent: %s", rec.Body)
	}
}

func TestQualiManagerRecordsPhotoConsent(t *testing.T) {
	a, s, ses := qualiAPI(t)
	a.WithDataDir(t.TempDir())
	managed := func(email string) string {
		return sqlString(t, s, `SELECT t.slug FROM team_managers tm JOIN accounts ac ON ac.id = tm.account_id JOIN teams t ON t.id = tm.team_id WHERE ac.email = '`+email+`'`)
	}
	team, rival := managed("quali@example.org"), managed("quali2@example.org")
	base := "/api/manager/team/" + team + "/quali"
	player := getAs[managerQualiJSON](t, a, base, ses.quali...).Players[0]
	path := base + "/players/" + strconv.FormatInt(player.ID, 10)
	wantStatus(t, postImage(t, a, path+"/photo", "image/png", pngBytes(t, 8, 8), ses.quali...), http.StatusOK, "")
	public := func() int { return get(t, a, "/media/players/"+player.Slug).Code }

	const consent = `{"consent":true,"over16":true}`
	wantStatus(t, post(t, a, path+"/photo-consent", consent, ses.quali2...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/manager/team/"+rival+"/quali/players/"+strconv.FormatInt(player.ID, 10)+"/photo-consent", consent, ses.quali2...),
		http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, path+"/photo-consent", `{"consent":true}`, ses.quali...), http.StatusBadRequest, "bad_request")
	if public() != http.StatusNotFound {
		t.Fatal("photo public without the consent")
	}
	rec := post(t, a, path+"/photo-consent", consent, ses.quali...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[managerQualiJSON](t, rec.Body.Bytes()); !got.Players[0].PhotoConsent || public() != http.StatusOK {
		t.Fatalf("after the consent: %+v, photo %d", got.Players[0], public())
	}
	if e := lastAudit(t, a, ses.admin); e.Action != "player.photo.consent" {
		t.Fatalf("audit = %s", e.Action)
	}
	wantStatus(t, post(t, a, path+"/photo-consent", `{"consent":false}`, ses.quali...), http.StatusOK, "")
	if public() != http.StatusNotFound {
		t.Fatal("photo public after the withdrawal")
	}

	exec(t, s, "UPDATE tournaments SET status = 'complete'")
	wantStatus(t, post(t, a, path+"/photo-consent", consent, ses.quali...), http.StatusNotFound, "not_found")
}
