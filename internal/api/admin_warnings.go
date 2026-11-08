package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

func (a *API) routeAdminWarnings(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/warnings", admin(a.adminWarnings))
	a.mux.Handle("POST /api/admin/warnings", admin(a.mutation(a.adminCreateWarning)))
	a.mux.Handle("POST /api/admin/warnings/{id}", admin(a.mutation(a.adminUpdateWarning)))
	a.mux.Handle("POST /api/admin/warnings/{id}/revoke", admin(a.mutation(a.adminRevokeWarning)))
	a.mux.Handle("POST /api/admin/warnings/{id}/restore", admin(a.mutation(a.adminRestoreWarning)))
	a.mux.Handle("POST /api/admin/warnings/{id}/delete", admin(a.mutation(a.adminDeleteWarning)))
	a.mux.Handle("POST /api/admin/warning-categories", admin(a.mutation(a.adminCreateCategory)))
	a.mux.Handle("POST /api/admin/warning-categories/{id}", admin(a.mutation(a.adminUpdateCategory)))
	a.mux.Handle("POST /api/admin/warning-categories/{id}/delete", admin(a.mutation(a.adminDeleteCategory)))
	a.mux.Handle("POST /api/admin/point-deductions", admin(a.mutation(a.adminCreateDeduction)))
	a.mux.Handle("POST /api/admin/point-deductions/{id}", admin(a.mutation(a.adminUpdateDeduction)))
	a.mux.Handle("POST /api/admin/point-deductions/{id}/delete", admin(a.mutation(a.adminDeleteDeduction)))
}

const (
	maxCategoryName        = 60
	maxCategoryDescription = 300
	maxWarningNote         = 1000
	maxDeductionReason     = 300
	maxDeductionPoints     = 99
)

type refJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type warningCategoryJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Penalty     string `json:"penalty"`
	Points      *int   `json:"points"`
	SortOrder   int    `json:"sortOrder"`
	Active      bool   `json:"active"`
	Uses        int    `json:"uses"`
}

func toCategory(c store.WarningCategory) warningCategoryJSON {
	return warningCategoryJSON{c.ID, c.Name, c.Description, c.Penalty, c.Points, c.SortOrder, c.Active, c.Uses}
}

type warningDeductionJSON struct {
	ID     int64 `json:"id"`
	Points int   `json:"points"`
}

type warningJSON struct {
	ID        int64                 `json:"id"`
	Team      refJSON               `json:"team"`
	Player    *refJSON              `json:"player"`
	Match     *int64                `json:"match"`
	Category  refJSON               `json:"category"`
	Penalty   string                `json:"penalty"`
	Note      string                `json:"note"`
	IssuedBy  *string               `json:"issuedBy"`
	IssuedAt  string                `json:"issuedAt"`
	RevokedAt *string               `json:"revokedAt"`
	Deduction *warningDeductionJSON `json:"deduction"`
	// Still within the window for deleting a mistake; later it can only be revoked.
	Deletable bool `json:"deletable"`
}

func (a *API) toWarning(w store.Warning) warningJSON {
	out := warningJSON{
		ID: w.ID, Team: refJSON{w.TeamID, w.TeamName}, Match: w.MatchID, Category: refJSON{w.CategoryID, w.CategoryName},
		Penalty: w.Penalty, Note: w.Note, IssuedBy: w.IssuedByName, IssuedAt: w.IssuedAt, RevokedAt: w.RevokedAt,
		Deletable: store.Deletable(w.IssuedAt, a.now()),
	}
	if w.PlayerID != nil {
		out.Player = &refJSON{*w.PlayerID, *w.PlayerName}
	}
	if w.DeductionID != nil {
		out.Deduction = &warningDeductionJSON{*w.DeductionID, *w.DeductionPoints}
	}
	return out
}

type deductionJSON struct {
	ID        int64   `json:"id"`
	Team      refJSON `json:"team"`
	Points    int     `json:"points"`
	Reason    string  `json:"reason"`
	Warning   *int64  `json:"warning"`
	CreatedBy *string `json:"createdBy"`
	CreatedAt string  `json:"createdAt"`
}

func toDeduction(d store.PointDeduction) deductionJSON {
	return deductionJSON{d.ID, refJSON{d.TeamID, d.TeamName}, d.Points, d.Reason, d.WarningID, d.CreatedByName, d.CreatedAt}
}

type warningTeamJSON struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	Slug     string    `json:"slug"`
	Division int       `json:"division"`
	Players  []refJSON `json:"players"`
}

type warningMatchJSON struct {
	ID          int64   `json:"id"`
	Matchday    *int    `json:"matchday"`
	Stage       string  `json:"stage"`
	TeamA       int64   `json:"teamA"`
	TeamB       int64   `json:"teamB"`
	ScheduledAt *string `json:"scheduledAt"`
}

type adminWarningsResponse struct {
	// The season shown: ?season=, else the current one, else the newest.
	// Null only while there is no season at all.
	Season     *store.Season         `json:"season"`
	Seasons    []store.Season        `json:"seasons"`
	Penalties  []string              `json:"penalties"`
	Categories []warningCategoryJSON `json:"categories"`
	// Newest first.
	Warnings   []warningJSON      `json:"warnings"`
	Deductions []deductionJSON    `json:"deductions"`
	Teams      []warningTeamJSON  `json:"teams"`
	Matches    []warningMatchJSON `json:"matches"`
	// How long after issuing a warning can be deleted.
	DeleteHours int `json:"deleteHours"`
}

func (a *API) adminWarnings(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	resp := adminWarningsResponse{
		Season: season, Seasons: seasons, Penalties: store.Penalties, Categories: []warningCategoryJSON{},
		Warnings: []warningJSON{}, Deductions: []deductionJSON{}, Teams: []warningTeamJSON{}, Matches: []warningMatchJSON{},
		DeleteHours: int(store.WarningDeleteWindow.Hours()),
	}
	cats, err := a.store.WarningCategories(ctx)
	if err != nil {
		return err
	}
	for _, c := range cats {
		resp.Categories = append(resp.Categories, toCategory(c))
	}
	if season == nil {
		writeJSON(w, resp)
		return nil
	}
	warnings, err := a.store.Warnings(ctx, season.ID)
	if err != nil {
		return err
	}
	for _, wa := range warnings {
		resp.Warnings = append(resp.Warnings, a.toWarning(wa))
	}
	deductions, err := a.store.PointDeductions(ctx, season.ID)
	if err != nil {
		return err
	}
	for _, d := range deductions {
		resp.Deductions = append(resp.Deductions, toDeduction(d))
	}
	teams, matches, err := a.store.WarningForm(ctx, season.ID)
	if err != nil {
		return err
	}
	for _, t := range teams {
		players := make([]refJSON, len(t.Players))
		for i, p := range t.Players {
			players[i] = refJSON{p.ID, p.Name}
		}
		resp.Teams = append(resp.Teams, warningTeamJSON{t.ID, t.Name, t.Slug, t.Division, players})
	}
	for _, m := range matches {
		resp.Matches = append(resp.Matches, warningMatchJSON{m.ID, m.Matchday, m.Stage, m.TeamA, m.TeamB, m.ScheduledAt})
	}
	writeJSON(w, resp)
	return nil
}

func warningError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoWarningCategory):
		return BadRequest("Keine solche Kategorie.").On("category")
	case errors.Is(err, store.ErrCategoryInactive):
		return BadRequest("Diese Kategorie ist abgeschaltet. Wähl eine andere oder schalte sie wieder ein.").On("category")
	case errors.Is(err, store.ErrCategoryNameTaken):
		return Conflict("Eine andere Kategorie heißt schon so.").On("name")
	case errors.Is(err, store.ErrCategoryInUse):
		return Conflict("Zu dieser Kategorie gibt es Verwarnungen. Schalte sie stattdessen ab.")
	case errors.Is(err, store.ErrNoWarning):
		return NotFound("Keine solche Verwarnung.")
	case errors.Is(err, store.ErrWarningTooOld):
		return Conflict("Löschen geht nur kurz nach dem Eintragen. Zieh die Verwarnung stattdessen zurück.")
	case errors.Is(err, store.ErrTeamNotEntered):
		return BadRequest("Dieses Team spielt nicht in der Saison.").On("team")
	case errors.Is(err, store.ErrNotOnTeam):
		return BadRequest("Diese Person steht in der Saison nicht im Kader des Teams.").On("player")
	case errors.Is(err, store.ErrMatchNotTeams):
		return BadRequest("Dieses Spiel hat das Team in der Saison nicht gespielt.").On("match")
	case errors.Is(err, store.ErrNotADeduction):
		return BadRequest("Einen Punktabzug gibt es nur mit einer Kategorie für Punktabzüge.")
	case errors.Is(err, store.ErrNoDeduction):
		return NotFound("Kein solcher Punktabzug.")
	case errors.Is(err, store.ErrDeductionTeam):
		return BadRequest("Dieser Punktabzug gehört zu einer Verwarnung und bleibt bei ihrem Team.").On("team")
	}
	return seasonError(err)
}

type categoryRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Penalty     string `json:"penalty"`
	Points      *int   `json:"points"`
	SortOrder   int    `json:"sortOrder"`
	Active      bool   `json:"active"`
}

func (req categoryRequest) settings() (store.CategorySettings, error) {
	c := store.CategorySettings{Name: strings.TrimSpace(req.Name), Description: strings.TrimSpace(req.Description),
		Penalty: req.Penalty, Points: req.Points, SortOrder: req.SortOrder, Active: req.Active}
	switch {
	case c.Name == "" || utf8.RuneCountInString(c.Name) > maxCategoryName:
		return c, BadRequest("Der Name muss 1 bis " + strconv.Itoa(maxCategoryName) + " Zeichen lang sein.").On("name")
	case utf8.RuneCountInString(c.Description) > maxCategoryDescription:
		return c, BadRequest("Die Beschreibung darf höchstens " + strconv.Itoa(maxCategoryDescription) + " Zeichen lang sein.").On("description")
	case !slices.Contains(store.Penalties, c.Penalty):
		return c, BadRequest("Unbekannte Folge.").On("penalty")
	case c.Penalty == store.PenaltyPointDeduction && (c.Points == nil || *c.Points < 1 || *c.Points > maxDeductionPoints):
		return c, BadRequest("Gib an, wie viele Punkte abgezogen werden: 1 bis " + strconv.Itoa(maxDeductionPoints) + ".").On("points")
	case c.Penalty != store.PenaltyPointDeduction && c.Points != nil:
		return c, BadRequest("Punkte gibt es nur bei einem Punktabzug.").On("points")
	}
	return c, nil
}

func (a *API) writeCategory(w http.ResponseWriter, r *http.Request, id int64) error {
	c, err := a.store.WarningCategory(r.Context(), id)
	if err != nil {
		return warningError(err)
	}
	writeJSON(w, toCategory(c))
	return nil
}

func (a *API) adminCreateCategory(w http.ResponseWriter, r *http.Request) error {
	var req categoryRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	c, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateWarningCategory(r.Context(), c, &accountFrom(r).ID)
	if err != nil {
		return warningError(err)
	}
	return a.writeCategory(w, r, id)
}

func (a *API) adminUpdateCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Kategorie.")
	if err != nil {
		return err
	}
	var req categoryRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	c, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateWarningCategory(r.Context(), id, c, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrNoWarningCategory) {
			return NotFound("Keine solche Kategorie.")
		}
		return warningError(err)
	}
	return a.writeCategory(w, r, id)
}

func (a *API) adminDeleteCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Kategorie.")
	if err != nil {
		return err
	}
	if err := a.store.DeleteWarningCategory(r.Context(), id, &accountFrom(r).ID); err != nil {
		if errors.Is(err, store.ErrNoWarningCategory) {
			return NotFound("Keine solche Kategorie.")
		}
		return warningError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type deductionRequest struct {
	Points int    `json:"points"`
	Reason string `json:"reason"`
}

func (req deductionRequest) settings(team int64) (store.DeductionSettings, error) {
	d := store.DeductionSettings{TeamID: team, Points: req.Points, Reason: strings.TrimSpace(req.Reason)}
	switch {
	case d.Points < 1 || d.Points > maxDeductionPoints:
		return d, BadRequest("Ein Abzug hat 1 bis " + strconv.Itoa(maxDeductionPoints) + " Punkte.").On("points")
	case utf8.RuneCountInString(d.Reason) > maxDeductionReason:
		return d, BadRequest("Der Grund darf höchstens " + strconv.Itoa(maxDeductionReason) + " Zeichen lang sein.").On("reason")
	}
	return d, nil
}

// warningRequest is the body of a create (with season, and optionally the
// deduction issued with it) or an update.
type warningRequest struct {
	Season    int64             `json:"season"`
	Team      int64             `json:"team"`
	Player    *int64            `json:"player"`
	Match     *int64            `json:"match"`
	Category  int64             `json:"category"`
	Note      string            `json:"note"`
	Deduction *deductionRequest `json:"deduction"`
}

func (req warningRequest) settings() (store.WarningSettings, error) {
	ws := store.WarningSettings{TeamID: req.Team, PlayerID: req.Player, MatchID: req.Match, CategoryID: req.Category, Note: strings.TrimSpace(req.Note)}
	if utf8.RuneCountInString(ws.Note) > maxWarningNote {
		return ws, BadRequest("Die Notiz darf höchstens " + strconv.Itoa(maxWarningNote) + " Zeichen lang sein.").On("note")
	}
	return ws, nil
}

func (a *API) writeWarning(w http.ResponseWriter, r *http.Request, id int64) error {
	wa, err := a.store.Warning(r.Context(), id)
	if err != nil {
		return warningError(err)
	}
	writeJSON(w, a.toWarning(wa))
	return nil
}

func (a *API) adminCreateWarning(w http.ResponseWriter, r *http.Request) error {
	var req warningRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	ws, err := req.settings()
	if err != nil {
		return err
	}
	var deduction *store.DeductionSettings
	if req.Deduction != nil {
		d, err := req.Deduction.settings(req.Team)
		if err != nil {
			return err
		}
		deduction = &d
	}
	id, err := a.store.CreateWarning(r.Context(), req.Season, ws, deduction, &accountFrom(r).ID)
	if err != nil {
		return warningError(err)
	}
	return a.writeWarning(w, r, id)
}

func (a *API) adminUpdateWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Verwarnung.")
	if err != nil {
		return err
	}
	var req warningRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	ws, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateWarning(r.Context(), id, ws, &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	return a.writeWarning(w, r, id)
}

// withDeductionRequest is the body of a revoke or delete: whether the
// deduction issued with the warning goes too.
type withDeductionRequest struct {
	WithDeduction bool `json:"withDeduction"`
}

func (a *API) adminRevokeWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Verwarnung.")
	if err != nil {
		return err
	}
	var req withDeductionRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.RevokeWarning(r.Context(), id, req.WithDeduction, &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	return a.writeWarning(w, r, id)
}

func (a *API) adminRestoreWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Verwarnung.")
	if err != nil {
		return err
	}
	if err := a.store.RestoreWarning(r.Context(), id, &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	return a.writeWarning(w, r, id)
}

func (a *API) adminDeleteWarning(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Verwarnung.")
	if err != nil {
		return err
	}
	var req withDeductionRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if err := a.store.DeleteWarning(r.Context(), id, req.WithDeduction, a.now(), &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type pointDeductionRequest struct {
	Season int64 `json:"season"`
	Team   int64 `json:"team"`
	deductionRequest
}

func (a *API) writeDeduction(w http.ResponseWriter, r *http.Request, id int64) error {
	d, err := a.store.PointDeduction(r.Context(), id)
	if err != nil {
		return warningError(err)
	}
	writeJSON(w, toDeduction(d))
	return nil
}

func (a *API) adminCreateDeduction(w http.ResponseWriter, r *http.Request) error {
	var req pointDeductionRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	d, err := req.settings(req.Team)
	if err != nil {
		return err
	}
	id, err := a.store.CreatePointDeduction(r.Context(), req.Season, d, &accountFrom(r).ID)
	if err != nil {
		return warningError(err)
	}
	return a.writeDeduction(w, r, id)
}

func (a *API) adminUpdateDeduction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Kein solcher Punktabzug.")
	if err != nil {
		return err
	}
	var req pointDeductionRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	d, err := req.settings(req.Team)
	if err != nil {
		return err
	}
	if err := a.store.UpdatePointDeduction(r.Context(), id, d, &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	return a.writeDeduction(w, r, id)
}

func (a *API) adminDeleteDeduction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Kein solcher Punktabzug.")
	if err != nil {
		return err
	}
	if err := a.store.DeletePointDeduction(r.Context(), id, &accountFrom(r).ID); err != nil {
		return warningError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
