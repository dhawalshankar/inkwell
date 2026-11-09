package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

const goodContact = `{"topic":"team","name":"  Kim  Mai ","email":" Kim@Example.org ","team":"Soot Crows","message":"Wir möchten nächste Saison mitmachen.\n\nViele Grüße"}`

func TestContactStoresMessage(t *testing.T) {
	a, s := newTestAPI(t)
	ctx := context.Background()
	before, _ := s.DataVersion(ctx)
	wantStatus(t, post(t, a, "/api/public/contact", goodContact), http.StatusOK, "")
	list, err := s.ContactMessages(ctx, store.InboxAll)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("messages = %+v", list)
	}
	m := list[0]
	if m.Topic != "team" || m.Name != "Kim Mai" || m.Email != "kim@example.org" || m.Team != "Soot Crows" ||
		m.Message != "Wir möchten nächste Saison mitmachen.\n\nViele Grüße" {
		t.Fatalf("message = %+v", m)
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("data_version %d → %d", before, after)
	}
}

func TestContactValidation(t *testing.T) {
	a, s := newTestAPI(t)
	long := strings.Repeat("x", 81)
	for _, tc := range []struct {
		body, field string
	}{
		{`{"topic":"spam","name":"Kim","email":"k@example.org","message":"0123456789"}`, "topic"},
		{`{"topic":"team","name":"  ","email":"k@example.org","message":"0123456789"}`, "name"},
		{`{"topic":"team","name":"` + long + `","email":"k@example.org","message":"0123456789"}`, "name"},
		{`{"topic":"team","name":"Kim","email":"kein-at","message":"0123456789"}`, "email"},
		{`{"topic":"team","name":"Kim","email":"k@example.org","team":"` + long + `","message":"0123456789"}`, "team"},
		{`{"topic":"team","name":"Kim","email":"k@example.org","message":"  kurz   "}`, "message"},
		{`{"topic":"team","name":"Kim","email":"k@example.org","message":"` + strings.Repeat("x", 5001) + `"}`, "message"},
	} {
		rec := post(t, a, "/api/public/contact", tc.body)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Errorf("%s: %s, want field %s", tc.body[:40], rec.Body, tc.field)
		}
	}
	wantStatus(t, post(t, a, "/api/public/contact", goodContact, "Sec-Fetch-Site", "cross-site"), http.StatusForbidden, "forbidden")
	if n, _ := s.OpenContactMessages(context.Background()); n != 0 {
		t.Fatalf("stored %d invalid messages", n)
	}
}

func TestContactTakesTheLongestMessage(t *testing.T) {
	a, s := newTestAPI(t)
	longest := strings.Repeat("🃏", maxContactMessage)
	body := `{"topic":"question","name":"Lou","email":"l@example.org","message":"` + longest + `"}`
	wantStatus(t, post(t, a, "/api/public/contact", body), http.StatusOK, "")
	if list, _ := s.ContactMessages(context.Background(), store.InboxAll); len(list) != 1 || list[0].Message != longest {
		t.Fatalf("stored %d messages", len(list))
	}
}

func TestContactTeamOnlyForTeamTopic(t *testing.T) {
	a, s := newTestAPI(t)
	wantStatus(t, post(t, a, "/api/public/contact", `{"topic":"press","name":"Lou","email":"l@example.org","team":"Crows","message":"Eine Frage zur Presse."}`), http.StatusOK, "")
	list, _ := s.ContactMessages(context.Background(), store.InboxAll)
	if len(list) != 1 || list[0].Team != "" {
		t.Fatalf("messages = %+v", list)
	}
}

func TestContactHoneypot(t *testing.T) {
	a, s := newTestAPI(t)
	body := strings.Replace(goodContact, `{`, `{"website":"http://spam.example",`, 1)
	wantStatus(t, post(t, a, "/api/public/contact", body), http.StatusOK, "")
	if n, _ := s.OpenContactMessages(context.Background()); n != 0 {
		t.Fatalf("stored the honeypot's message")
	}
}

func TestContactRateLimit(t *testing.T) {
	a, _ := newTestAPI(t)
	for range contactPerAddr {
		wantStatus(t, post(t, a, "/api/public/contact", goodContact), http.StatusOK, "")
	}
	wantStatus(t, post(t, a, "/api/public/contact", goodContact), http.StatusTooManyRequests, "too_many_requests")
	// Another address still gets through, until the overall limit.
	for i := contactPerAddr; i < contactOverall; i++ {
		wantStatus(t, post(t, a, "/api/public/contact", goodContact, "X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i)), http.StatusOK, "")
	}
	wantStatus(t, post(t, a, "/api/public/contact", goodContact, "X-Forwarded-For", "203.0.113.9"), http.StatusTooManyRequests, "too_many_requests")
}

func TestContactNotifiesAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	mails := &fakeMail{sent: make(chan sentMail, 4)}
	a.WithMail(mails)
	loggedIn(t, s, "admin@example.org", "admin")
	loggedIn(t, s, "judge@example.org", "judge")
	off, _ := loggedIn(t, s, "off@example.org", "admin")
	if err := s.SetDisabled(context.Background(), off.ID, true, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, post(t, a, "/api/public/contact", goodContact), http.StatusOK, "")
	select {
	case m := <-mails.sent:
		if m.to != "admin@example.org" || m.subject != ContactMailSubject ||
			strings.Contains(m.body, "Kim") || strings.Contains(m.body, "Soot Crows") || !strings.Contains(m.body, "Team anmelden") ||
			!strings.Contains(m.body, "https://liga.example/admin/postfach") || strings.Contains(m.body, "mitmachen.") ||
			strings.Contains(m.body, "kim@example.org") {
			t.Fatalf("mail = %+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no mail")
	}
	select {
	case m := <-mails.sent:
		t.Fatalf("second mail to %s", m.to)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAdminInbox(t *testing.T) {
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	wantStatus(t, get(t, a, "/api/admin/inbox", "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")

	wantStatus(t, post(t, a, "/api/public/contact", goodContact), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/public/contact", `{"topic":"question","name":"Lou","email":"l@example.org","message":"Wann ist der nächste Spieltag?"}`), http.StatusOK, "")

	inbox := decode[inboxResponse](t, get(t, a, "/api/admin/inbox", c...).Body.Bytes())
	if inbox.Unread != 2 || len(inbox.Messages) != 2 || inbox.Messages[0].Name != "Lou" || inbox.Messages[0].Team != nil ||
		inbox.Messages[1].Team == nil || *inbox.Messages[1].Team != "Soot Crows" || inbox.Messages[1].HandledAt != nil {
		t.Fatalf("inbox = %+v", inbox)
	}
	lou, kim := inbox.Messages[0].ID, inbox.Messages[1].ID
	path := func(id int64, what string) string { return fmt.Sprintf("/api/admin/inbox/%d/%s", id, what) }

	wantStatus(t, post(t, a, path(kim, "handled"), `{"handled":true}`, c...), http.StatusNoContent, "")
	open := decode[inboxResponse](t, get(t, a, "/api/admin/inbox?status=offen", c...).Body.Bytes())
	if open.Unread != 1 || len(open.Messages) != 1 || open.Messages[0].ID != lou {
		t.Fatalf("open = %+v", open)
	}
	done := decode[inboxResponse](t, get(t, a, "/api/admin/inbox?status=erledigt", c...).Body.Bytes())
	if len(done.Messages) != 1 || done.Messages[0].HandledAt == nil || done.Messages[0].HandledBy == nil || *done.Messages[0].HandledBy != "Name admin@example.org" {
		t.Fatalf("handled = %+v", done)
	}
	all := decode[inboxResponse](t, get(t, a, "/api/admin/inbox?status=alle", c...).Body.Bytes())
	if len(all.Messages) != 2 {
		t.Fatalf("all = %+v", all)
	}
	wantStatus(t, get(t, a, "/api/admin/inbox?status=spam", c...), http.StatusBadRequest, "bad_request")

	wantStatus(t, post(t, a, path(kim, "handled"), `{"handled":false}`, c...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, path(lou, "delete"), `{}`, c...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, path(lou, "delete"), `{}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, path(999, "handled"), `{"handled":true}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/inbox/abc/handled", `{"handled":true}`, c...), http.StatusNotFound, "not_found")
	if left := decode[inboxResponse](t, get(t, a, "/api/admin/inbox", c...).Body.Bytes()); left.Unread != 1 || len(left.Messages) != 1 || left.Messages[0].ID != kim {
		t.Fatalf("left = %+v", left)
	}

	log, err := s.AuditLog(context.Background(), 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range log {
		if e.Detail != nil && strings.Contains(*e.Detail, "Spieltag") {
			t.Fatalf("audit carries the message: %+v", e)
		}
	}
}

func TestValidEmailAndOneLine(t *testing.T) {
	for email, want := range map[string]bool{
		"kim@example.org":                         true,
		"kim.example.org":                         false,
		"kim @example.org":                        false,
		"kim@example.org\r\nBcc: x@example.org":   false,
		strings.Repeat("a", 250) + "@example.org": false,
	} {
		if got := validEmail(email); got != want {
			t.Errorf("validEmail(%q) = %v, want %v", email, got, want)
		}
	}
	if got := oneLine("  Kim \n\t Mai  "); got != "Kim Mai" {
		t.Errorf("oneLine = %q", got)
	}
}
