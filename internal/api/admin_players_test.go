package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"inkwell/internal/store"
)

const playerBody = `{"slug":"mira-tinte","name":"Mira Tinte","nickname":"Mira","discord":"mira.tinte"}`

func TestAdminPlayersOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	exec(t, s, `INSERT INTO players (id, slug, name, image_path) VALUES (1, 'p', 'P', 'private/players/x.png')`)
	wantStatus(t, get(t, a, "/api/admin/players"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/players/1/photo"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/players/1/photo", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/players", playerBody, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	rec := postImage(t, a, "/api/admin/players/1/photo", "image/png", pngBytes(t, 8, 8), "Cookie", cookie+"="+judge)
	wantStatus(t, rec, http.StatusForbidden, "forbidden")
}

func TestAdminPlayersCreateEditDelete(t *testing.T) {
	a, s, dir, c := teamSeason(t)

	rec := post(t, a, "/api/admin/players", playerBody, c...)
	wantStatus(t, rec, http.StatusOK, "")
	p := decode[adminPlayerJSON](t, rec.Body.Bytes())
	if p.Slug != "mira-tinte" || *p.Nickname != "Mira" || *p.Discord != "mira.tinte" || p.Roster != nil || p.Photo != nil || p.Imported || len(p.Aliases) != 0 {
		t.Fatalf("created = %+v", p)
	}
	if e := lastAudit(t, a, c); e.Action != "player.create" || *e.Target != "Mira Tinte" {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	// Two people may share a name, not an address, and not an old address.
	wantStatus(t, post(t, a, "/api/admin/players", playerBody, c...), http.StatusConflict, "conflict")
	exec(t, s, `INSERT INTO player_aliases (alias, slug) VALUES ('mira', 'mira-tinte'), ('alt', 'jemand')`)
	wantStatus(t, post(t, a, "/api/admin/players", strings.Replace(playerBody, `"mira-tinte"`, `"alt"`, 1), c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/players", strings.Replace(playerBody, `"mira-tinte"`, `"mira-2"`, 1), c...), http.StatusOK, "")

	// A new address takes the old addresses along; empty texts clear.
	path := fmt.Sprintf("/api/admin/players/%d", p.ID)
	edit := strings.NewReplacer(`"mira-tinte"`, `"mira-t"`, `"nickname":"Mira"`, `"nickname":" "`).Replace(playerBody)
	rec = post(t, a, path, edit, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminPlayerJSON](t, rec.Body.Bytes()); got.Slug != "mira-t" || got.Nickname != nil || strings.Join(got.Aliases, " ") != "mira" {
		t.Fatalf("edited = %+v", got)
	}
	if e := lastAudit(t, a, c); e.Action != "player.update" ||
		string(e.Detail) != `{"from":{"nickname":"Mira","slug":"mira-tinte"},"to":{"nickname":"–","slug":"mira-t"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	if got := getJSON[map[string]any](t, a, "/api/player/mira"); got["slug"] != "mira-t" {
		t.Fatalf("old address leads to %v", got["slug"])
	}
	wantStatus(t, post(t, a, "/api/admin/players/999", playerBody, c...), http.StatusNotFound, "not_found")

	// On a roster or with a table played, a player stays.
	exec(t, s, `INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (2, 1, 1), (2, 2, 1);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 2, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 2, 1, 1, 2);
		INSERT INTO players (id, slug, name) VALUES (50, 'gast', 'Gast');
		INSERT INTO pairings (match_id, table_no, player_a) VALUES (1, 1, 50)`)
	wantStatus(t, post(t, a, "/api/admin/players/50/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, path+"/seasons/2", `{"team":1,"role":"player"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path+"/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, path+"/seasons/2/delete", `{}`, c...), http.StatusOK, "")
	wantStatus(t, postImage(t, a, path+"/photo", "image/png", pngBytes(t, 8, 8), c...), http.StatusOK, "")
	if rec := post(t, a, path+"/delete", `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "private", "players", "*")); len(files) != 1 {
		t.Fatalf("files = %v, want the photo left for the sweep", files)
	}
	if e := lastAudit(t, a, c); e.Action != "player.delete" || *e.Target != "Mira Tinte" {
		t.Fatalf("audit = %s", e.Action)
	}
	if got := sqlString(t, s, "SELECT group_concat(alias) FROM player_aliases"); got != "alt" {
		t.Fatalf("aliases left = %s", got)
	}
}

func TestAdminPlayerValidation(t *testing.T) {
	a, _, _, c := teamSeason(t)
	for _, tc := range []struct{ body, field string }{
		{`{"slug":"a","name":"  "}`, "name"},
		{`{"slug":"a"}`, ""},
		{`{"slug":"A b","name":"A"}`, "slug"},
		{`{"slug":"a","name":"` + strings.Repeat("x", 61) + `"}`, "name"},
		{`{"slug":"a","name":"A","nickname":"` + strings.Repeat("x", 41) + `"}`, "nickname"},
		{`{"slug":"a","name":"A","discord":"https://discord.gg/x"}`, "discord"},
		{`{"slug":"a","name":"A","discord":"zwei worte"}`, "discord"},
	} {
		rec := post(t, a, "/api/admin/players", tc.body, c...)
		if got := decode[struct{ Error Error }](t, rec.Body.Bytes()).Error.Field; rec.Code != http.StatusBadRequest || got != tc.field {
			t.Errorf("%s: %d %s, want field %q", tc.body, rec.Code, rec.Body, tc.field)
		}
	}
}

func TestAdminRosters(t *testing.T) {
	a, s, _, c := teamSeason(t)
	exec(t, s, `UPDATE seasons SET source_id = 'season:3' WHERE id = 1;
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B'), (3, 'c', 'C');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 2), (2, 3, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'lou', 'Lou')`)

	wantStatus(t, post(t, a, "/api/admin/players/1/seasons/1", `{"team":1,"role":"captain"}`, c...), http.StatusOK, "")
	if e := lastAudit(t, a, c); e.Action != "roster.create" || *e.Target != "Kim, Saison 3" || string(e.Detail) != `{"role":"captain","team":"A"}` {
		t.Fatalf("audit = %s %v %s", e.Action, e.Target, e.Detail)
	}
	for body, want := range map[string]int{
		`{"team":1,"role":"coach"}`:  http.StatusBadRequest,
		`{"team":1}`:                 http.StatusBadRequest,
		`{"team":3,"role":"player"}`: http.StatusBadRequest, // C plays Saison 2 only
	} {
		if rec := post(t, a, "/api/admin/players/2/seasons/1", body, c...); rec.Code != want {
			t.Errorf("%s: %d, want %d", body, rec.Code, want)
		}
	}
	wantStatus(t, post(t, a, "/api/admin/players/2/seasons/9", `{"team":1,"role":"player"}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/players/9/seasons/1", `{"team":1,"role":"player"}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/players/2/seasons/1/delete", `{}`, c...), http.StatusNotFound, "not_found")

	// The current season by default, with its teams by division; the season was imported.
	list := decode[adminPlayersResponse](t, get(t, a, "/api/admin/players", c...).Body.Bytes())
	if list.Season.ID != 1 || !list.SeasonImported || len(list.Teams) != 2 || list.Teams[1].Slug != "b" || list.Teams[1].Division != 2 ||
		len(list.Players) != 2 || list.Players[0].Roster == nil || list.Players[0].Roster.Team != "A" || list.Players[1].Roster != nil {
		t.Fatalf("list = %+v", list)
	}
	if other := decode[adminPlayersResponse](t, get(t, a, "/api/admin/players?season=2", c...).Body.Bytes()); other.SeasonImported ||
		other.Players[0].Roster != nil || len(other.Teams) != 1 {
		t.Fatalf("season 2 = %+v", other)
	}
	// The public team page lists the roster.
	if got := getJSON[map[string]any](t, a, "/api/public/team/a"); !strings.Contains(fmt.Sprint(got), "Kim") {
		t.Fatalf("public team = %v", got)
	}

	// Moving team and role is one change.
	rec := post(t, a, "/api/admin/players/1/seasons/1", `{"team":2,"role":"player"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminPlayerJSON](t, rec.Body.Bytes()); got.Roster == nil || got.Roster.TeamID != 2 || got.Roster.Role != "player" {
		t.Fatalf("moved = %+v", got)
	}
	if e := lastAudit(t, a, c); e.Action != "roster.update" || string(e.Detail) != `{"from":{"role":"captain","team":"A"},"to":{"role":"player","team":"B"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// Once Kim has played (or submitted a deck) for B this season, Kim stays
	// with B: the role can still change.
	exec(t, s, `INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 1, 1, 2, 1);
		INSERT INTO pairings (match_id, table_no, player_a) VALUES (1, 1, 1)`)
	wantStatus(t, post(t, a, "/api/admin/players/1/seasons/1", `{"team":1,"role":"player"}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/players/1/seasons/1/delete", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/players/1/seasons/1", `{"team":2,"role":"sub"}`, c...), http.StatusOK, "")
	got := decode[adminPlayersResponse](t, get(t, a, "/api/admin/players", c...).Body.Bytes()).Players[0]
	if got.SeasonPlayed != 1 || got.SeasonGames != 1 || got.Games != 1 || got.Roster.Role != "sub" {
		t.Fatalf("kim = %+v", got)
	}
}

func TestAdminPlayerPhoto(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name, publish_consent_at) VALUES (1, 'a', 'A', '2026-11-01T00:00:00Z');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'lou', 'Lou');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (1, 1, 1, 'player'), (1, 2, 1, 'player')`)
	wantStatus(t, get(t, a, "/api/admin/players/1/photo", c...), http.StatusNotFound, "not_found")
	wantStatus(t, postImage(t, a, "/api/admin/players/1/photo", "image/png", []byte("nope"), c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, postImage(t, a, "/api/admin/players/9/photo", "image/png", pngBytes(t, 8, 8), c...), http.StatusNotFound, "not_found")

	photo := pngBytes(t, 600, 800)
	rec := postImage(t, a, "/api/admin/players/1/photo", "image/png", photo, c...)
	wantStatus(t, rec, http.StatusOK, "")
	p := decode[adminPlayerJSON](t, rec.Body.Bytes())
	if p.Photo == nil {
		t.Fatalf("uploaded = %+v", p)
	}
	if e := lastAudit(t, a, c); e.Action != "player.photo" || *e.Target != "Kim" {
		t.Fatalf("audit = %s", e.Action)
	}
	wantStatus(t, postImage(t, a, "/api/admin/players/2/photo", "image/png", photo, c...), http.StatusOK, "")
	files, _ := filepath.Glob(filepath.Join(dir, "private", "players", "*"))
	if len(files) != 1 || filepath.Base(files[0]) != *p.Photo {
		t.Fatalf("files = %v", files)
	}
	// Only the admin sees the private file, and nothing caches it.
	rec = get(t, a, "/api/admin/players/1/photo", c...)
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("served %s", rec.Header())
	}
	// The team's consent doesn't publish it; the player's own does, and only
	// together with the 16+ statement.
	wantStatus(t, get(t, a, "/media/players/kim"), http.StatusNotFound, "")
	wantStatus(t, post(t, a, "/api/admin/players/1/photo-consent", `{"consent":true}`, c...), http.StatusBadRequest, "bad_request")
	rec = post(t, a, "/api/admin/players/1/photo-consent", `{"consent":true,"over16":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if !decode[adminPlayerJSON](t, rec.Body.Bytes()).PhotoConsent {
		t.Fatalf("consent not reported: %s", rec.Body)
	}
	// Caches ask again every time.
	want := "/media/players/kim?v=" + strings.TrimSuffix(*p.Photo, filepath.Ext(*p.Photo))
	if got := getJSON[map[string]any](t, a, "/api/player/kim")["player"].(map[string]any)["imageUrl"]; got != want {
		t.Fatalf("public imageUrl = %v, want %s", got, want)
	}
	rec = get(t, a, "/media/players/kim")
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "public, no-cache" || rec.Header().Get("ETag") == "" {
		t.Fatalf("served %s", rec.Header())
	}
	wantStatus(t, get(t, a, "/media/players/lou"), http.StatusNotFound, "")
	wantStatus(t, post(t, a, "/api/admin/players/2/photo-consent", `{"consent":true,"over16":true}`, c...), http.StatusOK, "")
	wantStatus(t, get(t, a, "/media/players/lou"), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/players/1/photo-consent", `{"consent":false}`, c...), http.StatusOK, "")
	wantStatus(t, get(t, a, "/media/players/kim"), http.StatusNotFound, "")
	if got := sqlString(t, s, "SELECT group_concat(action, ' ') FROM (SELECT action FROM audit_log WHERE action LIKE 'player.photo.%' ORDER BY id)"); got != "player.photo.consent player.photo.consent player.photo.consent_withdraw" {
		t.Fatalf("audit = %s", got)
	}
	rec = postImage(t, a, "/api/admin/players/1/photo", "image/png", pngBytes(t, 16, 16), c...)
	wantStatus(t, rec, http.StatusOK, "")
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatalf("Lou's photo is gone: %v", err)
	}
	// Removing Lou's photo keeps the importer from bringing it back, and the
	// file, now unused, goes at once.
	rec = post(t, a, "/api/admin/players/2/photo/delete", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminPlayerJSON](t, rec.Body.Bytes()); got.Photo != nil {
		t.Fatalf("after delete = %+v", got)
	}
	if _, err := os.Stat(files[0]); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed photo still there: %v", err)
	}
	if got := sqlString(t, s, "SELECT image_set_at IS NOT NULL FROM players WHERE id = 2"); got != "1" {
		t.Fatalf("image_set_at not set")
	}
	if e := lastAudit(t, a, c); e.Action != "player.photo_delete" || *e.Target != "Lou" {
		t.Fatalf("audit = %s", e.Action)
	}

	// A path outside the photo directory isn't served.
	exec(t, s, `UPDATE players SET image_path = 'uploads/teams/x.png' WHERE id = 2`)
	wantStatus(t, get(t, a, "/api/admin/players/2/photo", c...), http.StatusNotFound, "not_found")
}

func TestAdminErasePlayer(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO players (id, slug, name, nickname, discord) VALUES (1, 'kim', 'Kim', 'K', 'kim.d'), (2, 'lou', 'Lou', NULL, NULL);
		INSERT INTO player_aliases (alias, slug) VALUES ('kimmy', 'kim');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (1, 1, 1, 'captain');
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 1, 1, 1, 2);
		INSERT INTO pairings (match_id, table_no, player_a) VALUES (1, 1, 1)`)
	rec := postImage(t, a, "/api/admin/players/1/photo", "image/png", pngBytes(t, 8, 8), c...)
	wantStatus(t, rec, http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/players/1", `{"slug":"kim","name":"Kim B","nickname":"K","discord":"kim.d"}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/players/1/seasons/1", `{"team":1,"role":"player"}`, c...), http.StatusOK, "")
	// Lou happens to be called Kim B too; their entries aren't Kim's.
	wantStatus(t, post(t, a, "/api/admin/players/2", `{"slug":"lou","name":"Kim B"}`, c...), http.StatusOK, "")

	// Lou has no results: deleting is the way for them.
	wantStatus(t, post(t, a, "/api/admin/players/2/erase", `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/players/9/erase", `{}`, c...), http.StatusNotFound, "not_found")

	rec = post(t, a, "/api/admin/players/1/erase", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminPlayerJSON](t, rec.Body.Bytes())
	if got.Slug != "geloescht-1" || got.Name != store.ErasedName || got.Nickname != nil || got.Discord != nil || got.Photo != nil ||
		len(got.Aliases) != 0 || !got.Erased || got.Games != 1 || got.Seasons != 1 {
		t.Fatalf("erased = %+v", got)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "private", "players", "*")); len(files) != 0 {
		t.Fatalf("photo kept: %v", files)
	}
	if n := sqlString(t, s, `SELECT count(*) FROM audit_log WHERE player_id = 1 AND (target LIKE '%Kim%' OR detail LIKE '%kim%')`); n != "0" {
		t.Fatalf("%s log entries still name Kim", n)
	}
	if got := sqlString(t, s, `SELECT target FROM audit_log WHERE player_id = 1 AND action = 'roster.update'`); got != store.ErasedName+", Saison 3" {
		t.Fatalf("roster entry = %q", got)
	}
	if got := sqlString(t, s, `SELECT target || ' ' || (detail IS NOT NULL) FROM audit_log WHERE player_id = 2 AND action = 'player.update'`); got != "Kim B 1" {
		t.Fatalf("Lou's entry = %q", got)
	}
	if e := lastAudit(t, a, c); e.Action != "player.erase" {
		t.Fatalf("audit = %s", e.Action)
	}
	wantStatus(t, get(t, a, "/api/player/kim"), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, a, "/api/player/kimmy"), http.StatusNotFound, "not_found")
	// What's erased stays erased.
	wantStatus(t, post(t, a, "/api/admin/players/1", `{"slug":"kim","name":"Kim"}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, postImage(t, a, "/api/admin/players/1/photo", "image/png", pngBytes(t, 8, 8), c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/players/1/erase", `{}`, c...), http.StatusConflict, "conflict")
}

func TestAdminEraseKeepsASharedPhoto(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'lou', 'Lou');
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (1, 1, 1, 1, 2);
		INSERT INTO pairings (match_id, table_no, player_a, player_b) VALUES (1, 1, 1, 2)`)
	photo := pngBytes(t, 8, 8)
	wantStatus(t, postImage(t, a, "/api/admin/players/1/photo", "image/png", photo, c...), http.StatusOK, "")
	wantStatus(t, postImage(t, a, "/api/admin/players/2/photo", "image/png", photo, c...), http.StatusOK, "")
	glob := filepath.Join(dir, "private", "players", "*")

	wantStatus(t, post(t, a, "/api/admin/players/1/erase", `{}`, c...), http.StatusOK, "")
	if files, _ := filepath.Glob(glob); len(files) != 1 {
		t.Fatalf("files = %v, want Lou's photo kept", files)
	}
	wantStatus(t, post(t, a, "/api/admin/players/2/erase", `{}`, c...), http.StatusOK, "")
	if files, _ := filepath.Glob(glob); len(files) != 0 {
		t.Fatalf("photo kept: %v", files)
	}
}

func TestAdminDeletePhotoRemovesTheFileOnceUnused(t *testing.T) {
	a, s, dir, c := teamSeason(t)
	exec(t, s, `INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'lou', 'Lou')`)
	photo := pngBytes(t, 8, 8)
	wantStatus(t, postImage(t, a, "/api/admin/players/1/photo", "image/png", photo, c...), http.StatusOK, "")
	wantStatus(t, postImage(t, a, "/api/admin/players/2/photo", "image/png", photo, c...), http.StatusOK, "")
	glob := filepath.Join(dir, "private", "players", "*")

	wantStatus(t, post(t, a, "/api/admin/players/1/photo/delete", `{}`, c...), http.StatusOK, "")
	if files, _ := filepath.Glob(glob); len(files) != 1 {
		t.Fatalf("files = %v, want Lou's photo kept", files)
	}
	wantStatus(t, post(t, a, "/api/admin/players/2/photo/delete", `{}`, c...), http.StatusOK, "")
	if files, _ := filepath.Glob(glob); len(files) != 0 {
		t.Fatalf("photo kept: %v", files)
	}
}

// sqlString is the first column of the first row, as text ("" for NULL).
func sqlString(t *testing.T, s *store.Store, query string) string {
	t.Helper()
	var v sql.NullString
	err := s.Write(context.Background(), func(tx *sql.Tx) error { return tx.QueryRow(query).Scan(&v) })
	if err != nil {
		t.Fatal(err)
	}
	return v.String
}

func TestAdminCopyRosters(t *testing.T) {
	a, s, _, c := teamSeason(t)
	exec(t, s, `INSERT INTO seasons (id, name, starts_on) VALUES (3, 'Saison 1', '2024-09-01');
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B'), (3, 'c', 'C');
		INSERT INTO season_teams (season_id, team_id, division) VALUES
			(3, 1, 1), (3, 3, 1), (2, 1, 1), (2, 2, 1), (1, 1, 1), (1, 2, 1), (1, 3, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'p1', 'P1'), (2, 'p2', 'P2'), (3, 'p3', 'P3'), (4, 'p4', 'P4'), (5, 'p5', 'P5');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(3, 1, 1, 'player'), (3, 5, 3, 'captain'),
			(2, 1, 1, 'captain'), (2, 2, 1, 'sub'), (2, 3, 2, 'player'),
			(1, 3, 1, 'player'), (1, 2, 1, 'sub')`)

	// One team: Saison 2 is A's latest roster, and P2 is on A's roster already, so only P1 comes.
	rec := post(t, a, "/api/admin/seasons/1/rosters/copy", `{"team":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"copied":1,"skipped":0}`+"\n" {
		t.Fatalf("copy A = %s", got)
	}
	if e := lastAudit(t, a, c); e.Action != "roster.copy" || *e.Target != "A, Saison 3" || string(e.Detail) != `{"from":"Saison 2","players":1}` {
		t.Fatalf("audit = %s %s %s", e.Action, *e.Target, e.Detail)
	}
	if role := sqlString(t, s, `SELECT role FROM rosters WHERE season_id = 1 AND player_id = 1`); role != "captain" {
		t.Fatalf("P1's role = %q", role)
	}

	// Every team: B's P3 is on A's roster already, C reaches back to Saison 1.
	rec = post(t, a, "/api/admin/seasons/1/rosters/copy", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"copied":1,"skipped":1}`+"\n" {
		t.Fatalf("copy all = %s", got)
	}
	if role := sqlString(t, s, `SELECT role FROM rosters WHERE season_id = 1 AND team_id = 3 AND player_id = 5`); role != "captain" {
		t.Fatalf("C's roster: P5 is %q", role)
	}

	// The oldest season has nothing to copy from.
	rec = post(t, a, "/api/admin/seasons/3/rosters/copy", `{}`, c...)
	if got := rec.Body.String(); got != `{"copied":0,"skipped":0}`+"\n" {
		t.Fatalf("copy oldest = %s", got)
	}
	wantStatus(t, post(t, a, "/api/admin/seasons/3/rosters/copy", `{"team":2}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/seasons/3/rosters/copy", `{"team":0}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/seasons/9/rosters/copy", `{}`, c...), http.StatusNotFound, "not_found")
	exec(t, s, `UPDATE seasons SET source_id = 3 WHERE id = 3`)
	wantStatus(t, post(t, a, "/api/admin/seasons/3/rosters/copy", `{}`, c...), http.StatusConflict, "conflict")
}

func TestAdminCopyRostersSkipsWhoLeft(t *testing.T) {
	a, s, _, c := teamSeason(t)
	// A skipped Saison 2; X played for B then, so A's Saison 1 roster doesn't bring X back.
	// A's captain is already set, so Saison 1's captain Y comes as a player.
	exec(t, s, `INSERT INTO seasons (id, name, starts_on) VALUES (3, 'Saison 1', '2024-09-01');
		INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'A'), (2, 'b', 'B');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 1, 1), (2, 2, 1), (1, 1, 1);
		INSERT INTO players (id, slug, name) VALUES (1, 'x', 'X'), (2, 'y', 'Y'), (3, 'z', 'Z');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES
			(3, 1, 1, 'player'), (3, 2, 1, 'captain'), (2, 1, 2, 'player'), (1, 3, 1, 'captain')`)
	rec := post(t, a, "/api/admin/seasons/1/rosters/copy", `{"team":1}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"copied":1,"skipped":1}`+"\n" {
		t.Fatalf("copy = %s", got)
	}
	if role := sqlString(t, s, `SELECT role FROM rosters WHERE season_id = 1 AND player_id = 2`); role != "player" {
		t.Fatalf("Y's role = %q", role)
	}
	if n := sqlString(t, s, `SELECT count(*) FROM rosters WHERE season_id = 1 AND player_id = 1`); n != "0" {
		t.Fatalf("X copied onto A")
	}
}
