package api

import (
	"net/http"
	"testing"
)

// The February qualifier decides Season 3's relegation and, provisionally,
// counts toward Season 4's ELO.
func TestAdminQualiRatingSeason(t *testing.T) {
	a, s := newTestAPI(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES
			(3, 'Saison 3', '2026-02-15', 1, 'legacy'), (4, 'Saison 4', '2027-02-15', 0, 'dach2027')`,
		`INSERT INTO tournaments (id, season_id, slug, name, rounds_total, status, created_at)
			VALUES (9, 3, 'quali-feb-2027', 'Qualifikation Februar 2027', 3, 'setup', '2027-01-01T00:00:00Z')`,
	} {
		exec(t, a.store, q)
	}
	admin, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	_, managerSession := loggedIn(t, s, "manager@example.org", "manager")
	const path = "/api/admin/quali/9/rating-season"

	before := decode[adminTournamentDetailJSON](t, get(t, a, "/api/admin/quali/9", c...).Body.Bytes())
	if x := before.Tournament; *x.SeasonID != 3 || x.RatingSeasonID != nil || x.Format != "legacy" || before.Rating.Locked || before.Rating.Assignment != nil {
		t.Fatalf("before = %+v, %+v", x, before.Rating)
	}

	assign := `{"ratingSeasonId":4,"reason":"Vorläufig: zählt für die ELO von Saison 4"}`
	wantStatus(t, post(t, a, path, assign, "Cookie", cookie+"="+managerSession), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, path, `{"ratingSeasonId":4,"reason":" "}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, path, `{"ratingSeasonId":3,"reason":"S3"}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, path, `{"ratingSeasonId":99,"reason":"?"}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/quali/404/rating-season", assign, c...), http.StatusNotFound, "not_found")

	rec := post(t, a, path, assign, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminTournamentDetailJSON](t, rec.Body.Bytes())
	x := got.Tournament
	if *x.SeasonID != 3 || x.RatingSeasonID == nil || *x.RatingSeasonID != 4 || *x.RatingSeasonName != "Saison 4" || x.Format != "dach2027" {
		t.Fatalf("assigned = %+v", x)
	}
	if as := got.Rating.Assignment; as == nil || as.Reason != "Vorläufig: zählt für die ELO von Saison 4" || as.By == nil || *as.By != admin.Name {
		t.Fatalf("assignment = %+v", got.Rating.Assignment)
	}
	list := decode[struct {
		Tournaments []adminTournamentJSON `json:"tournaments"`
	}](t, get(t, a, "/api/admin/quali", c...).Body.Bytes())
	if len(list.Tournaments) != 1 || *list.Tournaments[0].RatingSeasonID != 4 {
		t.Fatalf("list = %+v", list)
	}

	exec(t, a.store, "UPDATE tournaments SET status = 'running' WHERE id = 9")
	locked := decode[adminTournamentDetailJSON](t, get(t, a, "/api/admin/quali/9", c...).Body.Bytes())
	if !locked.Rating.Locked {
		t.Fatal("a tournament out of setup isn't locked")
	}
	wantStatus(t, post(t, a, path, `{"ratingSeasonId":null,"reason":"doch nicht"}`, c...), http.StatusConflict, "rating_locked")
}
