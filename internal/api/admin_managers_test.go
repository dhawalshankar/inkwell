package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAdminManagers(t *testing.T) {
	a, s, _ := managerLeague(t)
	mails := &fakeMail{sent: make(chan sentMail, 4)}
	a.WithMail(mails)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	c := []string{"Cookie", cookie + "=" + session}
	_, m := loggedIn(t, s, "other@example.org", "manager")
	wantStatus(t, post(t, a, "/api/admin/teams/2/managers", `{"email":"x@example.org"}`, "Cookie", cookie+"="+m), http.StatusForbidden, "forbidden")

	rec := post(t, a, "/api/admin/teams/2/managers", `{"email":"Neu@Example.org"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	added := decode[adminManagerAddResponse](t, rec.Body.Bytes())
	if added.Manager.Email != "neu@example.org" || added.Manager.Active || !added.Mailed ||
		!strings.HasPrefix(added.Link, "https://liga.example/manager-signup#") {
		t.Fatalf("new = %+v", added)
	}
	mail := <-mails.sent
	if mail.to != "neu@example.org" || mail.subject != ManagerInviteMailSubject || !strings.Contains(mail.body, added.Link) ||
		!strings.Contains(mail.body, "Bramble Badgers") {
		t.Fatalf("mail = %+v", mail)
	}
	token := strings.TrimPrefix(added.Link, "https://liga.example/manager-signup#")
	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+token+`","name":"Neu","password":"ein langes passwort"}`), http.StatusOK, "")

	// Pending: a new link.
	rec = post(t, a, "/api/admin/teams/1/managers", `{"email":"pending@example.org"}`, c...)
	<-mails.sent
	pendingLink := decode[adminManagerAddResponse](t, rec.Body.Bytes()).Link
	rec = post(t, a, "/api/admin/teams/2/managers", `{"email":"pending@example.org"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if mail := <-mails.sent; !strings.Contains(mail.body, "Manager von Bramble Badgers und Soot Crows") {
		t.Fatalf("mail names only the new team:\n%s", mail.body)
	}
	if again := decode[adminManagerAddResponse](t, rec.Body.Bytes()); again.Link == "" || again.Link == pendingLink {
		t.Fatalf("pending = %+v", again)
	}

	// Active: linked without a link or mail.
	rec = post(t, a, "/api/admin/teams/2/managers", `{"email":"m@example.org"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if active := decode[adminManagerAddResponse](t, rec.Body.Bytes()); active.Link != "" || active.Mailed || !active.Manager.Active {
		t.Fatalf("active = %+v", active)
	}

	wantStatus(t, post(t, a, "/api/admin/teams/2/managers", `{"email":"m@example.org"}`, c...), http.StatusConflict, "conflict")
	disabled, _ := loggedIn(t, s, "gesperrt@example.org", "judge")
	if err := s.SetDisabled(context.Background(), disabled.ID, true, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, post(t, a, "/api/admin/teams/2/managers", `{"email":"gesperrt@example.org"}`, c...), http.StatusConflict, "conflict")
	rec = post(t, a, "/api/admin/teams/2/managers", `{"email":"kein-at"}`, c...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"email"`) {
		t.Fatalf("no field: %s", rec.Body)
	}
	wantStatus(t, post(t, a, "/api/admin/teams/99/managers", `{"email":"x@example.org"}`, c...), http.StatusNotFound, "not_found")

	list := decode[[]adminManagerJSON](t, get(t, a, "/api/admin/teams/2/managers", c...).Body.Bytes())
	byEmail := map[string]adminManagerJSON{}
	for _, m := range list {
		byEmail[m.Email] = m
	}
	if neu := byEmail["neu@example.org"]; len(list) != 3 || !neu.Active || neu.Name != "Neu" || neu.AddedAt == "" ||
		byEmail["pending@example.org"].Active {
		t.Fatalf("managers = %+v", list)
	}
	teams := decode[adminTeamsResponse](t, get(t, a, "/api/admin/teams", c...).Body.Bytes())
	counts := map[string]int{}
	for _, tm := range teams.Teams {
		counts[tm.Slug] = tm.Managers
	}
	if counts["bears"] != 3 || counts["crows"] != 2 || counts["ducks"] != 0 {
		t.Fatalf("counts = %v", counts)
	}

	del := fmt.Sprintf("/api/admin/teams/2/managers/%d/delete", byEmail["neu@example.org"].AccountID)
	wantStatus(t, post(t, a, del, `{}`, c...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, del, `{}`, c...), http.StatusNotFound, "not_found")
	if e := lastAudit(t, a, c); e.Action != "manager.remove" || *e.Target != "Bramble Badgers" {
		t.Fatalf("audit = %s", e.Action)
	}
}
