package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

// loggedIn creates an active account with roles and returns it with a session.
func loggedIn(t *testing.T, s *store.Store, email string, roles ...string) (*store.Account, string) {
	t.Helper()
	return loggedInAt(t, s, time.Now(), email, roles...)
}

// loggedInAt is loggedIn at the fixture's time: a login clears the sessions
// expired by then, so on a fixed-date fixture a login at the real time would
// end the fixture's own sessions once that date is two weeks past.
func loggedInAt(t *testing.T, s *store.Store, now time.Time, email string, roles ...string) (*store.Account, string) {
	t.Helper()
	ctx := context.Background()
	invite, err := s.Invite(ctx, email, roles, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	acc, session, err := s.UseToken(ctx, store.TokenInvite, invite, "Name "+email, "hash", now)
	if err != nil {
		t.Fatal(err)
	}
	return acc, session
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%v\n%s", err, body)
	}
	return v
}

func TestAdminOnly(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	for _, path := range []string{"/api/admin/accounts", "/api/admin/audit", "/api/admin/overview"} {
		wantStatus(t, get(t, a, path), http.StatusUnauthorized, "unauthorized")
		rec := get(t, a, path, "Cookie", cookie+"="+judge)
		wantStatus(t, rec, http.StatusForbidden, "forbidden")
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: Cache-Control = %q", path, rec.Header().Get("Cache-Control"))
		}
	}
	wantStatus(t, post(t, a, "/api/admin/accounts/invite", `{"email":"x@example.org"}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func TestAdminInviteAndList(t *testing.T) {
	a, s := newTestAPI(t)
	mails := &fakeMail{sent: make(chan sentMail, 4)}
	a.WithMail(mails)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}

	rec := post(t, a, "/api/admin/accounts/invite", `{"email":" Neu@Example.org ","roles":["manager","judge"]}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	resp := decode[adminLinkResponse](t, rec.Body.Bytes())
	if resp.Account.Email != "neu@example.org" || resp.Account.State != stateInvited || !resp.Mailed ||
		!strings.HasPrefix(resp.Link, "https://liga.example/account-signup#") {
		t.Fatalf("invite = %+v", resp)
	}
	m := <-mails.sent
	if m.to != "neu@example.org" || m.subject != InviteMailSubject || !strings.Contains(m.body, resp.Link) ||
		!strings.Contains(m.body, "Name admin@example.org hat dich") {
		t.Fatalf("mail = %+v", m)
	}
	token := strings.TrimPrefix(resp.Link, "https://liga.example/account-signup#")
	wantStatus(t, post(t, a, "/api/auth/link", `{"kind":"invite","token":"`+token+`"}`), http.StatusOK, "")

	wantStatus(t, post(t, a, "/api/admin/accounts/invite", `{"email":"kein-at"}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/accounts/invite", `{"email":"x@example.org","roles":["root"]}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/accounts/invite", `{"email":"admin@example.org"}`, c...), http.StatusConflict, "conflict")

	list := decode[adminAccountsResponse](t, get(t, a, "/api/admin/accounts", c...).Body.Bytes())
	if len(list.Accounts) != 2 || list.Accounts[0].Email != "admin@example.org" || list.Accounts[0].State != stateActive ||
		list.Accounts[1].State != stateInvited || fmt.Sprint(list.Accounts[1].Roles) != "[judge manager]" || !list.Mail || len(list.Roles) != 4 {
		t.Fatalf("accounts = %+v", list)
	}
}

func TestAdminInviteWithoutMail(t *testing.T) {
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	rec := post(t, a, "/api/admin/accounts/invite", `{"email":"neu@example.org"}`, "Cookie", cookie+"="+session)
	wantStatus(t, rec, http.StatusOK, "")
	if resp := decode[adminLinkResponse](t, rec.Body.Bytes()); resp.Mailed || resp.Link == "" {
		t.Fatalf("invite without mail = %+v", resp)
	}
}

func TestAdminRolesAndDisable(t *testing.T) {
	a, s := newTestAPI(t)
	admin, session := loggedIn(t, s, "admin@example.org", "admin")
	other, otherSession := loggedIn(t, s, "m@example.org", "manager")
	c := []string{"Cookie", cookie + "=" + session}
	path := func(id int64, what string) string { return fmt.Sprintf("/api/admin/accounts/%d/%s", id, what) }

	rec := post(t, a, path(other.ID, "roles"), `{"roles":["streamer","judge"]}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if acc := decode[adminAccountJSON](t, rec.Body.Bytes()); fmt.Sprint(acc.Roles) != "[judge streamer]" {
		t.Fatalf("roles = %v", acc.Roles)
	}
	wantStatus(t, post(t, a, path(other.ID, "roles"), `{"roles":["root"]}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, path(other.ID, "roles"), `{}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, path(999, "roles"), `{"roles":[]}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/accounts/abc/roles", `{"roles":[]}`, c...), http.StatusNotFound, "not_found")

	// An admin can't lock themselves out.
	wantStatus(t, post(t, a, path(admin.ID, "roles"), `{"roles":["judge"]}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, path(admin.ID, "disabled"), `{"disabled":true}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, path(admin.ID, "roles"), `{"roles":["admin","judge"]}`, c...), http.StatusOK, "")

	rec = post(t, a, path(other.ID, "disabled"), `{"disabled":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if acc := decode[adminAccountJSON](t, rec.Body.Bytes()); acc.State != stateDisabled {
		t.Fatalf("state = %s", acc.State)
	}
	if me(t, a, otherSession) != nil {
		t.Fatal("disabled account's session survived")
	}
	wantStatus(t, post(t, a, path(other.ID, "reset"), `{}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, path(other.ID, "disabled"), `{"disabled":false}`, c...)
	if acc := decode[adminAccountJSON](t, rec.Body.Bytes()); acc.State != stateActive {
		t.Fatalf("state after enable = %s", acc.State)
	}
}

func TestAdminReset(t *testing.T) {
	a, s := newTestAPI(t)
	mails := &fakeMail{sent: make(chan sentMail, 4)}
	a.WithMail(mails)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	other, _ := loggedIn(t, s, "m@example.org", "manager")
	c := []string{"Cookie", cookie + "=" + session}

	rec := post(t, a, fmt.Sprintf("/api/admin/accounts/%d/reset", other.ID), `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	resp := decode[adminLinkResponse](t, rec.Body.Bytes())
	if !strings.HasPrefix(resp.Link, "https://liga.example/passwort-reset#") || !resp.Mailed {
		t.Fatalf("reset = %+v", resp)
	}
	if m := <-mails.sent; m.subject != ResetMailSubject || !strings.Contains(m.body, resp.Link) {
		t.Fatalf("mail = %+v", m)
	}

	// A pending account gets a fresh invite, which replaces the old link.
	old, _ := s.Invite(context.Background(), "neu@example.org", nil, nil, time.Now())
	pending, _ := s.AccountByEmail(context.Background(), "neu@example.org")
	rec = post(t, a, fmt.Sprintf("/api/admin/accounts/%d/reset", pending.ID), `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if resp := decode[adminLinkResponse](t, rec.Body.Bytes()); !strings.HasPrefix(resp.Link, "https://liga.example/account-signup#") {
		t.Fatalf("re-invite = %+v", resp)
	}
	<-mails.sent
	wantStatus(t, post(t, a, "/api/auth/link", `{"kind":"invite","token":"`+old+`"}`), http.StatusGone, "link_invalid")
}

func TestAdminAudit(t *testing.T) {
	a, s := newTestAPI(t)
	admin, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	for i := range auditPage + 5 {
		if err := s.Audit(context.Background(), &admin.ID, "test.event", fmt.Sprint(i), map[string]any{"i": i}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Audit(context.Background(), nil, "test.cli", "", nil); err != nil {
		t.Fatal(err)
	}

	page := decode[auditResponse](t, get(t, a, "/api/admin/audit", c...).Body.Bytes())
	if len(page.Entries) != auditPage || page.Next == nil {
		t.Fatalf("first page: %d entries, next %v", len(page.Entries), page.Next)
	}
	first := page.Entries[0]
	if first.Action != "test.cli" || first.Actor != nil || first.Target != nil || string(first.Detail) != "null" {
		t.Fatalf("newest entry = %+v", first)
	}
	if e := page.Entries[1]; e.Actor == nil || e.Actor.Email != "admin@example.org" || string(e.Detail) != `{"i":104}` {
		t.Fatalf("second entry = %+v", e)
	}

	rest := decode[auditResponse](t, get(t, a, fmt.Sprintf("/api/admin/audit?before=%d", *page.Next), c...).Body.Bytes())
	// 108 in all: the admin's invite (by the command line) and signup, 105 events and the CLI entry.
	if len(rest.Entries) != 8 || rest.Next != nil || rest.Entries[len(rest.Entries)-1].Action != "account.invite" {
		t.Fatalf("second page = %+v", rest)
	}
	wantStatus(t, get(t, a, "/api/admin/audit?before=x", c...), http.StatusBadRequest, "bad_request")

	if _, err := s.Login(context.Background(), admin.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if all := decode[auditResponse](t, get(t, a, "/api/admin/audit", c...).Body.Bytes()); all.Entries[0].Action != "account.login" {
		t.Fatalf("newest = %s", all.Entries[0].Action)
	}
	if quiet := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes()); quiet.Entries[0].Action != "test.cli" {
		t.Fatalf("newest without logins = %s", quiet.Entries[0].Action)
	}
}
