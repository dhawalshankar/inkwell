package api

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"inkwell/internal/cards"
	"inkwell/internal/demo"
	"inkwell/internal/jobs"
)

func TestDemo(t *testing.T) {
	a, s := newTestAPI(t)
	if rec := get(t, a, "/api/public/demo"); rec.Code != http.StatusNotFound {
		t.Errorf("without SEED=season-4: %d", rec.Code)
	}
	k := &demo.Keeper{Store: s, Files: demo.Files{League: os.DirFS("../../testdata/demo"), Cards: cards.DirSource("../../testdata/lorcast")},
		Jobs: jobs.NewScheduler(s), Done: a.DemoReset}
	k.Jobs.Add(k.Job())
	a.WithDemo(k)
	if rec := get(t, a, "/api/public/demo"); rec.Code != http.StatusNotFound {
		t.Errorf("a database that is no demo: %d", rec.Code)
	}
	if err := demo.Reset(t.Context(), s, k.Files, "preseason", time.Now()); err != nil {
		t.Fatal(err)
	}

	status := func() demoResponse {
		t.Helper()
		rec := get(t, a, "/api/public/demo")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return decode[demoResponse](t, rec.Body.Bytes())
	}
	before := status()
	if before.Scenario != "preseason" || before.Resetting || len(before.Scenarios) != 3 || len(before.Groups) != 4 {
		t.Errorf("status = %+v", before)
	}
	if site := siteOf(t, a); !site.Areas["demo"] || len(site.DemoLogins) < 10 || site.DemoLogins[1].Group != "Gruppe 1" {
		t.Errorf("site = %+v", site)
	}

	logIn := func(email, password string) string {
		t.Helper()
		rec := post(t, a, "/api/auth/login", `{"email":"`+email+`","password":"`+password+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body)
		}
		c := rec.Result().Cookies()[0]
		return c.Name + "=" + c.Value
	}
	manager := logIn("gruppe1.manager-a@example.org", "inkwell-demo-tester")
	admin := logIn("admin@example.org", "inkwell-demo-admin")
	reset := func(cookie, scenario string) (int, string) {
		t.Helper()
		rec := post(t, a, "/api/admin/demo/reset", `{"scenario":"`+scenario+`"}`, "Cookie", cookie)
		return rec.Code, rec.Body.String()
	}
	if code, body := reset(manager, "preseason"); code != http.StatusForbidden {
		t.Errorf("a manager's reset: %d %s", code, body)
	}
	if code, body := reset(admin, "sommer"); code != http.StatusBadRequest {
		t.Errorf("an unknown scenario: %d %s", code, body)
	}
	stream, err := a.hub.subscribe(1, "192.0.2.9")
	if err != nil {
		t.Fatal(err)
	}
	defer a.hub.unsubscribe(1, stream)
	exec(t, s, "UPDATE teams SET name = 'Umbenannt'")
	if code, body := reset(admin, "preseason"); code != http.StatusOK || !strings.Contains(body, `"resetting":true`) {
		t.Fatalf("reset: %d %s", code, body)
	}
	if code, body := reset(admin, "finals"); code != http.StatusConflict {
		t.Errorf("a second reset meanwhile: %d %s", code, body)
	}
	k.Jobs.Wait()
	select {
	case <-stream.gone:
	default:
		t.Error("a room's stream goes on after the reset")
	}
	if after := status(); after.Scenario != "preseason" || after.Resetting {
		t.Errorf("status after the reset = %+v", after)
	}
	if body := get(t, a, "/api/teams").Body.String(); strings.Contains(body, "Umbenannt") {
		t.Error("the reset kept a changed team")
	}
	// Whoever was logged in still is.
	if rec := get(t, a, "/api/auth/me", "Cookie", manager); !strings.Contains(rec.Body.String(), "Gruppe 1 · Manager A") {
		t.Errorf("me = %s", rec.Body)
	}
}
