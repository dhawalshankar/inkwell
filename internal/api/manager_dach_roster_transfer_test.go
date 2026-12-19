package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

func TestManagerDACHTransferNeedsALeagueOfficial(t *testing.T) {
	f := dachRosterAPI(t)
	ctx := context.Background()
	if _, err := f.s.JoinDACHRoster(ctx, store.DACHJoin{SeasonID: 4, TeamID: 3, PlayerID: 12}, nil, dachRosterNow); err != nil {
		t.Fatal(err)
	}
	inSeason := time.Date(2027, 2, 20, 12, 0, 0, 0, time.UTC)
	f.a.now = func() time.Time { return inSeason }
	exec(t, f.s, "UPDATE sessions SET last_seen_at = '2027-02-20T11:00:00Z', expires_at = '2027-04-01T00:00:00Z'")
	if err := f.s.LeaveDACHRoster(ctx, 4, 3, 12, nil, inSeason.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	const join = "/api/manager/team/crows/dach-roster/join"

	rec := post(t, f.a, join, `{"player":12}`, f.manager...)
	wantStatus(t, rec, http.StatusForbidden, "forbidden")
	if !strings.Contains(rec.Body.String(), "Ligaleitung") || !strings.Contains(rec.Body.String(), `"player"`) {
		t.Fatalf("manager's refusal: %s", rec.Body)
	}

	got := decode[dachRosterResponse](t, post(t, f.a, join, `{"player":12}`, f.admin...).Body.Bytes())
	if len(got.Active) != 1 || got.Active[0].ID != 12 || got.Active[0].Kind != "transfer" || got.AdditionsUsed != 1 {
		t.Fatalf("admin's transfer: %+v", got)
	}
}
