package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/store"
)

// The admin's matchdays page (/admin/spieltage): a season's calendar, edited
// one matchday at a time or taken from the original site's calendar (the
// calendar import).

func (a *API) routeAdminMatchdays(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/matchdays", admin(a.adminMatchdays))
	a.mux.Handle("POST /api/admin/matchdays", admin(a.mutation(a.adminCreateMatchday)))
	a.mux.Handle("POST /api/admin/matchdays/import", admin(a.mutation(a.adminImportMatchdays)))
	a.mux.Handle("POST /api/admin/matchdays/{id}", admin(a.mutation(a.adminUpdateMatchday)))
	a.mux.Handle("POST /api/admin/matchdays/{id}/delete", admin(a.mutation(a.adminDeleteMatchday)))
}

const (
	maxMatchdayNo = 99
	maxSetNo      = 99
	// A matchday spans at most this many days; the league's are two weeks.
	maxMatchdayDays = 62
)

type adminMatchdayJSON struct {
	ID       int64  `json:"id"`
	No       int    `json:"no"`
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	SetNo    *int   `json:"setNo"`
	Imported bool   `json:"imported"`
	Matches  int    `json:"matches"`
	// From a laid-out calendar: the reporting deadline ("" if none) and the
	// event weeks the window was extended by.
	ReportBy   string                    `json:"reportBy"`
	Extensions []store.CalendarExtension `json:"extensions"`
}

func toAdminMatchday(md store.MatchdayAdmin) adminMatchdayJSON {
	ext := md.Extensions
	if ext == nil {
		ext = []store.CalendarExtension{}
	}
	return adminMatchdayJSON{md.ID, md.No, md.DateFrom, md.DateTo, md.SetNo, md.Imported, md.Matches, md.ReportBy, ext}
}

type setJSON struct {
	No   int    `json:"no"`
	Name string `json:"name"`
}

type adminMatchdaysResponse struct {
	// The season shown: ?season=, else the current one, else the newest.
	// Null only while there is no season at all.
	Season    *store.Season       `json:"season"`
	Seasons   []store.Season      `json:"seasons"`
	Matchdays []adminMatchdayJSON `json:"matchdays"`
	// The main sets known from the card sync, for the set choice.
	Sets []setJSON `json:"sets"`
}

func (a *API) adminMatchdays(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	seasons, err := a.store.Seasons(ctx)
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	resp := adminMatchdaysResponse{Season: season, Seasons: seasons, Matchdays: []adminMatchdayJSON{}, Sets: []setJSON{}}
	if resp.Season != nil {
		list, err := a.store.MatchdaysAdmin(ctx, resp.Season.ID)
		if err != nil {
			return err
		}
		for _, md := range list {
			resp.Matchdays = append(resp.Matchdays, toAdminMatchday(md))
		}
	}
	sets, err := a.store.SetNames(ctx)
	if err != nil {
		return err
	}
	for no, name := range sets {
		resp.Sets = append(resp.Sets, setJSON{no, name})
	}
	slices.SortFunc(resp.Sets, func(a, b setJSON) int { return a.No - b.No })
	writeJSON(w, resp)
	return nil
}

// matchdayRequest is the body of a create (with season) or an update. Number
// and dates are required; setNo null means no set.
type matchdayRequest struct {
	Season   int64   `json:"season"`
	No       *int    `json:"no"`
	DateFrom *string `json:"dateFrom"`
	DateTo   *string `json:"dateTo"`
	SetNo    *int    `json:"setNo"`
}

func (req matchdayRequest) settings() (store.MatchdaySettings, error) {
	if req.No == nil || req.DateFrom == nil || req.DateTo == nil {
		return store.MatchdaySettings{}, BadRequest("Es fehlen Angaben zum Spieltag.")
	}
	md := store.MatchdaySettings{No: *req.No, DateFrom: strings.TrimSpace(*req.DateFrom), DateTo: strings.TrimSpace(*req.DateTo), SetNo: req.SetNo}
	if field, msg := checkMatchday(md); msg != "" {
		return md, BadRequest(msg).On(field)
	}
	return md, nil
}

// checkMatchday says what's wrong with a matchday on its own and in which
// field, or "".
func checkMatchday(md store.MatchdaySettings) (field, msg string) {
	from, errFrom := time.Parse(time.DateOnly, md.DateFrom)
	to, errTo := time.Parse(time.DateOnly, md.DateTo)
	switch {
	case md.No < 1 || md.No > maxMatchdayNo:
		return "no", "Die Nummer des Spieltags muss zwischen 1 und " + strconv.Itoa(maxMatchdayNo) + " liegen."
	case errFrom != nil || errTo != nil:
		return "dateFrom", "Bitte gib Beginn und Ende als Datum an."
	case to.Before(from):
		return "dateTo", "Der Spieltag endet vor seinem Beginn."
	case to.Sub(from) > maxMatchdayDays*24*time.Hour:
		return "dateTo", "Ein Spieltag dauert höchstens " + strconv.Itoa(maxMatchdayDays) + " Tage."
	case md.SetNo != nil && (*md.SetNo < 1 || *md.SetNo > maxSetNo):
		return "setNo", "Die Set-Nummer muss zwischen 1 und " + strconv.Itoa(maxSetNo) + " liegen."
	}
	return "", ""
}

func matchdayError(err error) error {
	var cal *store.CalendarError
	var stranded *store.StrandedError
	switch {
	case errors.As(err, &stranded):
		return Conflict(strandedMessage(stranded.Matches))
	case errors.Is(err, store.ErrNotWeekWindow):
		return BadRequest("Ein Spieltag läuft hier über ganze Wochen, von einem Montag bis zu einem Sonntag.").On("dateFrom")
	case errors.As(err, &cal) && cal.Overlap:
		return Conflict(fmt.Sprintf("Spieltag %d und Spieltag %d überschneiden sich.", cal.A, cal.B))
	case errors.As(err, &cal):
		return Conflict(fmt.Sprintf("Spieltag %d beginnt vor Spieltag %d. Die Nummern müssen der Reihe nach laufen.", cal.B, cal.A))
	case errors.Is(err, store.ErrNoMatchday):
		return NotFound("Kein solcher Spieltag.")
	case errors.Is(err, store.ErrMatchdayNoTaken):
		return Conflict("Diese Saison hat schon einen Spieltag mit dieser Nummer.").On("no")
	case errors.Is(err, store.ErrMatchdayInUse):
		return Conflict("Auf diesem Spieltag gibt es schon Spiele. Er bleibt.")
	}
	return seasonError(err)
}

// strandedMessage names the matches whose agreed date a change would leave
// outside their matchday, the first few by name.
func strandedMessage(list []store.StrandedMatch) string {
	const shown = 3
	names := make([]string, 0, shown)
	for i, m := range list {
		if i == shown {
			break
		}
		names = append(names, fmt.Sprintf("%s – %s (Spieltag %d)", m.TeamA, m.TeamB, m.Matchday))
	}
	more := ""
	if len(list) > shown {
		more = fmt.Sprintf(" und %d weitere", len(list)-shown)
	}
	return fmt.Sprintf("Vereinbarte Termine lägen dann außerhalb ihres Spieltags: %s%s. Verlege erst diese Spiele.", strings.Join(names, ", "), more)
}

func (a *API) writeAdminMatchday(w http.ResponseWriter, r *http.Request, id int64) error {
	md, _, err := a.store.MatchdayAdmin(r.Context(), id)
	if err != nil {
		return matchdayError(err)
	}
	writeJSON(w, toAdminMatchday(md))
	return nil
}

func (a *API) adminCreateMatchday(w http.ResponseWriter, r *http.Request) error {
	var req matchdayRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	md, err := req.settings()
	if err != nil {
		return err
	}
	id, err := a.store.CreateMatchday(r.Context(), req.Season, md, &accountFrom(r).ID)
	if err != nil {
		return matchdayError(err)
	}
	return a.writeAdminMatchday(w, r, id)
}

func pathMatchday(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, NotFound("Kein solcher Spieltag.")
	}
	return id, nil
}

func (a *API) adminUpdateMatchday(w http.ResponseWriter, r *http.Request) error {
	id, err := pathMatchday(r)
	if err != nil {
		return err
	}
	var req matchdayRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	md, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateMatchday(r.Context(), id, md, &accountFrom(r).ID); err != nil {
		return matchdayError(err)
	}
	return a.writeAdminMatchday(w, r, id)
}

func (a *API) adminDeleteMatchday(w http.ResponseWriter, r *http.Request) error {
	id, err := pathMatchday(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteMatchday(r.Context(), id, &accountFrom(r).ID); err != nil {
		return matchdayError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// OriginalCalendar is one season of the original site's calendar
// (importer.OriginalCalendar; the importer depends on this package, not the
// other way round).
type OriginalCalendar struct {
	// The season read, and every season the calendar has.
	Season    int
	Seasons   []int
	Matchdays []store.MatchdaySettings
}

// CalendarFetcher reads one season of the original's calendar; season 0 is
// the newest. A season the calendar lacks comes back without matchdays.
type CalendarFetcher func(ctx context.Context, season int) (*OriginalCalendar, error)

// WithOriginalCalendar turns on the calendar import of /admin/spieltage.
func (a *API) WithOriginalCalendar(f CalendarFetcher) *API {
	a.originalCalendar = f
	return a
}

// How long the import waits for the original site.
const calendarTimeout = 30 * time.Second

var seasonNumber = regexp.MustCompile(`^Saison (\d+)$`)

type importRequest struct {
	Season int64 `json:"season"`
	// The original's season to read; without it, the one this season was
	// imported from, else the one with the same number in its name ("Saison
	// 4"), else the original's newest.
	Original *int `json:"original"`
	DryRun   bool `json:"dryRun"`
}

type matchdayChangeJSON struct {
	No     int                   `json:"no"`
	Action string                `json:"action"`
	From   *matchdaySettingsJSON `json:"from"`
	To     matchdaySettingsJSON  `json:"to"`
}

type matchdaySettingsJSON struct {
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	SetNo    *int   `json:"setNo"`
}

func toSettingsJSON(md store.MatchdaySettings) matchdaySettingsJSON {
	return matchdaySettingsJSON{md.DateFrom, md.DateTo, md.SetNo}
}

type importResponse struct {
	// The original's season read, and every season its calendar has.
	Original  int                  `json:"original"`
	Originals []int                `json:"originals"`
	Changes   []matchdayChangeJSON `json:"changes"`
	// False for a dry run: nothing was written.
	Applied bool `json:"applied"`
}

// originalFor picks the original's season to read for one of ours, or 0 for
// the newest.
func (a *API) originalFor(r *http.Request, seasonID int64) (int, error) {
	n, ok, err := a.store.OriginalSeasonOf(r.Context(), seasonID)
	if err != nil || ok {
		return n, err
	}
	name, err := seasonName(r, a.store, seasonID)
	if err != nil {
		return 0, err
	}
	if m := seasonNumber.FindStringSubmatch(name); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n, nil
	}
	return 0, nil
}

func seasonName(r *http.Request, s *store.Store, id int64) (string, error) {
	se, err := s.SeasonAdmin(r.Context(), id)
	return se.Name, err
}

func (a *API) adminImportMatchdays(w http.ResponseWriter, r *http.Request) error {
	if a.originalCalendar == nil {
		return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Der Kalenderimport ist nicht eingerichtet."}
	}
	var req importRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	original := 0
	if req.Original != nil {
		if *req.Original < 1 {
			return BadRequest("Keine solche Saison der alten Seite.")
		}
		original = *req.Original
	} else {
		var err error
		if original, err = a.originalFor(r, req.Season); err != nil {
			return seasonError(err)
		}
	}
	// A season that doesn't exist is refused before the original is asked.
	if _, err := a.store.SeasonAdmin(r.Context(), req.Season); err != nil {
		return seasonError(err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	cal, err := a.originalCalendar(ctx, original)
	if err != nil {
		log.Printf("calendar import: %v", err)
		return &Error{Status: http.StatusBadGateway, Code: "bad_gateway", Message: "Der Kalender der alten Seite ließ sich nicht laden. Bitte versuch es später noch einmal."}
	}
	if len(cal.Seasons) == 0 {
		return NotFound("Im Kalender der alten Seite stehen keine Spieltage.")
	}
	for _, md := range cal.Matchdays {
		if _, msg := checkMatchday(md); msg != "" {
			return BadRequest(fmt.Sprintf("Spieltag %d im Kalender der alten Seite: %s", md.No, msg))
		}
	}
	resp := importResponse{Original: cal.Season, Originals: cal.Seasons, Changes: []matchdayChangeJSON{}}
	if len(cal.Matchdays) == 0 {
		// The original has no calendar for this season (yet): nothing to do,
		// and the admin can pick another season of the original's.
		writeJSON(w, resp)
		return nil
	}
	changes, err := a.store.ImportMatchdays(r.Context(), req.Season, cal.Season, cal.Matchdays, req.DryRun, &accountFrom(r).ID)
	if err != nil {
		return matchdayError(err)
	}
	resp.Changes, resp.Applied = make([]matchdayChangeJSON, len(changes)), !req.DryRun
	for i, c := range changes {
		out := matchdayChangeJSON{No: c.No, Action: c.Action, To: toSettingsJSON(c.To)}
		if c.From != nil {
			from := toSettingsJSON(*c.From)
			out.From = &from
		}
		resp.Changes[i] = out
	}
	writeJSON(w, resp)
	return nil
}
