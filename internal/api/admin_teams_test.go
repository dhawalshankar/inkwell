package api

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

const teamBody = `{"slug":"tintenfische","name":"Tintenfische Köln","short":"TFK","founded":"2023",
	"discord":"https://discord.example/tfk","logoScale":1,"active":true,"sortOrder":0}`

// teamSeason sets up an admin, a data directory and two seasons (1 current,
// 2 not) and returns the admin's cookie header.
func teamSeason(t *testing.T) (*API, *store.Store, string, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	dir := t.TempDir()
	a.WithDataDir(dir)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	exec(t, s, `INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1), (2, 'Saison 2', '2025-09-01', 0)`)
	return a, s, dir, []string{"Cookie", cookie + "=" + session}
}

func lastAudit(t *testing.T, a *API, c []string) auditEntryJSON {
	t.Helper()
	return decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes()).Entries[0]
}

func TestAdminTeamsOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/teams"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/teams", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/teams", teamBody, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	rec := postImage(t, a, "/api/admin/teams/1/logo", "image/png", pngBytes(t, 8, 8), "Cookie", cookie+"="+judge)
	wantStatus(t, rec, http.StatusForbidden, "forbidden")
}

func TestAdminTeamsCreateEditDelete(t *testing.T) {
	a, _, _, c := teamSeason(t)

	rec := post(t, a, "/api/admin/teams", teamBody, c...)
	wantStatus(t, rec, http.StatusOK, "")
	team := decode[adminTeamJSON](t, rec.Body.Bytes())
	if team.Slug != "tintenfische" || *team.Short != "TFK" || team.Entry != nil || team.Logo != nil || team.Imported {
		t.Fatalf("created = %+v", team)
	}
	if e := lastAudit(t, a, c); e.Action != "team.create" || *e.Target != "Tintenfische Köln" {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// Slug and name (any case) are unique.
	wantStatus(t, post(t, a, "/api/admin/teams", teamBody, c...), http.StatusConflict, "conflict")
	other := strings.Replace(teamBody, `"slug":"tintenfische"`, `"slug":"andere"`, 1)
	wantStatus(t, post(t, a, "/api/admin/teams", strings.Replace(other, "Tintenfische Köln", " tintenfische köln ", 1), c...), http.StatusConflict, "conflict")

	// Edit: empty texts clear, and the audit entry keeps only what changed.
	edit := strings.NewReplacer(`"short":"TFK"`, `"short":"  "`, `"sortOrder":0`, `"sortOrder":3`).Replace(teamBody)
	rec = post(t, a, fmt.Sprintf("/api/admin/teams/%d", team.ID), edit, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminTeamJSON](t, rec.Body.Bytes()); got.Short != nil || got.SortOrder != 3 {
		t.Fatalf("edited = %+v", got)
	}
	if e := lastAudit(t, a, c); e.Action != "team.update" || string(e.Detail) != `{"from":{"short":"TFK","sortOrder":0},"to":{"short":"–","sortOrder":3}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	wantStatus(t, post(t, a, "/api/admin/teams/999", teamBody, c...), http.StatusNotFound, "not_found")

	// The public team page follows.
	if got := getJSON[map[string]any](t, a, "/api/public/team/tintenfische"); got["short"] != nil {
		t.Fatalf("public team = %v", got)
	}

	// A team in a season stays; once out of it, it can go.
	path := fmt.Sprintf("/api/admin/teams/%d", team.ID)
	wantStatus(t, post(t, a, path+"/seasons/1", `{"division":1,"qualifier":false}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path+"/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, path+"/seasons/1/delete", `{}`, c...), http.StatusOK, "")
	if rec := post(t, a, path+"/delete", `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if list := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams", c...).Body.Bytes()); len(list.Teams) != 0 {
		t.Fatalf("teams after delete = %+v", list.Teams)
	}
}

func TestAdminTeamValidation(t *testing.T) {
	a, _, _, c := teamSeason(t)
	for _, tc := range []struct{ from, to string }{
		{`"name":"Tintenfische Köln"`, `"name":" "`},
		{`"name":"Tintenfische Köln",`, ``},
		{`"name":"Tintenfische Köln"`, `"name":"` + strings.Repeat("x", 61) + `"`},
		{`"tintenfische"`, `"Tintenfische"`},
		{`"tintenfische"`, `"tinten--fische"`},
		{`"tintenfische"`, `"-tinten"`},
		{`"tintenfische"`, `""`},
		{`"TFK"`, `"TINTENFISCH"`},
		{`"https://discord.example/tfk"`, `"http://discord.example/tfk"`},
		{`"https://discord.example/tfk"`, `"javascript:alert(1)"`},
		{`"logoScale":1`, `"logoScale":0`},
		{`"logoScale":1`, `"logoScale":5`},
		{`"sortOrder":0`, `"sortOrder":1000`},
		{`"active":true,`, ``},
	} {
		body := strings.Replace(teamBody, tc.from, tc.to, 1)
		wantStatus(t, post(t, a, "/api/admin/teams", body, c...), http.StatusBadRequest, "bad_request")
	}
	if list := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams", c...).Body.Bytes()); len(list.Teams) != 0 {
		t.Fatalf("teams = %+v", list.Teams)
	}
}

func TestAdminTeamEntries(t *testing.T) {
	a, s, _, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name, source_id) VALUES (1, 'a', 'A', 'team:1'), (2, 'b', 'B', NULL), (3, 'c', 'C', NULL)`)

	wantStatus(t, post(t, a, "/api/admin/teams/1/seasons/1", `{"division":2,"qualifier":false}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/teams/2/seasons/1", `{"division":1,"qualifier":false}`, c...), http.StatusOK, "")
	if e := lastAudit(t, a, c); e.Action != "team.entry.create" || *e.Target != "B, Saison 3" || string(e.Detail) != `{"division":1,"qualifier":false}` {
		t.Fatalf("audit = %s %v %s", e.Action, e.Target, e.Detail)
	}
	for _, body := range []string{`{"division":0,"qualifier":false}`, `{"division":11,"qualifier":false}`, `{"division":1}`} {
		wantStatus(t, post(t, a, "/api/admin/teams/3/seasons/1", body, c...), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, post(t, a, "/api/admin/teams/3/seasons/9", `{"division":1,"qualifier":false}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/teams/9/seasons/1", `{"division":1,"qualifier":false}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/teams/3/seasons/1/delete", `{}`, c...), http.StatusNotFound, "not_found")

	// The current season by default: its teams by division, then the others.
	list := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams", c...).Body.Bytes())
	var order []string
	for _, tm := range list.Teams {
		order = append(order, tm.Slug)
	}
	if list.Season.ID != 1 || strings.Join(order, " ") != "b a c" || list.Teams[1].Entry.Division != 2 || !list.Teams[1].Imported || list.Teams[2].Entry != nil {
		t.Fatalf("list = %+v", list)
	}
	if other := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams?season=2", c...).Body.Bytes()); other.Teams[0].Entry != nil {
		t.Fatalf("season 2 = %+v", other.Teams)
	}
	wantStatus(t, get(t, a, "/api/admin/teams?season=9", c...), http.StatusNotFound, "not_found")

	// The public overview shows the divisions.
	if got := getJSON[[]map[string]any](t, a, "/api/teams"); len(got) != 3 || got[0]["slug"] != "b" {
		t.Fatalf("public teams = %v", got)
	}

	// Moving to division 1 and becoming a qualifier is one change.
	rec := post(t, a, "/api/admin/teams/1/seasons/1", `{"division":1,"qualifier":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminTeamJSON](t, rec.Body.Bytes()); got.Entry == nil || !got.Entry.Qualifier || got.Entry.Division != 1 {
		t.Fatalf("moved = %+v", got)
	}
	if e := lastAudit(t, a, c); e.Action != "team.entry.update" || string(e.Detail) != `{"from":{"division":2,"qualifier":false},"to":{"division":1,"qualifier":true}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// With a match, the division stays and so does the entry; with a player
	// on the roster, the entry stays.
	exec(t, s, `INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
		INSERT INTO matches (season_id, matchday_id, team_a, team_b) VALUES (1, 1, 1, 2);
		INSERT INTO teams (id, slug, name) VALUES (4, 'd', 'D');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 4, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'p', 'P');
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (1, 1, 4)`)
	wantStatus(t, post(t, a, "/api/admin/teams/2/seasons/1", `{"division":2,"qualifier":false}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/teams/2/seasons/1/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/teams/4/seasons/1/delete", `{}`, c...), http.StatusConflict, "conflict")
	// Saving the same division again is fine.
	wantStatus(t, post(t, a, "/api/admin/teams/2/seasons/1", `{"division":1,"qualifier":false}`, c...), http.StatusOK, "")
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.NRGBA{uint8(x), 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func postImage(t *testing.T, h http.Handler, path, contentType string, body []byte, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAdminTeamLogo(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B')`)
	wantStatus(t, get(t, a, "/media/teams/a"), http.StatusNotFound, "")

	// Not an image, the wrong type, another site, too large.
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/png", []byte("<svg/>"), c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/svg+xml", []byte("<svg/>"), c...), http.StatusUnsupportedMediaType, "unsupported_media_type")
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/png", pngBytes(t, 8, 8), append(c, "Sec-Fetch-Site", "cross-site")...), http.StatusForbidden, "forbidden")
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/png", make([]byte, maxLogoUpload+1), c...), http.StatusRequestEntityTooLarge, "too_large")
	wantStatus(t, postImage(t, a, "/api/admin/teams/9/logo", "image/png", pngBytes(t, 8, 8), c...), http.StatusNotFound, "not_found")

	logo := pngBytes(t, 2000, 1000)
	rec := postImage(t, a, "/api/admin/teams/1/logo", "image/png", logo, c...)
	wantStatus(t, rec, http.StatusOK, "")
	team := decode[adminTeamJSON](t, rec.Body.Bytes())
	if team.Logo == nil {
		t.Fatalf("uploaded = %+v", team)
	}
	if e := lastAudit(t, a, c); e.Action != "team.logo" || *e.Target != "A" {
		t.Fatalf("audit = %s", e.Action)
	}
	// The same file for team B is stored once.
	wantStatus(t, postImage(t, a, "/api/admin/teams/2/logo", "image/png", logo, c...), http.StatusOK, "")
	files, _ := filepath.Glob(filepath.Join(dir, "uploads", "teams", "*"))
	if len(files) != 1 || filepath.Base(files[0]) != *team.Logo {
		t.Fatalf("files = %v", files)
	}

	// Served scaled down, with the hash as ETag; the public pages say there is a logo.
	rec = get(t, a, "/media/teams/a")
	wantStatus(t, rec, http.StatusOK, "")
	img, err := png.DecodeConfig(rec.Body)
	if err != nil || img.Width != 1024 || img.Height != 512 || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("served %v %+v %s", err, img, rec.Header())
	}
	etag := rec.Header().Get("ETag")
	if etag != `"`+strings.TrimSuffix(*team.Logo, ".png")+`"` {
		t.Fatalf("ETag = %s", etag)
	}
	if rec := get(t, a, "/media/teams/a", "If-None-Match", etag); rec.Code != http.StatusNotModified {
		t.Fatalf("revalidation = %d", rec.Code)
	}
	if got := getJSON[[]map[string]any](t, a, "/api/teams"); got[0]["logoSlug"] != "a" {
		t.Fatalf("public teams = %v", got)
	}
	v := strings.TrimSuffix(*team.Logo, ".png")
	if got := getJSON[map[string]map[string]string](t, a, "/api/public/logos")["teams"]; len(got) != 2 || got["a"] != v || got["b"] != v {
		t.Fatalf("logos = %v", got)
	}

	// Replaced and removed logos stay on disk until the sweep (internal/jobs).
	rec = postImage(t, a, "/api/admin/teams/1/logo", "image/png", pngBytes(t, 16, 16), c...)
	wantStatus(t, rec, http.StatusOK, "")
	newLogo := *decode[adminTeamJSON](t, rec.Body.Bytes()).Logo
	rec = post(t, a, "/api/admin/teams/2/logo/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminTeamJSON](t, rec.Body.Bytes()); got.Logo != nil {
		t.Fatalf("after delete = %+v", got)
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatalf("removed logo deleted by the request: %v", err)
	}
	if e := lastAudit(t, a, c); e.Action != "team.logo_delete" || *e.Target != "B" {
		t.Fatalf("audit = %s", e.Action)
	}
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/png", pngBytes(t, 24, 24), c...), http.StatusOK, "")
	if _, err := os.Stat(filepath.Join(dir, "uploads", "teams", newLogo)); err != nil {
		t.Fatalf("replaced logo deleted by the request: %v", err)
	}
	wantStatus(t, get(t, a, "/media/teams/b"), http.StatusNotFound, "")
	wantStatus(t, get(t, a, "/media/teams/a"), http.StatusOK, "")
	if got := getJSON[map[string]map[string]string](t, a, "/api/public/logos")["teams"]; len(got) != 1 || got["a"] == "" {
		t.Fatalf("logos after delete = %v", got)
	}

	// A path outside the logo directory isn't served.
	exec(t, s, `UPDATE teams SET logo_path = 'private/players/x.png' WHERE id = 2`)
	wantStatus(t, get(t, a, "/media/teams/b"), http.StatusNotFound, "")
}

func TestUploadTouchesAReusedFile(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B')`)
	logo := pngBytes(t, 8, 8)
	wantStatus(t, postImage(t, a, "/api/admin/teams/1/logo", "image/png", logo, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/teams/1/logo/delete", `{}`, c...), http.StatusOK, "")
	files, _ := filepath.Glob(filepath.Join(dir, "uploads", "teams", "*"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(files[0], old, old); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, postImage(t, a, "/api/admin/teams/2/logo", "image/png", logo, c...), http.StatusOK, "")
	info, err := os.Stat(files[0])
	if err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("reused file not touched: %v %v", err, info.ModTime())
	}
}

func TestAdminTeamEntryRefusesSharedDACHManager(t *testing.T) {
	a, s, _, c := teamSeason(t)
	exec(t, s, `INSERT INTO seasons (id, name, starts_on, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO accounts (id, email, name, password_hash) VALUES (50, 'm@example.org', 'M', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (50, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 50, '2027-01-01T00:00:00Z'), (2, 50, '2027-01-01T00:00:00Z')`)
	body := `{"division":1,"qualifier":false}`

	wantStatus(t, post(t, a, "/api/admin/teams/1/seasons/4", body, c...), http.StatusOK, "")
	rec := post(t, a, "/api/admin/teams/2/seasons/4", body, c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Manager von B ") {
		t.Errorf("message: %s", rec.Body.String())
	}
	wantStatus(t, post(t, a, "/api/admin/teams/2/seasons/1", body, c...), http.StatusOK, "")

	// The admin pages send a dach2027 season's rosters to /admin/kader.
	for _, page := range []string{"teams", "players"} {
		for season, want := range map[string]bool{"4": true, "1": false} {
			got := decode[struct {
				DACH bool `json:"dach2027"`
			}](t, get(t, a, "/api/admin/"+page+"?season="+season, c...).Body.Bytes())
			if got.DACH != want {
				t.Errorf("%s of season %s: dach2027 = %v", page, season, got.DACH)
			}
		}
	}
}
