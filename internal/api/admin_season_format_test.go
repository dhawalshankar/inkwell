package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"inkwell/internal/cards"
)

func TestAdminSeasonFormat(t *testing.T) {
	a, s := newTestAPI(t)
	if _, err := cards.Sync(context.Background(), s, cards.DirSource("../../testdata/lorcast")); err != nil {
		t.Fatal(err)
	}
	exec(t, s, "INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1)")
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}

	list := decode[adminSeasonsResponse](t, get(t, a, "/api/admin/seasons", c...).Body.Bytes())
	if len(list.Seasons) != 1 || list.Seasons[0].Format.LegalSets != nil || list.Seasons[0].Format.BannedCards == nil ||
		len(list.Sets) != 9 || list.Sets[0].Code != "13" || list.Sets[0].Name == "" || list.Sets[0].ReleasedAt == nil {
		t.Fatalf("seasons %+v", list)
	}
	if body := get(t, a, "/api/admin/seasons", c...).Body.String(); !strings.Contains(body, `"format":{"legalSets":null,"bannedCards":[]}`) {
		t.Errorf("body %s", body)
	}

	for _, cs := range []struct{ body, field string }{
		{`{"legalSets":["9","99"],"bannedCards":[]}`, "legalSets"},
		{`{"legalSets":null,"bannedCards":["Nobody - At All"]}`, "bannedCards"},
		{`{"legalSets":null,"bannedCards":[""]}`, "bannedCards"},
	} {
		rec := post(t, a, "/api/admin/seasons/1/format", cs.body, c...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+cs.field+`"`) {
			t.Errorf("%s: %s", cs.body, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/admin/seasons/7/format", `{"legalSets":null,"bannedCards":[]}`, c...), http.StatusNotFound, "not_found")

	rec := post(t, a, "/api/admin/seasons/1/format", `{"legalSets":["10","9"],"bannedCards":["goofy - ghost hunter"]}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminSeasonJSON](t, rec.Body.Bytes())
	if strings.Join(got.Format.LegalSets, ",") != "9,10" || strings.Join(got.Format.BannedCards, ",") != "Goofy - Ghost Hunter" {
		t.Fatalf("format %+v", got.Format)
	}
	log, err := s.AuditLog(context.Background(), 1, 0)
	if err != nil || len(log) != 1 || log[0].Action != "season.format" || !strings.Contains(*log[0].Detail, `"legalSets":"9, 10"`) {
		t.Fatalf("audit %+v %v", log, err)
	}
}
