package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"inkwell/internal/store"
)

func newTestAPI(t *testing.T) (*API, *store.Store) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return New(s, "https://liga.example"), s
}

func exec(t *testing.T, s *store.Store, query string) {
	t.Helper()
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(query)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, h http.Handler, path string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func getJSON[T any](t *testing.T, a *API, path string) T {
	t.Helper()
	rec := get(t, a, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d\n%s", path, rec.Code, rec.Body)
	}
	var resp T
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestTableEmpty(t *testing.T) {
	a, _ := newTestAPI(t)
	resp := getJSON[tableResponse](t, a, "/api/table/1")
	if resp.Season != nil || resp.CurrentSeason != nil || len(resp.Rows) != 0 || len(resp.Seasons) != 0 ||
		resp.Rows == nil || resp.Divisions == nil || resp.Division != "Division 1" {
		t.Fatalf("GET /api/table/1 = %+v", resp)
	}
}

func TestTableCountsOnlyFinishedLeagueMatches(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, `
		INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 1', 0), (2, 'Saison 2', 1);
		INSERT INTO teams (id, slug, name) VALUES
			(1, 'crows', 'Soot Crows'), (2, 'bears', 'Bramble Badgers'), (3, 'ducks', 'Puddle Ducks');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (2, 1, 1), (2, 2, 1), (2, 3, 2);
		INSERT INTO matchdays (id, season_id, no) VALUES (1, 2, 1), (2, 2, 2), (3, 2, 3), (4, 2, 4), (5, 2, 5);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, published, has_result, stage, score_a, score_b) VALUES
			(1, 2, 1, 1, 2, 1, 1, 'regular', NULL, NULL),
			(2, 2, 2, 2, 1, 1, 0, 'regular', NULL, NULL),
			(3, 2, 2, 2, 1, 0, 1, 'regular', NULL, NULL),
			(4, 2, 3, 2, 1, 1, 1, 'semi1', NULL, NULL),
			(5, 2, 4, 2, 1, 1, 1, 'regular', 6, 0),
			(6, 2, 5, 1, 3, 1, 1, 'regular', 6, 0);
		INSERT INTO pairings (match_id, table_no) VALUES (1, 1), (1, 2), (1, 3), (2, 1), (3, 1), (4, 1);
		INSERT INTO games (match_id, table_no, game_no, a_on_play, winner) VALUES
			(1, 1, 1, 1, 'a'), (1, 1, 2, 0, 'a'),
			(1, 2, 1, 1, 'a'), (1, 2, 2, 0, 'b'),
			(1, 3, 1, 1, 'b'), (1, 3, 2, 0, 'a'),
			(2, 1, 1, 1, 'a'), (3, 1, 1, 1, 'a'), (4, 1, 1, 1, 'a');
	`)
	resp := getJSON[tableResponse](t, a, "/api/table/1")
	if resp.Season == nil || *resp.Season != 2 || *resp.CurrentSeason != 2 || fmt.Sprint(resp.Divisions) != "[1 2]" {
		t.Fatalf("table = %+v", resp)
	}
	// Match 1 (4:2 for crows) and the awarded 6:0 for bears count; unfinished, unpublished,
	// playoff and cross-division matches don't.
	byTeam := map[string]tableRow{}
	for _, r := range resp.Rows {
		byTeam[r.Slug] = r
	}
	crows, bears := byTeam["crows"], byTeam["bears"]
	if crows.Played != 2 || crows.Points != 3 || crows.GameWins != 4 || crows.GameLosses != 8 {
		t.Errorf("crows = %+v, want 2 played, 3 points, 4:8", crows)
	}
	if bears.Played != 2 || bears.Points != 3 || bears.GameWins != 8 || bears.GameLosses != 4 {
		t.Errorf("bears = %+v, want 2 played, 3 points, 8:4", bears)
	}
	if ducks := getJSON[tableResponse](t, a, "/api/table/2").Rows[0]; ducks.Played != 0 {
		t.Errorf("ducks = %+v, want no matches counted", ducks)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	a, _ := newTestAPI(t)
	rec := get(t, a, "/api/nope")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("GET /api/nope = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var body struct{ Error Error }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "not_found" {
		t.Fatalf("body = %s (%v)", rec.Body, err)
	}
}

func TestWrongMethodIs405(t *testing.T) {
	a, _ := newTestAPI(t)
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/table/1", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/table/1 = %d, want 405", rec.Code)
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	a, s := newTestAPI(t)
	s.Close()
	rec := get(t, a, "/api/table/1")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GET with closed store = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "closed") || !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Fatalf("body = %s", rec.Body)
	}
	if rec.Header().Get("ETag") != "" {
		t.Fatal("error response carries an ETag")
	}
}

func TestErrorStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  *Error
		want int
	}{
		{BadRequest("x"), 400}, {Unauthorized("x"), 401}, {Forbidden("x"), 403},
		{NotFound("x"), 404}, {Conflict("x"), 409},
	} {
		rec := httptest.NewRecorder()
		handlerFunc(func(http.ResponseWriter, *http.Request) error { return tc.err }).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), `"code":"`+tc.err.Code+`"`) {
			t.Errorf("%s = %d %s, want %d", tc.err.Code, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestETagRevalidation(t *testing.T) {
	a, s := newTestAPI(t)
	first := get(t, a, "/api/table/1")
	etag := first.Header().Get("ETag")
	if etag == "" || first.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("headers = %v", first.Header())
	}

	for _, inm := range []string{etag, strings.TrimPrefix(etag, "W/"), `"other", ` + etag, "*"} {
		if rec := get(t, a, "/api/table/1", "If-None-Match", inm); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag {
			t.Errorf("If-None-Match %s = %d %q, want empty 304", inm, rec.Code, rec.Body)
		}
	}

	exec(t, s, "INSERT INTO seasons (name, is_current) VALUES ('Saison 1', 1)")
	rec := get(t, a, "/api/table/1", "If-None-Match", etag)
	if rec.Code != http.StatusOK || rec.Header().Get("ETag") == etag {
		t.Fatalf("after a write: %d with ETag %s, want 200 with a new ETag", rec.Code, rec.Header().Get("ETag"))
	}
	if !strings.Contains(rec.Body.String(), "Saison 1") {
		t.Fatalf("body = %s", rec.Body)
	}
}
