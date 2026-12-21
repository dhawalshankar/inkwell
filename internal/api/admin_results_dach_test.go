package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"inkwell/internal/draft"
	"inkwell/internal/store"
)

type dachAdminResultForTest struct {
	HasResult    bool   `json:"hasResult"`
	Published    bool   `json:"published"`
	Format       string `json:"format"`
	DachRevision *int   `json:"dachRevision"`
}

// publishedDuel is duelAPI's match 1 with both lineups in the room and a
// result an admin published as revision 1.
func publishedDuel(t *testing.T) duelFixture {
	t.Helper()
	f := duelAPI(t)
	wantStatus(t, post(t, f.a, "/api/duel/1", duelLineupJSON(0), f.ma...), http.StatusOK, "")
	wantStatus(t, post(t, f.a, "/api/duel/1", duelLineupJSON(10), f.mb...), http.StatusOK, "")
	admin, err := strconv.ParseInt(sqlString(t, f.a.store, "SELECT id FROM accounts WHERE email = 'admin@example.org'"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.store.PublishDachResult(context.Background(), store.DachPublication{
		MatchID: 1, Source: store.DachFromAdmin, Reason: "Raum ausgefallen", By: &admin,
		Tables: []store.DachTable{dachBo3(1, 1, 11, "aa", "a"), dachBo3(2, 2, 12, "aa", "a"),
			dachBo3(3, 3, 13, "bb", "b"), dachBo3(4, 4, 14, "aba", "a")},
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAdminLegacyResultEndpointsRefuseDuels(t *testing.T) {
	f := publishedDuel(t)
	for path, body := range map[string]string{
		"/api/admin/results/1":         `{"tables":[],"complete":false}`,
		"/api/admin/results/1/publish": `{"published":false}`,
		"/api/admin/results/1/live":    `{"live":false}`,
		"/api/admin/results/1/reset":   `{}`,
	} {
		rec := post(t, f.a, path, body, f.admin...)
		wantStatus(t, rec, http.StatusConflict, "dach_result_in_room")
		if !strings.Contains(rec.Body.String(), "Duell-Raum") {
			t.Errorf("%s: %s", path, rec.Body)
		}
	}
	m := decode[dachAdminResultForTest](t, get(t, f.a, "/api/admin/results/1", f.admin...).Body.Bytes())
	if !m.HasResult || !m.Published || m.Format != "dach2027" || m.DachRevision == nil || *m.DachRevision != 1 {
		t.Fatalf("after refused writes: %+v", m)
	}
}

func TestAdminReopenDuelResult(t *testing.T) {
	f := publishedDuel(t)
	srv := httptest.NewServer(f.a)
	t.Cleanup(srv.Close)
	t.Cleanup(f.a.Close)
	const path = "/api/admin/results/1/reopen"

	wantStatus(t, post(t, f.a, path, `{"revision":1,"reason":"Einspruch"}`, f.ma...), http.StatusForbidden, "forbidden")
	for body, field := range map[string]string{
		`{"revision":1,"reason":"  "}`:                                "reason",
		`{"reason":"Einspruch"}`:                                      "revision",
		`{"revision":1,"reason":"` + strings.Repeat("x", 1001) + `"}`: "reason",
	} {
		rec := post(t, f.a, path, body, f.admin...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("%s: %s", body, rec.Body)
		}
	}
	if rec := post(t, f.a, path, `{"revision":2,"reason":"Einspruch"}`, f.admin...); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "nicht mehr der aktuelle") {
		t.Errorf("stale revision: %d %s", rec.Code, rec.Body)
	}

	spectator := duelStream(t, srv, nil)
	first := next(t, spectator)
	rec := post(t, f.a, path, `{"revision":1,"reason":"Einspruch Team B"}`, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if m := decode[dachAdminResultForTest](t, rec.Body.Bytes()); m.HasResult || m.Published {
		t.Fatalf("reopened: %+v", m)
	}
	seen, _ := strconv.Atoi(first.id)
	awaitDuel(t, spectator, "the reopened room", func(v draft.DuelView, data string) bool {
		noneOf(t, "spectator", data, "Einspruch Team B")
		return v.Phase != draft.DuelPhasePublished && v.Seq > int64(seen)
	})

	// Reopening the same revision again changes nothing.
	wantStatus(t, post(t, f.a, path, `{"revision":1,"reason":"Einspruch"}`, f.admin...), http.StatusOK, "")
	if got := sqlString(t, f.a.store, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_reopen'"); got != "1" {
		t.Errorf("reopen audits: %s", got)
	}
}
