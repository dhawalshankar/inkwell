package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAdminAnalytics(t *testing.T) {
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.Local)
	a.now = func() time.Time { return now }
	a.views.now = a.now
	err := s.AddPageViews(context.Background(), map[string]map[string]int{
		"2026-11-08": {"/": 3, "/tabelle": 1},
		"2026-11-06": {"/": 1, "/team/crows": 5},
		"2026-10-01": {"/": 100},
	}, 500)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("User-Agent", browserUA)
	a.views.Count(req, "/tabelle")

	resp := decode[analyticsResponse](t, get(t, a, "/api/admin/analytics?days=7", c...).Body.Bytes())
	if resp.Days != 7 || resp.From != "2026-11-02" || resp.To != "2026-11-08" || resp.Total != 11 || len(resp.PerDay) != 7 ||
		fmt.Sprint(resp.PerDay[4], resp.PerDay[6]) != "{2026-11-06 6} {2026-11-08 5}" {
		t.Fatalf("analytics = %+v", resp)
	}
	if len(resp.Top) != 3 || resp.Top[0].Path != "/team/crows" || resp.Top[0].Count != 5 || resp.Top[1].Path != "/" ||
		resp.Top[0].Share < 0.45 || resp.Top[0].Share > 0.46 {
		t.Fatalf("top = %+v", resp.Top)
	}
	if def := decode[analyticsResponse](t, get(t, a, "/api/admin/analytics", c...).Body.Bytes()); def.Days != 30 || def.Total != 11 {
		t.Fatalf("default = %+v", def)
	}
	if year := decode[analyticsResponse](t, get(t, a, "/api/admin/analytics?days=365", c...).Body.Bytes()); year.Total != 111 || len(year.PerDay) != 365 {
		t.Fatalf("year total = %d, %d days", year.Total, len(year.PerDay))
	}
	wantStatus(t, get(t, a, "/api/admin/analytics?days=12", c...), http.StatusBadRequest, "bad_request")
}
