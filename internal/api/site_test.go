package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func siteOf(t *testing.T, h http.Handler) siteResponse {
	t.Helper()
	rec := get(t, h, "/api/public/site")
	if rec.Code != http.StatusOK {
		t.Fatalf("site = %d %s", rec.Code, rec.Body)
	}
	var out siteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSiteContentStartsEmpty(t *testing.T) {
	a, _ := newTestAPI(t)
	site := siteOf(t, a)
	if len(site.Pages) != 0 {
		t.Errorf("pages = %v, want none: every page starts without a text", site.Pages)
	}
	for area, shown := range site.Areas {
		if shown {
			t.Errorf("%s shown without content", area)
		}
	}
	if len(site.Areas) != 6 {
		t.Errorf("areas = %v", site.Areas)
	}
}

func TestSiteContentFollowsTheData(t *testing.T) {
	a, s := seeded(t)
	site := siteOf(t, a)
	for _, area := range []string{"sponsors", "contests", "setChamps", "community", "streamerTeam", "qualifier"} {
		if !site.Areas[area] {
			t.Errorf("the demo's %s are hidden", area)
		}
	}
	if !slices.Contains(site.Pages, "ueber-uns") || !slices.Contains(site.Pages, "sponsoren") {
		t.Errorf("pages = %v", site.Pages)
	}

	exec(t, s, `UPDATE sponsors SET active = 0; UPDATE contests SET published = 0;
		UPDATE pages SET body = '  ' WHERE slug = 'ueber-uns'`)
	site = siteOf(t, a)
	if site.Areas["sponsors"] || site.Areas["contests"] {
		t.Errorf("areas = %v, want sponsors and contests hidden", site.Areas)
	}
	if slices.Contains(site.Pages, "ueber-uns") {
		t.Errorf("a page of blanks is listed: %v", site.Pages)
	}
}

func TestDemoLoginsOnlyOnADemoDatabase(t *testing.T) {
	empty, _ := newTestAPI(t)
	empty.WithDemoLogins()
	if body := get(t, empty, "/api/public/site").Body.String(); strings.Contains(body, "demoLogins") {
		t.Errorf("a database without the seed offers logins: %s", body)
	}

	a, s := seeded(t)
	if l := siteOf(t, a).DemoLogins; l != nil {
		t.Errorf("a demo database offers logins without SEED=demo: %+v", l)
	}
	a.WithDemoLogins()
	logins := siteOf(t, a).DemoLogins
	if len(logins) != 7 {
		t.Fatalf("logins = %+v", logins)
	}
	for _, l := range logins {
		rec := post(t, a, "/api/auth/login", fmt.Sprintf(`{"email":%q,"password":%q}`, l.Email, l.Password))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), l.Name) {
			t.Errorf("%s: %d %s", l.Email, rec.Code, rec.Body)
		}
	}

	exec(t, s, "UPDATE accounts SET disabled_at = '2026-12-01T00:00:00Z' WHERE email = 'judge@example.org'")
	if n := len(siteOf(t, a).DemoLogins); n != 6 {
		t.Errorf("%d logins with a disabled account", n)
	}
	exec(t, s, "DELETE FROM meta WHERE key = 'demo_seed'")
	if l := siteOf(t, a).DemoLogins; l != nil {
		t.Errorf("logins without the marker: %+v", l)
	}
}
