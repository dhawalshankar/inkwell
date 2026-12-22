package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

var dachRosterNow = time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)

type dachRosterFixture struct {
	a                     *API
	s                     *store.Store
	manager, rival, admin []string
	managerID, adminID    int64
}

// Saison 4 plays dach2027: crows (1) and badgers (2) in division 1, ducks (3)
// in division 2. Players 1–14 are attested, 20–22 are not; 9 is on the
// badgers' roster.
func dachRosterAPI(t *testing.T) dachRosterFixture {
	t.Helper()
	a, s := newTestAPI(t)
	a.now = func() time.Time { return dachRosterNow }
	exec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES
			(3, 'Saison 3', '2026-02-01', 0, 'legacy'), (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO teams (id, slug, name, country) VALUES (1, 'crows', 'Soot Crows', 'DE'), (2, 'badgers', 'Bramble Badgers', NULL), (3, 'ducks', 'Puddle Ducks', 'CH');
		INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 2);
		INSERT INTO matchdays (id, season_id, no, date_from, date_to) VALUES
			(41, 4, 1, '2027-02-15', '2027-03-07'), (42, 4, 2, '2027-03-08', '2027-04-04');`)
	for id := 1; id <= 22; id++ {
		if id > 14 && id < 20 {
			continue
		}
		exec(t, s, "INSERT INTO players (id, slug, name) VALUES ("+strconv.Itoa(id)+", 'p"+strconv.Itoa(id)+"', 'Person "+strconv.Itoa(id)+"')")
		if id <= 14 {
			exec(t, s, "INSERT INTO player_attestations (player_id, kind, attested_at) VALUES ("+strconv.Itoa(id)+", 'min_age_13', '2027-01-01T00:00:00Z')")
		}
	}
	ctx := context.Background()
	m, managerSession := loggedInAt(t, s, dachRosterNow, "m@example.org", "manager")
	_, rivalSession := loggedInAt(t, s, dachRosterNow, "r@example.org", "manager")
	adm, adminSession := loggedInAt(t, s, dachRosterNow, "admin@example.org", "admin")
	if _, _, err := s.AddManager(ctx, 1, "m@example.org", nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddManager(ctx, 2, "r@example.org", nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.JoinDACHRoster(ctx, store.DACHJoin{SeasonID: 4, TeamID: 2, PlayerID: 9}, nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	return dachRosterFixture{
		a: a, s: s, managerID: m.ID, adminID: adm.ID,
		manager: []string{"Cookie", cookie + "=" + managerSession},
		rival:   []string{"Cookie", cookie + "=" + rivalSession},
		admin:   []string{"Cookie", cookie + "=" + adminSession},
	}
}

// attestedBy is the attesting account, 0 for none recorded, nil when the
// player isn't attested.
func (f dachRosterFixture) attestedBy(t *testing.T, player int64) *int64 {
	t.Helper()
	var by *int64
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var who sql.NullInt64
		err := tx.QueryRow("SELECT attested_by FROM player_attestations WHERE player_id = ?", player).Scan(&who)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		by = &who.Int64
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return by
}

func TestManagerDACHRosterAuthorization(t *testing.T) {
	f := dachRosterAPI(t)
	_, judge := loggedInAt(t, f.s, dachRosterNow, "judge@example.org", "judge")
	const base = "/api/manager/team/crows/dach-roster"

	wantStatus(t, get(t, f.a, base), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, f.a, base, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	for _, req := range []struct{ path, body string }{
		{"/join", `{"player":1}`},
		{"/join", `{"player":20,"attestMinAge":true}`},
		{"/players", `{"name":"Neu","attestMinAge":true}`},
		{"/attest", `{"player":21}`},
		{"/country", `{"country":"AT"}`},
		{"/9/leave", `{}`},
	} {
		wantStatus(t, post(t, f.a, base+req.path, req.body, f.rival...), http.StatusNotFound, "not_found")
	}
	wantStatus(t, get(t, f.a, base+"/candidates?q=person", f.rival...), http.StatusNotFound, "not_found")
	if f.attestedBy(t, 20) != nil || f.attestedBy(t, 21) != nil {
		t.Fatal("another team's manager attested")
	}

	got := decode[dachRosterResponse](t, get(t, f.a, base, f.manager...).Body.Bytes())
	if got.Season.ID != 4 || got.Division != 1 || deref(got.Country) != "DE" || got.Min != 6 || got.Max != 12 || got.MaxAdditions != 2 ||
		got.LastMatchday != 2 || len(got.Active) != 0 || !got.CanEdit || !got.CanSetCountry || got.CanAttest {
		t.Fatalf("manager's roster = %+v", got)
	}
	if got := decode[dachRosterResponse](t, get(t, f.a, base, f.admin...).Body.Bytes()); !got.CanAttest || !got.CanEdit {
		t.Fatalf("admin's roster = %+v", got)
	}
}

func TestManagerDACHRosterAttestation(t *testing.T) {
	f := dachRosterAPI(t)
	const base = "/api/manager/team/crows/dach-roster"

	wantStatus(t, post(t, f.a, base+"/attest", `{"player":20}`, f.manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, f.a, base+"/join", `{"player":20}`, f.manager...), http.StatusConflict, "conflict")
	if f.attestedBy(t, 20) != nil {
		t.Fatal("refused registration attested")
	}
	// The actor is the session's: a body can't name another one or the system.
	rec := post(t, f.a, base+"/join", `{"player":20,"attestMinAge":true,"by":null,"actor":1,"season":3,"team":2}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[dachRosterResponse](t, rec.Body.Bytes())
	if len(got.Active) != 1 || got.Active[0].ID != 20 || got.Active[0].Kind != "initial" || got.Active[0].Effective == nil || *got.Active[0].Effective != 0 {
		t.Fatalf("roster = %+v", got)
	}
	if by := f.attestedBy(t, 20); by == nil || *by != f.managerID {
		t.Fatalf("attested by %v, want %d", by, f.managerID)
	}

	// Registering a player listed elsewhere fails, and so takes no attestation.
	exec(t, f.s, "DELETE FROM player_attestations WHERE player_id = 9")
	wantStatus(t, post(t, f.a, base+"/join", `{"player":9,"attestMinAge":true}`, f.manager...), http.StatusConflict, "conflict")
	if f.attestedBy(t, 9) != nil {
		t.Fatal("cross-team attestation kept")
	}

	wantStatus(t, post(t, f.a, base+"/attest", `{"player":21}`, f.admin...), http.StatusOK, "")
	if by := f.attestedBy(t, 21); by == nil || *by != f.adminID {
		t.Fatalf("admin attestation by %v", by)
	}

	wantStatus(t, post(t, f.a, base+"/players", `{"name":"Ohne","attestMinAge":false}`, f.manager...), http.StatusConflict, "conflict")
	rec = post(t, f.a, base+"/players", `{"name":"Neu Ling","discord":"neu","attestMinAge":true}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[dachRosterResponse](t, rec.Body.Bytes()); len(got.Active) != 2 {
		t.Fatalf("after new player: %+v", got.Active)
	}
	wantStatus(t, post(t, f.a, base+"/players", `{"name":""}`, f.manager...), http.StatusBadRequest, "bad_request")
}

func TestManagerDACHRosterEdits(t *testing.T) {
	f := dachRosterAPI(t)
	const base = "/api/manager/team/crows/dach-roster"

	for p := 1; p <= 8; p++ {
		wantStatus(t, post(t, f.a, base+"/join", `{"player":`+strconv.Itoa(p)+`}`, f.manager...), http.StatusOK, "")
	}
	cands := decode[[]dachCandidateJSON](t, get(t, f.a, base+"/candidates?q=person", f.manager...).Body.Bytes())
	var slugs []string
	for _, c := range cands {
		slugs = append(slugs, c.Slug)
		if c.Attested != (c.ID <= 14) {
			t.Fatalf("candidate %+v", c)
		}
	}
	if got := strings.Join(slugs, ","); got != "p10,p11,p12,p13,p14,p20,p21,p22" {
		t.Fatalf("candidates = %v", slugs)
	}

	rec := post(t, f.a, base+"/3/leave", `{}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[dachRosterResponse](t, rec.Body.Bytes())
	if len(got.Active) != 7 || len(got.Former) != 1 || got.Former[0].ID != 3 || got.Former[0].LeftAt == nil {
		t.Fatalf("after leave: %+v", got)
	}
	wantStatus(t, post(t, f.a, base+"/3/leave", `{}`, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, base+"/9/leave", `{}`, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, base+"/join", `{"player":9}`, f.manager...), http.StatusConflict, "conflict")

	wantStatus(t, post(t, f.a, base+"/country", `{"country":"FR"}`, f.manager...), http.StatusBadRequest, "bad_request")
	if got := decode[dachRosterResponse](t, post(t, f.a, base+"/country", `{"country":"AT"}`, f.manager...).Body.Bytes()); deref(got.Country) != "AT" {
		t.Fatalf("country = %v", got.Country)
	}
}

func TestManagerDACHRosterKeepsLegacyApart(t *testing.T) {
	f := dachRosterAPI(t)

	legacy := decode[managerRosterResponse](t, get(t, f.a, "/api/manager/team/crows/roster", f.manager...).Body.Bytes())
	if legacy.Format != "dach2027" {
		t.Fatalf("legacy roster format = %q", legacy.Format)
	}
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/roster/add", `{"player":1,"role":"player"}`, f.manager...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/roster/players", `{"name":"Neu","role":"player"}`, f.manager...), http.StatusConflict, "conflict")

	exec(t, f.s, "UPDATE seasons SET is_current = 0; UPDATE seasons SET is_current = 1 WHERE id = 3")
	exec(t, f.s, "INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 1, 1)")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/dach-roster", f.manager...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/dach-roster/join", `{"player":1}`, f.manager...), http.StatusConflict, "conflict")
	if got := decode[managerRosterResponse](t, get(t, f.a, "/api/manager/team/crows/roster", f.manager...).Body.Bytes()); got.Format != "legacy" {
		t.Fatalf("legacy season format = %q", got.Format)
	}
}

func TestManagerDACHPhotoConsent(t *testing.T) {
	f := dachRosterAPI(t)
	exec(t, f.s, "UPDATE players SET image_path = 'private/players/p9.png' WHERE id = 9")
	const consent = `{"consent":true,"over16":true}`
	const path = "/api/manager/team/badgers/dach-roster/9/photo-consent"
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/dach-roster/9/photo-consent", consent, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, path, consent, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, path, `{"consent":true}`, f.rival...), http.StatusBadRequest, "bad_request")
	if got := sqlString(t, f.s, "SELECT count(*) FROM player_photo_consents"); got != "0" {
		t.Fatalf("consents = %s", got)
	}
	wantStatus(t, post(t, f.a, "/api/manager/team/badgers/roster/9/photo-consent", consent, f.rival...), http.StatusNotFound, "not_found")
	rec := post(t, f.a, path, consent, f.rival...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[dachRosterResponse](t, rec.Body.Bytes())
	if len(got.Active) != 1 || !got.Active[0].PhotoConsent || got.Active[0].PhotoURL == nil {
		t.Fatalf("active = %+v", got.Active)
	}
	if !strings.Contains(get(t, f.a, "/api/player/p9").Body.String(), "/media/players/p9?v=p9") {
		t.Fatal("photo not public after the consent")
	}
	wantStatus(t, post(t, f.a, path, `{"consent":false}`, f.rival...), http.StatusOK, "")
	if strings.Contains(get(t, f.a, "/api/player/p9").Body.String(), "/media/players/p9") {
		t.Fatal("photo public after the withdrawal")
	}
}

func TestManagerDACHPhoto(t *testing.T) {
	f := dachRosterAPI(t)
	f.a.WithDataDir(t.TempDir())
	const path = "/api/manager/team/badgers/dach-roster/9/photo"
	img := pngBytes(t, 8, 8)
	photo := func() string {
		return sqlString(t, f.s, "SELECT coalesce(image_path, '') FROM players WHERE id = 9")
	}
	wantStatus(t, postImage(t, f.a, "/api/manager/team/crows/dach-roster/9/photo", "image/png", img, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, postImage(t, f.a, path, "image/png", img, f.manager...), http.StatusNotFound, "not_found")
	if photo() != "" {
		t.Fatal("another team's manager set the photo")
	}
	rec := postImage(t, f.a, path, "image/png", img, f.rival...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[dachRosterResponse](t, rec.Body.Bytes()); got.Active[0].PhotoURL == nil || got.Active[0].PhotoConsent {
		t.Fatalf("active = %+v", got.Active)
	}
	wantStatus(t, get(t, f.a, "/media/players/p9"), http.StatusNotFound, "")
	wantStatus(t, get(t, f.a, "/media/players/p9", f.rival...), http.StatusOK, "")
	wantStatus(t, post(t, f.a, path+"/delete", `{}`, f.manager...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, path+"/delete", `{}`, f.rival...), http.StatusOK, "")
	if photo() != "" {
		t.Fatal("the photo is still there")
	}

	if err := f.s.LeaveDACHRoster(context.Background(), 4, 2, 9, nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, postImage(t, f.a, path, "image/png", img, f.rival...), http.StatusNotFound, "not_found")
}
