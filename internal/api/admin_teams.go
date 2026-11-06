package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/imagefile"
	"inkwell/internal/store"
)

// The admin's teams page (/admin/teams): every team with its details and logo,
// and which division it plays in the season shown. Logos are served from
// /media/teams/{slug}.

func (a *API) routeAdminTeams(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/teams", admin(a.adminTeams))
	a.mux.Handle("POST /api/admin/teams", admin(a.mutation(a.adminCreateTeam)))
	a.mux.Handle("POST /api/admin/teams/{id}", admin(a.mutation(a.adminUpdateTeam)))
	a.mux.Handle("POST /api/admin/teams/{id}/delete", admin(a.mutation(a.adminDeleteTeam)))
	a.mux.Handle("POST /api/admin/teams/{id}/logo", admin(a.upload(a.adminUploadLogo)))
	a.mux.Handle("POST /api/admin/teams/{id}/logo/delete", admin(a.mutation(a.adminDeleteLogo)))
	a.mux.Handle("POST /api/admin/teams/{id}/seasons/{season}", admin(a.mutation(a.adminSetEntry)))
	a.mux.Handle("POST /api/admin/teams/{id}/seasons/{season}/delete", admin(a.mutation(a.adminRemoveEntry)))
	a.mux.Handle("GET /media/teams/{slug}", handlerFunc(a.teamLogo))
	a.mux.Handle("GET /api/public/logos", a.cached(handlerFunc(a.teamLogos)))
}

// WithDataDir sets where uploaded files go (uploads/ below it); without it,
// uploads are refused and logos aren't served.
func (a *API) WithDataDir(dir string) *API {
	a.dataDir = dir
	return a
}

const (
	maxTeamName  = 60
	maxTeamSlug  = 60
	maxTeamShort = 8
	maxFounded   = 20
	maxDiscord   = 200
	minLogoScale = 0.25
	maxLogoScale = 4
	maxSortOrder = 999
	maxDivision  = 10
	// An upload larger than this isn't a logo.
	maxLogoUpload = 8 << 20
	logoDir       = "uploads/teams"
)

var teamSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type adminTeamJSON struct {
	ID        int64   `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	Short     *string `json:"short"`
	Founded   *string `json:"founded"`
	Discord   *string `json:"discord"`
	LogoScale float64 `json:"logoScale"`
	Active    bool    `json:"active"`
	SortOrder int     `json:"sortOrder"`
	// The logo's file name, which changes with the file; null without a logo.
	Logo     *string `json:"logo"`
	Imported bool    `json:"imported"`
	// Seasons the team plays; one that plays none can be deleted.
	Seasons int `json:"seasons"`
	// The team's place in the season shown; null if it doesn't play it.
	Entry *teamEntryJSON `json:"entry"`
	// In the season shown; an entry without either can be removed, and one
	// without matches can change division.
	Players int `json:"players"`
	Matches int `json:"matches"`
}

type teamEntryJSON struct {
	Division  int  `json:"division"`
	Qualifier bool `json:"qualifier"`
}

func toAdminTeam(t store.TeamAdmin) adminTeamJSON {
	out := adminTeamJSON{
		ID: t.ID, Slug: t.Slug, Name: t.Name, Short: t.Short, Founded: t.Founded, Discord: t.Discord,
		LogoScale: t.LogoScale, Active: t.Active, SortOrder: t.SortOrder, Imported: t.Imported,
		Seasons: t.Seasons, Players: t.Players, Matches: t.Matches,
	}
	if t.LogoPath != nil {
		name := path.Base(*t.LogoPath)
		out.Logo = &name
	}
	if t.Entry != nil {
		out.Entry = &teamEntryJSON{t.Entry.Division, t.Entry.IsQualifier}
	}
	return out
}

type adminTeamsResponse struct {
	// The season shown: ?season=, else the current one, else the newest.
	// Null only while there is no season at all.
	Season  *store.Season   `json:"season"`
	Seasons []store.Season  `json:"seasons"`
	Teams   []adminTeamJSON `json:"teams"`
}

// adminSeason picks the season an admin page shows: ?season=, else the
// current one, else the newest; nil while there is none.
func adminSeason(r *http.Request, seasons []store.Season) (*store.Season, error) {
	if q := r.URL.Query().Get("season"); q != "" {
		id, _ := strconv.ParseInt(q, 10, 64)
		for i := range seasons {
			if seasons[i].ID == id {
				return &seasons[i], nil
			}
		}
		return nil, NotFound("Keine solche Saison.")
	}
	var pick *store.Season
	for i := range seasons {
		if pick == nil || seasons[i].Current {
			pick = &seasons[i]
		}
		if seasons[i].Current {
			break
		}
	}
	return pick, nil
}

func (a *API) adminTeams(w http.ResponseWriter, r *http.Request) error {
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	var seasonID int64
	if season != nil {
		seasonID = season.ID
	}
	list, err := a.store.TeamsAdmin(r.Context(), seasonID)
	if err != nil {
		return err
	}
	resp := adminTeamsResponse{Season: season, Seasons: seasons, Teams: make([]adminTeamJSON, len(list))}
	for i, t := range list {
		resp.Teams[i] = toAdminTeam(t)
	}
	writeJSON(w, resp)
	return nil
}

// teamRequest is the body of a create or update. Name, slug, scale, active and
// sort order are required, so an update can't reset one by leaving it out;
// an empty or missing text clears it.
type teamRequest struct {
	Slug      *string  `json:"slug"`
	Name      *string  `json:"name"`
	Short     *string  `json:"short"`
	Founded   *string  `json:"founded"`
	Discord   *string  `json:"discord"`
	LogoScale *float64 `json:"logoScale"`
	Active    *bool    `json:"active"`
	SortOrder *int     `json:"sortOrder"`
}

func optionalText(p *string) *string {
	if p == nil {
		return nil
	}
	if s := strings.TrimSpace(*p); s != "" {
		return &s
	}
	return nil
}

func tooLong(p *string, n int) bool { return p != nil && utf8.RuneCountInString(*p) > n }

func (req teamRequest) settings() (store.TeamSettings, error) {
	if req.Slug == nil || req.Name == nil || req.LogoScale == nil || req.Active == nil || req.SortOrder == nil {
		return store.TeamSettings{}, BadRequest("Es fehlen Angaben zum Team.")
	}
	t := store.TeamSettings{
		Slug: strings.TrimSpace(*req.Slug), Name: strings.TrimSpace(*req.Name),
		Short: optionalText(req.Short), Founded: optionalText(req.Founded), Discord: optionalText(req.Discord),
		LogoScale: *req.LogoScale, Active: *req.Active, SortOrder: *req.SortOrder,
	}
	switch {
	case t.Name == "":
		return t, BadRequest("Bitte gib dem Team einen Namen.").On("name")
	case tooLong(&t.Name, maxTeamName):
		return t, BadRequest("Der Name ist zu lang (höchstens " + strconv.Itoa(maxTeamName) + " Zeichen).").On("name")
	case len(t.Slug) > maxTeamSlug || !teamSlug.MatchString(t.Slug):
		return t, BadRequest("Die Adresse besteht aus Kleinbuchstaben, Ziffern und einzelnen Bindestrichen (höchstens " + strconv.Itoa(maxTeamSlug) + " Zeichen).").On("slug")
	case tooLong(t.Short, maxTeamShort):
		return t, BadRequest("Das Kürzel hat höchstens " + strconv.Itoa(maxTeamShort) + " Zeichen.").On("short")
	case tooLong(t.Founded, maxFounded):
		return t, BadRequest("Die Angabe zur Gründung hat höchstens " + strconv.Itoa(maxFounded) + " Zeichen.").On("founded")
	case t.Discord != nil && !isHTTPS(*t.Discord, maxDiscord):
		return t, BadRequest("Der Discord-Link muss eine https-Adresse sein (höchstens " + strconv.Itoa(maxDiscord) + " Zeichen).").On("discord")
	case t.LogoScale < minLogoScale || t.LogoScale > maxLogoScale:
		return t, BadRequest("Die Logo-Größe muss zwischen 0,25 und 4 liegen.").On("logoScale")
	case t.SortOrder < -maxSortOrder || t.SortOrder > maxSortOrder:
		return t, BadRequest("Die Reihenfolge muss zwischen -" + strconv.Itoa(maxSortOrder) + " und " + strconv.Itoa(maxSortOrder) + " liegen.").On("sortOrder")
	}
	return t, nil
}

func isHTTPS(s string, n int) bool {
	if len(s) > n {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

func teamError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoTeam):
		return NotFound("Kein solches Team.")
	case errors.Is(err, store.ErrTeamSlugTaken):
		return Conflict("Ein anderes Team hat schon diese Adresse.").On("slug")
	case errors.Is(err, store.ErrTeamNameTaken):
		return Conflict("Ein anderes Team heißt schon so.").On("name")
	case errors.Is(err, store.ErrTeamInUse):
		return Conflict("Das Team spielt in einer Saison mit. Es bleibt.")
	case errors.Is(err, store.ErrNoEntry):
		return NotFound("Das Team spielt in dieser Saison nicht mit.")
	case errors.Is(err, store.ErrEntryInUse):
		return Conflict("Das Team hat in dieser Saison schon Spieler oder Spiele. Es bleibt dabei.")
	case errors.Is(err, store.ErrDivisionInUse):
		return Conflict("Das Team hat in dieser Saison schon Spiele. Seine Division bleibt.")
	}
	return seasonError(err)
}

func pathID(r *http.Request, name, missing string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, NotFound(missing)
	}
	return id, nil
}

func pathTeam(r *http.Request) (int64, error) { return pathID(r, "id", "Kein solches Team.") }

// writeAdminTeam answers with the team as listed for a season (0: none).
func (a *API) writeAdminTeam(w http.ResponseWriter, r *http.Request, id, seasonID int64) error {
	t, err := a.store.TeamAdmin(r.Context(), id, seasonID)
	if err != nil {
		return teamError(err)
	}
	writeJSON(w, toAdminTeam(t))
	return nil
}

func (a *API) adminCreateTeam(w http.ResponseWriter, r *http.Request) error {
	var req teamRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateTeam(r.Context(), t, &accountFrom(r).ID)
	if err != nil {
		return teamError(err)
	}
	return a.writeAdminTeam(w, r, id, 0)
}

func (a *API) adminUpdateTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	var req teamRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateTeam(r.Context(), id, t, &accountFrom(r).ID); err != nil {
		return teamError(err)
	}
	return a.writeAdminTeam(w, r, id, 0)
}

func (a *API) adminDeleteTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	logo, err := a.store.DeleteTeam(r.Context(), id, &accountFrom(r).ID)
	if err != nil {
		return teamError(err)
	}
	a.dropLogo(r.Context(), logo)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) adminSetEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	season, err := pathID(r, "season", "Keine solche Saison.")
	if err != nil {
		return err
	}
	var req struct {
		Division  *int  `json:"division"`
		Qualifier *bool `json:"qualifier"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	switch {
	case req.Division == nil || req.Qualifier == nil:
		return BadRequest("Es fehlen Angaben zur Division.")
	case *req.Division < 1 || *req.Division > maxDivision:
		return BadRequest("Die Division muss zwischen 1 und " + strconv.Itoa(maxDivision) + " liegen.").On("division")
	}
	e := store.TeamEntry{Division: *req.Division, IsQualifier: *req.Qualifier}
	if err := a.store.SetTeamEntry(r.Context(), id, season, e, &accountFrom(r).ID); err != nil {
		return teamError(err)
	}
	return a.writeAdminTeam(w, r, id, season)
}

func (a *API) adminRemoveEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	season, err := pathID(r, "season", "Keine solche Saison.")
	if err != nil {
		return err
	}
	if err := a.store.RemoveTeamEntry(r.Context(), id, season, &accountFrom(r).ID); err != nil {
		return teamError(err)
	}
	return a.writeAdminTeam(w, r, id, season)
}

// upload is mutation for a file sent as the request body: the same same-site
// checks, an image type instead of JSON (a cross-site form can't send one
// without a preflight), and room for an image.
func (a *API) upload(h handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.sameSite(r); err != nil {
			return err
		}
		switch r.Header.Get("Content-Type") {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
		default:
			return &Error{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Erwartet ein Bild (PNG, JPEG, WebP oder GIF)."}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxLogoUpload)
		return h(w, r)
	}
}

func (a *API) adminUploadLogo(w http.ResponseWriter, r *http.Request) error {
	if a.dataDir == "" {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Uploads sind nicht eingerichtet."}
	}
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	if _, err := a.store.TeamAdmin(r.Context(), id, 0); err != nil {
		return teamError(err)
	}
	rel, err := a.saveImage(r, logoDir, fmt.Sprintf("logo upload for team %d", id))
	if err != nil {
		return err
	}
	old, err := a.store.SetTeamLogo(r.Context(), id, &rel, &accountFrom(r).ID)
	if err != nil {
		a.dropLogo(r.Context(), &rel)
		return teamError(err)
	}
	if old != nil && *old != rel {
		a.dropLogo(r.Context(), old)
	}
	return a.writeAdminTeam(w, r, id, 0)
}

func (a *API) adminDeleteLogo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathTeam(r)
	if err != nil {
		return err
	}
	old, err := a.store.SetTeamLogo(r.Context(), id, nil, &accountFrom(r).ID)
	if err != nil {
		return teamError(err)
	}
	a.dropLogo(r.Context(), old)
	return a.writeAdminTeam(w, r, id, 0)
}

// saveImage reads an uploaded image from the body, re-encodes it and stores
// it in dir below the data directory, named by its content. It returns the
// file's path relative to the data directory; what names the upload in logs.
func (a *API) saveImage(r *http.Request, dir, what string) (string, error) {
	data, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return "", &Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "Das Bild ist zu groß (höchstens 8 MB)."}
	}
	if err != nil {
		return "", BadRequest("Das Bild kam nicht vollständig an.")
	}
	out, ext, problem := imagefile.Reencode(data)
	if problem != "" {
		log.Printf("%s: %s", what, problem)
		return "", BadRequest("Das Bild ließ sich nicht lesen. Erlaubt sind PNG, JPEG, WebP und GIF bis 4096 × 4096 Pixel.")
	}
	rel := path.Join(dir, imagefile.Name(out, ext))
	full := filepath.Join(a.dataDir, filepath.FromSlash(rel))
	if _, err := os.Stat(full); errors.Is(err, os.ErrNotExist) {
		if err := writeFileAtomic(full, out); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return rel, nil
}

// storedFile is where a stored image path in dir lives on disk, or "" for a
// path outside dir (the database is trusted, but not that much).
func (a *API) storedFile(dir, rel string) string {
	if a.dataDir == "" || path.Dir(rel) != dir || imagefile.ContentType(path.Ext(rel)) == "" {
		return ""
	}
	return filepath.Join(a.dataDir, filepath.FromSlash(rel))
}

// dropFile removes a stored image no row uses any more. Files are named by
// content, so another team or player may still have the same one.
func (a *API) dropFile(ctx context.Context, dir string, rel *string, inUse func(context.Context, string) (bool, error)) {
	if rel == nil {
		return
	}
	full := a.storedFile(dir, *rel)
	if full == "" {
		return
	}
	used, err := inUse(ctx, *rel)
	if err == nil && !used {
		err = os.Remove(full)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove %s: %v", *rel, err)
	}
}

// serveFile serves a stored image. Its name is a content hash, so it is the ETag.
func serveFile(w http.ResponseWriter, r *http.Request, full, rel, cacheControl string) error {
	f, err := os.Open(full)
	if errors.Is(err, os.ErrNotExist) {
		log.Printf("stored file %s is missing", rel)
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", imagefile.ContentType(path.Ext(rel)))
	h.Set("ETag", `"`+strings.TrimSuffix(path.Base(rel), path.Ext(rel))+`"`)
	h.Set("Cache-Control", cacheControl)
	http.ServeContent(w, r, "", info.ModTime(), f)
	return nil
}

func (a *API) dropLogo(ctx context.Context, rel *string) {
	a.dropFile(ctx, logoDir, rel, a.store.LogoInUse)
}

// teamLogo serves GET /media/teams/{slug}. The file name is a content hash,
// so it is the ETag; pages add it as ?v= to load a new logo at once.
func (a *API) teamLogo(w http.ResponseWriter, r *http.Request) error {
	rel, ok, err := a.store.TeamLogo(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	full := ""
	if ok {
		full = a.storedFile(logoDir, rel)
	}
	if full == "" {
		http.NotFound(w, r)
		return nil
	}
	return serveFile(w, r, full, rel, "public, max-age=300")
}

// teamLogos is GET /api/public/logos: each team with a logo, by slug, and the
// logo's version, which a page adds to /media/teams/{slug} as ?v=. Pages
// look a team's logo up here instead of every answer carrying it.
func (a *API) teamLogos(w http.ResponseWriter, r *http.Request) error {
	logos, err := a.store.TeamLogos(r.Context())
	if err != nil {
		return err
	}
	out := make(map[string]string, len(logos))
	for slug, rel := range logos {
		name := path.Base(rel)
		out[slug] = strings.TrimSuffix(name, path.Ext(name))
	}
	writeJSON(w, map[string]any{"teams": out})
	return nil
}

func writeFileAtomic(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".upload-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
