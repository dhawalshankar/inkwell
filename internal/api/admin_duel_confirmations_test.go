package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestAdminDuelConfirmations(t *testing.T) {
	f := dachRosterAPI(t)
	const path = "/api/admin/duel-confirmations"
	exec(t, f.s, `INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(10, 4, 41, 'regular', 1, 2, '2027-02-20T18:00:00Z');
		INSERT INTO room_events (match_id, seq, type, team_id, account_id, payload, created_at) VALUES
			(10, 1, 'confirm', 2, `+strconv.FormatInt(f.adminID, 10)+`, '{"team":"b","revision":3}', '2027-02-20T20:00:00Z');
		INSERT INTO duel_admin_confirmations (match_id, event_seq, team_id, revision, account_id, reason, confirmed_at) VALUES
			(10, 1, 2, 3, `+strconv.FormatInt(f.adminID, 10)+`, 'Manager offline', '2027-02-20T20:00:00Z');
		UPDATE accounts SET name = '' WHERE id = `+strconv.FormatInt(f.adminID, 10))

	wantStatus(t, get(t, f.a, path), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, f.a, path, f.manager...), http.StatusForbidden, "forbidden")

	rec := get(t, f.a, path, f.admin...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[duelAdminConfirmationsResponse](t, rec.Body.Bytes())
	if got.Season == nil || got.Season.ID != 4 || len(got.Entries) != 1 {
		t.Fatalf("history = %+v", got)
	}
	e := got.Entries[0]
	if e.MatchID != 10 || e.Team.Slug != "badgers" || e.TeamA.Slug != "crows" || e.Revision != 3 || e.Reason != "Manager offline" ||
		e.MatchdayNo == nil || *e.MatchdayNo != 1 || e.AdminID == nil || *e.AdminID != f.adminID || e.Admin != "" {
		t.Fatalf("entry = %+v", e)
	}
	if strings.Contains(rec.Body.String(), "@") {
		t.Fatalf("history shows an email: %s", rec.Body.String())
	}
}
