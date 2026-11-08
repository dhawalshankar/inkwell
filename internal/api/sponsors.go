package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

// The league's sponsors: /sponsoren lists the active ones, /sponsoren/:slug
// shows one. Logos are public at /media/sponsors/{slug}.

func (a *API) routeSponsors() {
	a.mux.Handle("GET /api/public/sponsors", a.cached(handlerFunc(a.publicSponsors)))
	a.mux.Handle("GET /api/public/sponsors/{slug}", a.cached(handlerFunc(a.publicSponsor)))
	a.mux.Handle("GET /media/sponsors/{slug}", handlerFunc(a.sponsorLogo))
}

func (a *API) routeAdminSponsors(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/sponsors", admin(a.adminSponsors))
	a.mux.Handle("POST /api/admin/sponsors", admin(a.mutationUpTo(sponsorBodyLimit, a.adminCreateSponsor)))
	a.mux.Handle("POST /api/admin/sponsors/order", admin(a.mutation(a.adminOrderSponsors)))
	a.mux.Handle("POST /api/admin/sponsors/{id}", admin(a.mutationUpTo(sponsorBodyLimit, a.adminUpdateSponsor)))
	a.mux.Handle("POST /api/admin/sponsors/{id}/delete", admin(a.mutation(a.adminDeleteSponsor)))
	a.mux.Handle("POST /api/admin/sponsors/{id}/logo", admin(a.upload(a.adminUploadSponsorLogo)))
	a.mux.Handle("POST /api/admin/sponsors/{id}/logo/delete", admin(a.mutation(a.adminDeleteSponsorLogo)))
}

const (
	sponsorLogoDir        = "uploads/sponsors"
	maxSponsorName        = 100
	maxSponsorTagline     = 200
	maxSponsorDescription = 20000
	maxSponsorURL         = 300
	sponsorBodyLimit      = utf8.UTFMax*maxSponsorDescription + 4<<10
)

type sponsorJSON struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Tier        string  `json:"tier"`
	Tagline     *string `json:"tagline"`
	Description string  `json:"description"`
	URL         *string `json:"url"`
	LogoURL     *string `json:"logoUrl"`
}

func sponsorLogoURL(slug string, rel *string) *string {
	if rel == nil {
		return nil
	}
	u := "/media/sponsors/" + url.PathEscape(slug) + "?v=" + url.QueryEscape(logoVersion(*rel))
	return &u
}

func toSponsor(sp store.Sponsor) sponsorJSON {
	return sponsorJSON{sp.Slug, sp.Name, sp.Tier, sp.Tagline, sp.Description, sp.URL, sponsorLogoURL(sp.Slug, sp.LogoPath)}
}

func (a *API) publicSponsors(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.ActiveSponsors(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Sponsors []sponsorJSON `json:"sponsors"`
	}{make([]sponsorJSON, len(list))}
	for i, sp := range list {
		out.Sponsors[i] = toSponsor(sp)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) publicSponsor(w http.ResponseWriter, r *http.Request) error {
	sp, err := a.store.ActiveSponsor(r.Context(), r.PathValue("slug"))
	if errors.Is(err, store.ErrNoSponsor) {
		return NotFound("Diesen Sponsor gibt es hier nicht.")
	}
	if err != nil {
		return err
	}
	writeJSON(w, toSponsor(sp))
	return nil
}

func (a *API) sponsorLogo(w http.ResponseWriter, r *http.Request) error {
	rel, ok, err := a.store.SponsorLogo(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	full := ""
	if ok {
		full = a.storedFile(sponsorLogoDir, rel)
	}
	if full == "" {
		http.NotFound(w, r)
		return nil
	}
	return serveFile(w, r, full, rel, "public, max-age=300")
}

type adminSponsorJSON struct {
	ID int64 `json:"id"`
	sponsorJSON
	Active   bool `json:"active"`
	Position int  `json:"position"`
}

func (a *API) adminSponsors(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.Sponsors(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Sponsors []adminSponsorJSON `json:"sponsors"`
		Tiers    []string           `json:"tiers"`
	}{make([]adminSponsorJSON, len(list)), store.SponsorTiers}
	for i, sp := range list {
		out.Sponsors[i] = adminSponsorJSON{sp.ID, toSponsor(sp), sp.Active, sp.Position}
	}
	writeJSON(w, out)
	return nil
}

type sponsorRequest struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Tier        string  `json:"tier"`
	Tagline     *string `json:"tagline"`
	Description string  `json:"description"`
	URL         *string `json:"url"`
	Active      bool    `json:"active"`
}

func (req sponsorRequest) settings() (store.SponsorSettings, error) {
	sp := store.SponsorSettings{Slug: strings.TrimSpace(req.Slug), Name: strings.Join(strings.Fields(req.Name), " "), Tier: req.Tier,
		Description: strings.TrimSpace(req.Description), URL: optionalText(req.URL), Active: req.Active}
	var err error
	switch {
	case sp.Name == "":
		return sp, BadRequest("Bitte gib den Namen des Sponsors an.").On("name")
	case utf8.RuneCountInString(sp.Name) > maxSponsorName:
		return sp, BadRequest(fmt.Sprintf("Der Name hat höchstens %d Zeichen.", maxSponsorName)).On("name")
	case len(sp.Slug) > maxTeamSlug || !teamSlug.MatchString(sp.Slug):
		return sp, BadRequest("Die Adresse besteht aus Kleinbuchstaben, Ziffern und einzelnen Bindestrichen (höchstens " + strconv.Itoa(maxTeamSlug) + " Zeichen).").On("slug")
	case !slices.Contains(store.SponsorTiers, sp.Tier):
		return sp, BadRequest("Bitte wähl eine Stufe.").On("tier")
	case utf8.RuneCountInString(sp.Description) > maxSponsorDescription:
		return sp, BadRequest(fmt.Sprintf("Die Beschreibung hat höchstens %d Zeichen.", maxSponsorDescription)).On("description")
	case sp.URL != nil && !isHTTPS(*sp.URL, maxSponsorURL):
		return sp, BadRequest("Der Link muss eine https-Adresse sein.").On("url")
	}
	if sp.Tagline, err = trimmedText(req.Tagline, "tagline", "Der Kurztext", maxSponsorTagline); err != nil {
		return sp, err
	}
	return sp, nil
}

func sponsorError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoSponsor):
		return NotFound("Diesen Sponsor gibt es nicht.")
	case errors.Is(err, store.ErrSponsorSlug):
		return Conflict("Ein anderer Sponsor hat schon diese Adresse.").On("slug")
	}
	return err
}

func (a *API) adminCreateSponsor(w http.ResponseWriter, r *http.Request) error {
	var req sponsorRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	sp, err := req.settings()
	if err != nil {
		return err
	}
	if _, err := a.store.CreateSponsor(r.Context(), sp, &accountFrom(r).ID, a.now()); err != nil {
		return sponsorError(err)
	}
	return a.adminSponsors(w, r)
}

func pathSponsor(r *http.Request) (int64, error) {
	return pathID(r, "id", "Diesen Sponsor gibt es nicht.")
}

func (a *API) adminUpdateSponsor(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSponsor(r)
	if err != nil {
		return err
	}
	var req sponsorRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	sp, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateSponsor(r.Context(), id, sp, &accountFrom(r).ID, a.now()); err != nil {
		return sponsorError(err)
	}
	return a.adminSponsors(w, r)
}

func (a *API) adminDeleteSponsor(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSponsor(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteSponsor(r.Context(), id, &accountFrom(r).ID); err != nil {
		return sponsorError(err)
	}
	return a.adminSponsors(w, r)
}

func (a *API) adminOrderSponsors(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.OrderSponsors(r.Context(), req.IDs, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrNoSponsor) {
			return Conflict("Die Reihenfolge passt nicht zur Liste. Lade die Seite neu.")
		}
		return err
	}
	return a.adminSponsors(w, r)
}

func (a *API) adminUploadSponsorLogo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSponsor(r)
	if err != nil {
		return err
	}
	if a.dataDir == "" {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Uploads sind nicht eingerichtet."}
	}
	rel, err := a.saveImage(r, sponsorLogoDir, fmt.Sprintf("logo upload for sponsor %d", id))
	if err != nil {
		return err
	}
	if err := a.store.SetSponsorLogo(r.Context(), id, &rel, &accountFrom(r).ID); err != nil {
		return sponsorError(err)
	}
	return a.adminSponsors(w, r)
}

func (a *API) adminDeleteSponsorLogo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSponsor(r)
	if err != nil {
		return err
	}
	if err := a.store.SetSponsorLogo(r.Context(), id, nil, &accountFrom(r).ID); err != nil {
		return sponsorError(err)
	}
	return a.adminSponsors(w, r)
}
