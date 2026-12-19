package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"inkwell/internal/store"
)

func TestAdminPlayerAccountOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, manager := loggedIn(t, s, "manager@example.org", "manager")
	exec(t, s, `INSERT INTO players (id, slug, name) VALUES (1, 'p', 'P')`)
	c := []string{"Cookie", cookie + "=" + manager}
	wantStatus(t, get(t, a, "/api/admin/players/1/account"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, a, "/api/admin/players/1/account", c...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/players/1/account", `{"email":"manager@example.org","reason":"x"}`, c...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/players/1/account/revoke", `{"accountId":1,"reason":"x"}`, c...), http.StatusForbidden, "forbidden")
}

func TestAdminPlayerAccountVerifyAndRevoke(t *testing.T) {
	a, s, _, c := teamSeason(t)
	mira, _ := loggedIn(t, s, "mira@example.org")
	other, _ := loggedIn(t, s, "other@example.org")
	exec(t, s, `INSERT INTO players (id, slug, name) VALUES (1, 'mira', 'Mira'), (2, 'nox', 'Nox')`)

	rec := get(t, a, "/api/admin/players/1/account", c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[playerAccountResponse](t, rec.Body.Bytes()); got.Account != nil {
		t.Fatalf("unlinked = %+v", got.Account)
	}
	wantStatus(t, get(t, a, "/api/admin/players/9/account", c...), http.StatusNotFound, "not_found")

	wantField(t, post(t, a, "/api/admin/players/1/account", `{"email":"mira@example.org","reason":"  "}`, c...), http.StatusBadRequest, "reason")
	wantField(t, post(t, a, "/api/admin/players/1/account", `{"email":"","reason":"Discord"}`, c...), http.StatusBadRequest, "email")
	wantField(t, post(t, a, "/api/admin/players/1/account", `{"email":"nobody@example.org","reason":"Discord"}`, c...), http.StatusNotFound, "email")

	rec = post(t, a, "/api/admin/players/1/account", `{"email":" Mira@Example.org ","reason":" auf Discord bestätigt "}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[playerAccountResponse](t, rec.Body.Bytes()).Account
	if got == nil || got.AccountID != mira.ID || got.Email != "mira@example.org" || got.Reason != "auf Discord bestätigt" ||
		got.VerifiedBy == nil || *got.VerifiedBy != "Name admin@example.org" {
		t.Fatalf("verified = %+v", got)
	}
	if e := lastAudit(t, a, c); e.Action != "player.account_verify" || *e.Target != "Mira" || !strings.Contains(string(e.Detail), "auf Discord bestätigt") {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	wantStatus(t, post(t, a, "/api/admin/players/1/account", `{"email":"mira@example.org","reason":"again"}`, c...), http.StatusOK, "")

	// Neither refusal says who holds the link.
	rec = post(t, a, "/api/admin/players/1/account", `{"email":"other@example.org","reason":"second account"}`, c...)
	wantField(t, rec, http.StatusConflict, "email")
	if strings.Contains(rec.Body.String(), "mira") {
		t.Fatalf("leaks: %s", rec.Body)
	}
	rec = post(t, a, "/api/admin/players/2/account", `{"email":"mira@example.org","reason":"second player"}`, c...)
	wantField(t, rec, http.StatusConflict, "email")
	if strings.Contains(rec.Body.String(), "Mira") {
		t.Fatalf("leaks: %s", rec.Body)
	}

	wantField(t, post(t, a, "/api/admin/players/1/account/revoke", `{"accountId":`+strconv.FormatInt(mira.ID, 10)+`,"reason":""}`, c...), http.StatusBadRequest, "reason")
	wantStatus(t, post(t, a, "/api/admin/players/1/account/revoke", `{"accountId":`+strconv.FormatInt(other.ID, 10)+`,"reason":"wrong"}`, c...), http.StatusNotFound, "not_found")
	rec = post(t, a, "/api/admin/players/1/account/revoke", `{"accountId":`+strconv.FormatInt(mira.ID, 10)+`,"reason":"Konto verkauft"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[playerAccountResponse](t, rec.Body.Bytes()); got.Account != nil {
		t.Fatalf("revoked = %+v", got.Account)
	}
	if e := lastAudit(t, a, c); e.Action != "player.account_revoke" || !strings.Contains(string(e.Detail), "Konto verkauft") {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}
	wantStatus(t, post(t, a, "/api/admin/players/2/account", `{"email":"mira@example.org","reason":"now free"}`, c...), http.StatusOK, "")

	exec(t, s, `UPDATE accounts SET disabled_at = '2026-01-01' WHERE email = 'other@example.org'`)
	wantField(t, post(t, a, "/api/admin/players/1/account", `{"email":"other@example.org","reason":"x"}`, c...), http.StatusConflict, "email")
}

func TestStakeholderErrorsNameNoOne(t *testing.T) {
	for _, err := range []error{
		store.ErrStakeholderConflict, store.ErrPlayerAccountUnverified, store.ErrDeputyTaken, store.ErrPlayerAccountTaken,
	} {
		var e *Error
		if !errors.As(stakeholderError(err), &e) || e.Status != http.StatusConflict {
			t.Fatalf("%v → %v", err, stakeholderError(err))
		}
	}
	var e *Error
	if !errors.As(dachRosterError(store.ErrDeputyRemoval), &e) || e.Status != http.StatusForbidden || !strings.Contains(e.Message, "Vertretung") {
		t.Fatalf("deputy removal → %v", dachRosterError(store.ErrDeputyRemoval))
	}
	if !errors.As(dachRosterError(store.ErrStakeholderConflict), &e) || e.Status != http.StatusConflict {
		t.Fatalf("join conflict → %v", dachRosterError(store.ErrStakeholderConflict))
	}
}

func wantField(t *testing.T, rec *httptest.ResponseRecorder, status int, field string) {
	t.Helper()
	e := decode[struct{ Error Error }](t, rec.Body.Bytes()).Error
	if rec.Code != status || e.Field != field {
		t.Fatalf("got %d field %q (%s), want %d field %q", rec.Code, e.Field, rec.Body, status, field)
	}
}
