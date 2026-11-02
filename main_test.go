package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	web := t.TempDir()
	writeFile(t, filepath.Join(web, "index.html"), "<div id=root></div>")
	writeFile(t, filepath.Join(web, "assets", "app.js"), "console.log(1)")
	return &server{store: store, webDir: web}, store
}

func writeFile(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, srv *server, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func getTable(t *testing.T, srv *server) tableResponse {
	t.Helper()
	rec := get(t, srv, "/api/public/table")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/public/table = %d\n%s", rec.Code, rec.Body)
	}
	var resp tableResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestMigrateIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for range 2 {
		s, err := OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}

func TestMigrateRefusesNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err := OpenStore(path); err == nil {
		s.Close()
		t.Fatal("opened a database with more migrations than this build knows")
	}
}

func TestTableEmpty(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := get(t, srv, "/api/public/table")
	if body := strings.TrimSpace(rec.Body.String()); body != `{"season":null,"divisions":[]}` {
		t.Fatalf("GET /api/public/table = %s", body)
	}
}

func TestTableCountsOnlyFinishedLeagueMatches(t *testing.T) {
	srv, store := newTestServer(t)
	_, err := store.db.Exec(`
		INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 1', 0), (2, 'Saison 2', 1);
		INSERT INTO teams (id, slug, name) VALUES
			(1, 'crows', 'Ink Crows'), (2, 'bears', 'Battle Bears'), (3, 'ducks', 'Playing Ducks');
		INSERT INTO season_teams VALUES (2, 1, 1), (2, 2, 1), (2, 3, 2);
		INSERT INTO matches (id, season_id, matchday, team_a, team_b, published, has_result, is_playoff, score_a, score_b) VALUES
			(1, 2, 1, 1, 2, 1, 1, 0, NULL, NULL),
			(2, 2, 2, 2, 1, 1, 0, 0, NULL, NULL),
			(3, 2, 2, 2, 1, 0, 1, 0, NULL, NULL),
			(4, 2, 3, 2, 1, 1, 1, 1, NULL, NULL),
			(5, 2, 4, 2, 1, 1, 1, 0, 6, 0),
			(6, 2, 5, 1, 3, 1, 1, 0, 6, 0);
		INSERT INTO pairings (match_id, table_no) VALUES (1, 1), (1, 2), (1, 3), (2, 1), (3, 1), (4, 1);
		INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES
			(1, 1, 1, 1, 'a'), (1, 1, 2, 0, 'a'),
			(1, 2, 1, 1, 'a'), (1, 2, 2, 0, 'b'),
			(1, 3, 1, 1, 'b'), (1, 3, 2, 0, 'a'),
			(2, 1, 1, 1, 'a'), (3, 1, 1, 1, 'a'), (4, 1, 1, 1, 'a');
	`)
	if err != nil {
		t.Fatal(err)
	}
	resp := getTable(t, srv)
	if resp.Season == nil || resp.Season.Name != "Saison 2" || len(resp.Divisions) != 2 {
		t.Fatalf("table = %+v", resp)
	}
	// Match 1 (4:2 for crows) and the awarded 6:0 for bears count; unfinished, unpublished,
	// playoff and cross-division matches don't.
	byTeam := map[string]StandingRow{}
	for _, r := range resp.Divisions[0].Rows {
		byTeam[r.Team.Slug] = r
	}
	crows, bears := byTeam["crows"], byTeam["bears"]
	if crows.Played != 2 || crows.Points != 3 || crows.GameWins != 4 || crows.GameLosses != 8 {
		t.Errorf("crows = %+v, want 2 played, 3 points, 4:8", crows)
	}
	if bears.Played != 2 || bears.Points != 3 || bears.GameWins != 8 || bears.GameLosses != 4 {
		t.Errorf("bears = %+v, want 2 played, 3 points, 8:4", bears)
	}
	if ducks := resp.Divisions[1].Rows[0]; ducks.Played != 0 {
		t.Errorf("ducks = %+v, want no matches counted", ducks)
	}
}

func TestRoutes(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, tc := range []struct {
		path, wantBody string
		wantCode       int
	}{
		{"/", "<div id=root>", http.StatusOK},
		{"/tabelle", "<div id=root>", http.StatusOK},
		{"/team/some-team", "<div id=root>", http.StatusOK},
		{"/assets/app.js", "console.log", http.StatusOK},
		{"/assets/old-chunk.js", "404", http.StatusNotFound},
		{"/healthz", "ok", http.StatusOK},
		{"/api/nope", "404", http.StatusNotFound},
	} {
		rec := get(t, srv, tc.path)
		if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Errorf("GET %s = %d %q, want %d containing %q", tc.path, rec.Code, rec.Body, tc.wantCode, tc.wantBody)
		}
	}
}

func TestSPAStaysInWebDir(t *testing.T) {
	srv, _ := newTestServer(t)
	writeFile(t, filepath.Join(filepath.Dir(srv.webDir), "secret.txt"), "secret")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "/../secret.txt"
	rec := httptest.NewRecorder()
	srv.spa(rec, req)
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("served a file outside the web dir: %q", rec.Body)
	}
}
