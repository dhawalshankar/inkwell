package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestMapTilesMayLoadAsImagesOnly(t *testing.T) {
	h, _ := newTestHandler(t)
	for _, p := range []string{"/community/stores", "/api/public/table"} {
		csp := get(t, h, p).Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "img-src 'self' data: blob: https://tile.openstreetmap.org;") ||
			!strings.Contains(csp, "script-src 'self';") || !strings.Contains(csp, "connect-src 'self';") ||
			strings.Count(csp, "openstreetmap") != 1 {
			t.Errorf("GET %s CSP = %s", p, csp)
		}
	}
}

func TestCommunityPages(t *testing.T) {
	h := seededHandler(t)
	for path, want := range map[string]string{
		"/community":            "<title>Community · Inkwell</title>",
		"/community/termine":    "<title>Community-Termine · Inkwell</title>",
		"/community/statistik":  "<title>Community-Statistik · Inkwell</title>",
		"/community/stores":     "<title>Läden · Inkwell</title>",
		"/community/stores/1":   "<title>Spielwiese am Dom · Inkwell</title>",
		"/community/events/3":   "<title>Set-Meisterschaft Herbst · Inkwell</title>",
		"/community/spieler/4":  "<title>Anton W. · Inkwell</title>",
		"/community/spieler/99": "<title>Inkwell · Lorcana Teamliga</title>",
	} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s = %d, lacks %q", path, rec.Code, want)
		}
	}
	if body := get(t, h, "/community/spieler/01").Body.String(); strings.Contains(body, "canonical") {
		t.Error("a second URL for a player page")
	}
}

func TestSponsorAndContestTitles(t *testing.T) {
	h := seededHandler(t)
	for path, want := range map[string]string{
		"/sponsoren/spielwiese-tintenhafen": "<title>Spielwiese Tintenhafen · Inkwell</title>",
		"/sponsoren/gibt-es-nicht":          "<title>Inkwell · Lorcana Teamliga</title>",
		"/gewinnspiel/winterlos":            `<meta name="description" content="Zum Jahresende verlosen wir zwei Spielmatten im Liga-Design unter allen, die die Frage richtig beantworten." />`,
		"/gewinnspiel/versand":              "<title>",
	} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s = %d, lacks %q", path, rec.Code, want)
		}
	}
	if body := get(t, h, "/gewinnspiel/winterlos").Body.String(); !strings.Contains(body, "<title>Winterlos · Inkwell</title>") {
		t.Errorf("contest title missing:\n%s", body)
	}
}
