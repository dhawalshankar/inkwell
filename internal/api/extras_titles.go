package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

// SponsorTitle and ContestTitle are the head of /sponsoren/{slug} and
// /gewinnspiel/{slug}, for an active sponsor and a published, started contest.

func (a *API) SponsorTitle(r *http.Request, slug string) (title, description string, ok bool, err error) {
	sp, err := a.store.ActiveSponsor(r.Context(), slug)
	if errors.Is(err, store.ErrNoSponsor) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	description = sp.Name + " unterstützt die Lorcana-Teamliga."
	if sp.Tagline != nil && *sp.Tagline != "" {
		description = sp.Name + ": " + *sp.Tagline
	}
	return sp.Name, description, true, nil
}

func (a *API) ContestTitle(r *http.Request, slug string) (title, description string, ok bool, err error) {
	c, err := a.store.PublicContest(r.Context(), slug, a.now())
	if errors.Is(err, store.ErrNoContest) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	description = "Gewinnspiel der Lorcana-Teamliga: " + c.Title + "."
	if text := firstLine(c.Description); text != "" {
		description = text
	}
	return c.Title, description, true, nil
}

// firstLine is a Markdown text's first line without its markup, at most 160
// characters, for a meta description.
func firstLine(md string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(md), "\n")
	line = strings.TrimSpace(strings.TrimLeft(line, "#>*- "))
	line = strings.NewReplacer("**", "", "__", "", "`", "").Replace(line)
	if utf8.RuneCountInString(line) > 160 {
		line = string([]rune(line)[:159]) + "…"
	}
	return line
}
