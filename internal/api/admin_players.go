package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The admin's players page (/admin/spieler): every player with their details,
// photo, and the team they play for in the season shown. Admins see a photo at
// /api/admin/players/{id}/photo, the public at /media/players/{slug} once the
// player's team agreed.

func (a *API) routeAdminPlayers(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/players", admin(a.adminPlayers))
	a.mux.Handle("POST /api/admin/players", admin(a.mutation(a.adminCreatePlayer)))
	a.mux.Handle("POST /api/admin/players/{id}", admin(a.mutation(a.adminUpdatePlayer)))
	a.mux.Handle("POST /api/admin/players/{id}/delete", admin(a.mutation(a.adminDeletePlayer)))
	a.mux.Handle("POST /api/admin/players/{id}/erase", admin(a.mutation(a.adminErasePlayer)))
	a.mux.Handle("GET /api/admin/players/{id}/photo", admin(a.adminPhoto))
	a.mux.Handle("POST /api/admin/players/{id}/photo", admin(a.upload(a.adminUploadPhoto)))
	a.mux.Handle("POST /api/admin/players/{id}/photo/delete", admin(a.mutation(a.adminDeletePhoto)))
	a.mux.Handle("POST /api/admin/players/{id}/photo-consent", admin(a.mutation(a.adminPhotoConsent)))
	a.mux.Handle("POST /api/admin/players/{id}/seasons/{season}", admin(a.mutation(a.adminSetRoster)))
	a.mux.Handle("POST /api/admin/players/{id}/seasons/{season}/delete", admin(a.mutation(a.adminRemoveRoster)))
	a.mux.Handle("POST /api/admin/seasons/{id}/rosters/copy", admin(a.mutation(a.adminCopyRosters)))
	a.mux.Handle("GET /media/players/{slug}", handlerFunc(a.playerPhoto))
	a.routeAdminPlayerAccounts(admin)
}

const (
	maxPlayerName = 60
	maxPlayerSlug = 60
	maxNickname   = 40
	// Discord names are at most 32 characters; older ones carry a #1234 tag.
	maxPlayerDiscord = 40
	photoDir         = "private/players"
)

var rosterRoles = map[string]bool{"captain": true, "player": true, "sub": true}

type adminPlayerJSON struct {
	ID       int64   `json:"id"`
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Nickname *string `json:"nickname"`
	Discord  *string `json:"discord"`
	// The photo's file name, which changes with the file; null without a photo.
	Photo        *string  `json:"photo"`
	PhotoConsent bool     `json:"photoConsent"`
	Imported     bool     `json:"imported"`
	Aliases      []string `json:"aliases"`
	Erased       bool     `json:"erased"`
	// Rosters in any season, tables played and decks submitted; a player with
	// none can be deleted.
	Seasons int `json:"seasons"`
	Games   int `json:"games"`
	Decks   int `json:"decks"`
	// The player's place in the season shown; null if they aren't on a roster.
	Roster *rosterJSON `json:"roster"`
	// Tables played in the season shown.
	SeasonGames int `json:"seasonGames"`
	// Tables played and decks submitted in the season shown; with any, the
	// player keeps their team there.
	SeasonPlayed int `json:"seasonPlayed"`
}

type rosterJSON struct {
	TeamID int64  `json:"teamId"`
	Team   string `json:"team"`
	Role   string `json:"role"`
}

func toAdminPlayer(p store.PlayerAdmin) adminPlayerJSON {
	out := adminPlayerJSON{
		ID: p.ID, Slug: p.Slug, Name: p.Name, Nickname: p.Nickname, Discord: p.Discord, PhotoConsent: p.PhotoConsent,
		Imported: p.Imported, Aliases: p.Aliases, Erased: p.Erased, Seasons: p.Seasons, Games: p.Games, Decks: p.Decks,
		SeasonGames: p.SeasonGames, SeasonPlayed: p.SeasonPlayed,
	}
	if out.Aliases == nil {
		out.Aliases = []string{}
	}
	if p.ImagePath != nil {
		name := path.Base(*p.ImagePath)
		out.Photo = &name
	}
	if p.Roster != nil {
		out.Roster = &rosterJSON{p.Roster.TeamID, p.Roster.Team, p.Roster.Role}
	}
	return out
}

type rosterTeamJSON struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Division int    `json:"division"`
}

type adminPlayersResponse struct {
	// The season shown: ?season=, else the current one, else the newest.
	// Null only while there is no season at all.
	Season *store.Season `json:"season"`
	// The season shown was imported: another import run replaces the rosters
	// of its teams that no admin has changed.
	SeasonImported bool           `json:"seasonImported"`
	Seasons        []store.Season `json:"seasons"`
	// The teams playing the season shown, by division, for the roster choice.
	Teams   []rosterTeamJSON  `json:"teams"`
	Players []adminPlayerJSON `json:"players"`
	// Regelwerk §1.0's bounds on a roster's size.
	MinRoster int `json:"minRoster"`
	MaxRoster int `json:"maxRoster"`
	// The season keeps its rosters in /admin/kader, not here.
	DACH bool `json:"dach2027"`
}

func (a *API) adminPlayers(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	resp := adminPlayersResponse{Season: season, Seasons: seasons, Teams: []rosterTeamJSON{}, MinRoster: store.MinRoster, MaxRoster: store.MaxRoster}
	var seasonID int64
	if season != nil {
		seasonID = season.ID
		se, err := a.store.SeasonAdmin(ctx, seasonID)
		if err != nil {
			return err
		}
		resp.SeasonImported = se.Imported
		resp.DACH = se.CompetitionFormat == league.FormatDACH2027
		teams, err := a.store.TeamsAdmin(ctx, seasonID)
		if err != nil {
			return err
		}
		for _, t := range teams {
			if t.Entry != nil {
				resp.Teams = append(resp.Teams, rosterTeamJSON{t.ID, t.Slug, t.Name, t.Entry.Division})
			}
		}
	}
	list, err := a.store.PlayersAdmin(ctx, seasonID)
	if err != nil {
		return err
	}
	resp.Players = make([]adminPlayerJSON, len(list))
	for i, p := range list {
		resp.Players[i] = toAdminPlayer(p)
	}
	writeJSON(w, resp)
	return nil
}

// playerRequest is the body of a create or update. Name and slug are
// required; an empty or missing text clears it.
type playerRequest struct {
	Slug     *string `json:"slug"`
	Name     *string `json:"name"`
	Nickname *string `json:"nickname"`
	Discord  *string `json:"discord"`
}

func (req playerRequest) settings() (store.PlayerSettings, error) {
	if req.Slug == nil || req.Name == nil {
		return store.PlayerSettings{}, BadRequest("Es fehlen Angaben zur Person.")
	}
	p := store.PlayerSettings{
		Slug: strings.TrimSpace(*req.Slug), Name: strings.TrimSpace(*req.Name),
		Nickname: optionalText(req.Nickname), Discord: optionalText(req.Discord),
	}
	if err := checkPlayerDetails(p.Name, p.Nickname, p.Discord); err != nil {
		return p, err
	}
	if len(p.Slug) > maxPlayerSlug || !teamSlug.MatchString(p.Slug) {
		return p, BadRequest("Die Adresse besteht aus Kleinbuchstaben, Ziffern und einzelnen Bindestrichen (höchstens " + strconv.Itoa(maxPlayerSlug) + " Zeichen).").On("slug")
	}
	return p, nil
}

func checkPlayerDetails(name string, nickname, discord *string) error {
	switch {
	case name == "":
		return BadRequest("Bitte gib den Namen an.").On("name")
	case tooLong(&name, maxPlayerName):
		return BadRequest("Der Name ist zu lang (höchstens " + strconv.Itoa(maxPlayerName) + " Zeichen).").On("name")
	case tooLong(nickname, maxNickname):
		return BadRequest("Der Spitzname hat höchstens " + strconv.Itoa(maxNickname) + " Zeichen.").On("nickname")
	case tooLong(discord, maxPlayerDiscord) || (discord != nil && !discordName.MatchString(*discord)):
		return BadRequest("Der Discord-Name hat höchstens " + strconv.Itoa(maxPlayerDiscord) + " Zeichen und keine Leerzeichen.").On("discord")
	}
	return nil
}

// A Discord name, not a link: no spaces, and no characters that would make it one.
var discordName = regexp.MustCompile(`^[^\s/:<>@]+$`)

func playerError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoPlayer):
		return NotFound("Kein solcher Spieler.")
	case errors.Is(err, store.ErrPlayerSlugTaken):
		return Conflict("Diese Adresse hat schon ein anderer Spieler, oder sie führt als alte Adresse zu einem.").On("slug")
	case errors.Is(err, store.ErrPlayerRostered):
		return Conflict("Wer in einem Kader der Saison 4 stand oder Vertretung war, bleibt in der Liste. Auf Wunsch lässt sich die Person anonymisieren.")
	case errors.Is(err, store.ErrPlayerAccountHistory):
		return Conflict("Mit dieser Person war ein Konto verknüpft oder ihr Alter wurde bestätigt. Sie bleibt in der Liste und lässt sich auf Wunsch anonymisieren.")
	case errors.Is(err, store.ErrPlayerInUse):
		return Conflict("Wer in einem Kader steht oder schon gespielt hat, bleibt in der Liste.")
	case errors.Is(err, store.ErrPlayerErased):
		return Conflict("Diese Person wurde gelöscht. Ihre Angaben lassen sich nicht mehr ändern.")
	case errors.Is(err, store.ErrPlayerUnused):
		return Conflict("Wer noch nicht gespielt hat, wird ganz gelöscht statt anonymisiert.")
	case errors.Is(err, store.ErrNoRoster):
		return NotFound("In dieser Saison in keinem Kader.")
	case errors.Is(err, store.ErrRosterInUse):
		return Conflict("In dieser Saison schon für das Team gespielt oder ein Deck abgegeben: Der Kaderplatz bleibt bei diesem Team.")
	case errors.Is(err, store.ErrTeamNotEntered):
		return BadRequest("Dieses Team spielt in dieser Saison nicht mit.")
	case errors.Is(err, store.ErrDACHSeason):
		return Conflict("Die Kader dieser Saison stehen unter „Kader & Wechsel“.")
	case errors.Is(err, store.ErrSeasonImported):
		return Conflict("Diese Saison stammt aus dem Import. Ihre Kader kommen aus dem Import, nicht aus der Vorsaison.")
	}
	return seasonError(err)
}

func pathPlayer(r *http.Request) (int64, error) { return pathID(r, "id", "Kein solcher Spieler.") }

// writeAdminPlayer answers with the player as listed for a season (0: none).
func (a *API) writeAdminPlayer(w http.ResponseWriter, r *http.Request, id, seasonID int64) error {
	p, err := a.store.PlayerAdmin(r.Context(), id, seasonID)
	if err != nil {
		return playerError(err)
	}
	writeJSON(w, toAdminPlayer(p))
	return nil
}

func (a *API) adminCreatePlayer(w http.ResponseWriter, r *http.Request) error {
	var req playerRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	p, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreatePlayer(r.Context(), p, &accountFrom(r).ID)
	if err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}

func (a *API) adminUpdatePlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	var req playerRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	p, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdatePlayer(r.Context(), id, p, &accountFrom(r).ID); err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}

func (a *API) adminDeletePlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	if err := a.store.DeletePlayer(r.Context(), id, &accountFrom(r).ID); err != nil {
		return playerError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) adminErasePlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	photo, err := a.store.ErasePlayer(r.Context(), id, &accountFrom(r).ID)
	if err != nil {
		return playerError(err)
	}
	// Erasing is a deletion on request, so the photo can't wait for the
	// nightly sweep; that accepts the rare same-image upload racing this.
	if photo != nil {
		a.removeUnusedPhoto(r.Context(), *photo)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}

func (a *API) removeUnusedPhoto(ctx context.Context, rel string) {
	full := a.storedFile(photoDir, rel)
	if full == "" {
		return
	}
	used, err := a.store.PhotoInUse(ctx, rel)
	if err == nil && !used {
		err = os.Remove(full)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove %s: %v", rel, err)
	}
}

// adminPhoto serves a player's photo to admins, whether or not it is public;
// nothing caches it on the way.
func (a *API) adminPhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	rel, ok, err := a.store.PlayerPhoto(r.Context(), id)
	if err != nil {
		return err
	}
	full := ""
	if ok {
		full = a.storedFile(photoDir, rel)
	}
	if full == "" {
		return NotFound("Kein Foto.")
	}
	return serveFile(w, r, full, rel, "private, no-store")
}

// photoURL is where a public page loads the player's photo; the file name in
// ?v= loads a new one at once.
func photoURL(p store.Player) *string {
	if p.Photo == nil {
		return nil
	}
	name := path.Base(*p.Photo)
	u := "/media/players/" + url.PathEscape(p.Slug) + "?v=" + url.QueryEscape(strings.TrimSuffix(name, path.Ext(name)))
	return &u
}

// playerPhoto serves GET /media/players/{slug}: to everyone once the player's
// consent is recorded, before that only to admins and the team's managers (see
// store.PlayerPhotoFor). Caches revalidate every time, so a removed or
// withdrawn photo is gone at once.
func (a *API) playerPhoto(w http.ResponseWriter, r *http.Request) error {
	accountID, admin, err := a.viewer(r)
	if err != nil {
		return err
	}
	rel, public, ok, err := a.store.PlayerPhotoFor(r.Context(), r.PathValue("slug"), accountID, admin)
	if err != nil {
		return err
	}
	full := ""
	if ok {
		full = a.storedFile(photoDir, rel)
	}
	if full == "" {
		http.NotFound(w, r)
		return nil
	}
	if !public {
		return serveFile(w, r, full, rel, "private, no-store")
	}
	return serveFile(w, r, full, rel, "public, no-cache")
}

// viewer is the logged-in account's id and whether it is an admin; 0 for
// nobody, as for an account that can't be read.
func (a *API) viewer(r *http.Request) (int64, bool, error) {
	acc, err := a.account(r)
	if err != nil || acc == nil {
		return 0, false, err
	}
	return acc.ID, acc.HasRole("admin"), nil
}

func (a *API) adminUploadPhoto(w http.ResponseWriter, r *http.Request) error {
	if a.dataDir == "" {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Uploads sind nicht eingerichtet."}
	}
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	if _, err := a.store.PlayerAdmin(r.Context(), id, 0); err != nil {
		return playerError(err)
	}
	rel, err := a.saveImage(r, photoDir, fmt.Sprintf("photo upload for player %d", id))
	if err != nil {
		return err
	}
	if _, err := a.store.SetPlayerPhoto(r.Context(), id, &rel, &accountFrom(r).ID); err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}

func (a *API) adminDeletePhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	old, err := a.store.SetPlayerPhoto(r.Context(), id, nil, &accountFrom(r).ID)
	if err != nil {
		return playerError(err)
	}
	// Removed on request, like an erased player's photo; see adminErasePlayer.
	if old != nil {
		a.removeUnusedPhoto(r.Context(), *old)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}

func pathPlayerSeason(r *http.Request) (id, season int64, err error) {
	if id, err = pathPlayer(r); err != nil {
		return
	}
	season, err = pathID(r, "season", "Keine solche Saison.")
	return
}

func (a *API) adminSetRoster(w http.ResponseWriter, r *http.Request) error {
	id, season, err := pathPlayerSeason(r)
	if err != nil {
		return err
	}
	var req struct {
		Team *int64  `json:"team"`
		Role *string `json:"role"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	switch {
	case req.Team == nil || req.Role == nil:
		return BadRequest("Es fehlen Angaben zum Kader.")
	case !rosterRoles[*req.Role]:
		return BadRequest("Die Rolle ist captain, player oder sub.")
	}
	if err := a.store.SetRoster(r.Context(), id, season, *req.Team, *req.Role, &accountFrom(r).ID); err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, season)
}

func (a *API) adminRemoveRoster(w http.ResponseWriter, r *http.Request) error {
	id, season, err := pathPlayerSeason(r)
	if err != nil {
		return err
	}
	if err := a.store.RemoveRoster(r.Context(), id, season, &accountFrom(r).ID); err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, season)
}

// adminCopyRosters fills the season's rosters from each team's previous
// season: one team's ({"team": id}) or every entered team's ({}).
func (a *API) adminCopyRosters(w http.ResponseWriter, r *http.Request) error {
	season, err := pathID(r, "id", "Keine solche Saison.")
	if err != nil {
		return err
	}
	var req struct {
		Team *int64 `json:"team"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	var team int64
	if req.Team != nil {
		if *req.Team <= 0 {
			return BadRequest("Kein solches Team.")
		}
		team = *req.Team
	}
	res, err := a.store.CopyRosters(r.Context(), season, team, &accountFrom(r).ID)
	if err != nil {
		return playerError(err)
	}
	writeJSON(w, struct {
		Copied  int `json:"copied"`
		Skipped int `json:"skipped"`
	}{res.Copied, res.Skipped})
	return nil
}

func (a *API) adminPhotoConsent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathPlayer(r)
	if err != nil {
		return err
	}
	consent, err := decodePhotoConsent(r)
	if err != nil {
		return err
	}
	if err := a.store.SetPlayerPhotoConsent(r.Context(), id, consent, &accountFrom(r).ID, a.now()); err != nil {
		return playerError(err)
	}
	return a.writeAdminPlayer(w, r, id, 0)
}
