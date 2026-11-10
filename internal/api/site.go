package api

import "net/http"

// /api/public/site tells the shell which optional areas to link (ours): a
// league starts without sponsors, raffles or a rulebook, and each appears in
// the menus, the footer and the sitemap once it has content. The pages stay
// reachable by their URL either way.

type siteResponse struct {
	Pages []string        `json:"pages"`
	Areas map[string]bool `json:"areas"`
}

// Not ETag-cached: a contest appears when it starts, without a write.
func (a *API) site(w http.ResponseWriter, r *http.Request) error {
	c, err := a.store.SiteContent(r.Context(), a.now())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, siteResponse{Pages: c.Pages, Areas: map[string]bool{
		"sponsors":     c.Sponsors,
		"contests":     c.Contests,
		"setChamps":    c.SetChamps,
		"community":    c.Community,
		"streamerTeam": c.StreamerTeam,
		"qualifier":    c.Qualifier,
	}})
	return nil
}
