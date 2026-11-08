package api

import (
	"errors"
	"net/http"

	"inkwell/internal/store"
)

// POST /api/overlay: what a streamer's OBS overlays (/overlay/*#<secret>)
// show, polled every few seconds. The secret travels in the body, like link
// tokens, so it stays out of access logs.

type overlayTeamJSON struct {
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	LogoURL *string `json:"logoUrl"`
}

type overlayMatchJSON struct {
	ID          int64           `json:"id"`
	Stage       string          `json:"stage"`
	Matchday    *string         `json:"matchday"`
	Division    *int            `json:"division"`
	ScheduledAt *string         `json:"scheduledAt"`
	TeamA       overlayTeamJSON `json:"teamA"`
	TeamB       overlayTeamJSON `json:"teamB"`
}

type overlayJSON struct {
	Streamer struct {
		Name string `json:"name"`
	} `json:"streamer"`
	Match *overlayMatchJSON `json:"match"`
	Lore  []loreJSON        `json:"lore"`
}

var errNoOverlay = NotFound("Diese Overlay-Adresse gilt nicht (mehr).")

func (a *API) overlay(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Secret string `json:"secret"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Secret == "" {
		return errNoOverlay
	}
	st, err := a.store.StreamerByOverlay(r.Context(), req.Secret)
	if errors.Is(err, store.ErrNoStreamer) {
		return errNoOverlay
	}
	if err != nil {
		return err
	}
	out := overlayJSON{Lore: []loreJSON{}}
	out.Streamer.Name = st.Name
	id, err := a.store.ActiveStream(r.Context(), st, a.now())
	if err != nil || id == 0 {
		writeJSON(w, out)
		return err
	}
	m, err := a.store.OverlayMatch(r.Context(), id)
	if err != nil {
		return err
	}
	team := func(t store.OverlayTeam) overlayTeamJSON {
		return overlayTeamJSON{t.Slug, t.Name, teamLogoURL(t.Slug, t.LogoPath)}
	}
	out.Match = &overlayMatchJSON{m.ID, m.Stage, matchdayLabel(m.MatchdayNo), m.Division, m.ScheduledAt, team(m.TeamA), team(m.TeamB)}
	out.Lore = toLore(m.Lore)
	writeJSON(w, out)
	return nil
}
