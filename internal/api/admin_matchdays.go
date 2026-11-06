package api

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"inkwell/internal/store"
)

// The admin's matchdays page (/admin/spieltage): a season's calendar, edited
// one matchday at a time or imported as a pasted list (the calendar import).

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
	// Lines a calendar import takes at most.
	maxImportLines = 100
)

type adminMatchdayJSON struct {
	ID       int64  `json:"id"`
	No       int    `json:"no"`
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	SetNo    *int   `json:"setNo"`
	Imported bool   `json:"imported"`
	Matches  int    `json:"matches"`
}

func toAdminMatchday(md store.MatchdayAdmin) adminMatchdayJSON {
	return adminMatchdayJSON{md.ID, md.No, md.DateFrom, md.DateTo, md.SetNo, md.Imported, md.Matches}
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
	resp := adminMatchdaysResponse{Seasons: seasons, Matchdays: []adminMatchdayJSON{}, Sets: []setJSON{}}
	if q := r.URL.Query().Get("season"); q != "" {
		id, _ := strconv.ParseInt(q, 10, 64)
		for i := range seasons {
			if seasons[i].ID == id {
				resp.Season = &seasons[i]
			}
		}
		if resp.Season == nil {
			return NotFound("Keine solche Saison.")
		}
	} else if len(seasons) > 0 {
		resp.Season = &seasons[0]
		for i := range seasons {
			if seasons[i].Current {
				resp.Season = &seasons[i]
			}
		}
	}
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
	if msg := checkMatchday(md); msg != "" {
		return md, BadRequest(msg)
	}
	return md, nil
}

// checkMatchday says what's wrong with a matchday on its own, or "".
func checkMatchday(md store.MatchdaySettings) string {
	from, errFrom := time.Parse(time.DateOnly, md.DateFrom)
	to, errTo := time.Parse(time.DateOnly, md.DateTo)
	switch {
	case md.No < 1 || md.No > maxMatchdayNo:
		return "Die Nummer des Spieltags muss zwischen 1 und " + strconv.Itoa(maxMatchdayNo) + " liegen."
	case errFrom != nil || errTo != nil:
		return "Bitte gib Beginn und Ende als Datum an."
	case to.Before(from):
		return "Der Spieltag endet vor seinem Beginn."
	case to.Sub(from) > maxMatchdayDays*24*time.Hour:
		return "Ein Spieltag dauert höchstens " + strconv.Itoa(maxMatchdayDays) + " Tage."
	case md.SetNo != nil && (*md.SetNo < 1 || *md.SetNo > maxSetNo):
		return "Die Set-Nummer muss zwischen 1 und " + strconv.Itoa(maxSetNo) + " liegen."
	}
	return ""
}

func matchdayError(err error) error {
	var cal *store.CalendarError
	switch {
	case errors.As(err, &cal) && cal.Overlap:
		return Conflict(fmt.Sprintf("Spieltag %d und Spieltag %d überschneiden sich.", cal.A, cal.B))
	case errors.As(err, &cal):
		return Conflict(fmt.Sprintf("Spieltag %d beginnt vor Spieltag %d. Die Nummern müssen der Reihe nach laufen.", cal.B, cal.A))
	case errors.Is(err, store.ErrNoMatchday):
		return NotFound("Kein solcher Spieltag.")
	case errors.Is(err, store.ErrMatchdayNoTaken):
		return Conflict("Diese Saison hat schon einen Spieltag mit dieser Nummer.")
	case errors.Is(err, store.ErrMatchdayInUse):
		return Conflict("Auf diesem Spieltag gibt es schon Spiele. Er bleibt.")
	}
	return seasonError(err)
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

type importRequest struct {
	Season int64  `json:"season"`
	Text   string `json:"text"`
	DryRun bool   `json:"dryRun"`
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
	Changes []matchdayChangeJSON `json:"changes"`
	// False for a dry run: nothing was written.
	Applied bool `json:"applied"`
}

func (a *API) adminImportMatchdays(w http.ResponseWriter, r *http.Request) error {
	var req importRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	list, err := parseCalendar(req.Text)
	if err != nil {
		return err
	}
	changes, err := a.store.ImportMatchdays(r.Context(), req.Season, list, req.DryRun, &accountFrom(r).ID)
	if err != nil {
		return matchdayError(err)
	}
	resp := importResponse{Changes: make([]matchdayChangeJSON, len(changes)), Applied: !req.DryRun}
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

var (
	calendarSep = regexp.MustCompile(`\s*[;\t,|]\s*`)
	// A leading word such as "Spieltag 3", "ST 3" or "Set 10" before a number.
	leadingNumber = regexp.MustCompile(`^(?i:[a-zäöü.]+\s*)?(\d+)\.?$`)
	germanDate    = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})\.(\d{4})$`)
)

// parseCalendar reads a pasted calendar, one matchday per line:
//
//	number; from; to[; set]
//
// Fields are separated by semicolons, tabs, commas or bars, so rows copied
// from a spreadsheet work. Dates are 2026-09-07 or 7.9.2026; the number and
// the set may carry a word ("Spieltag 3", "Set 10"). Blank lines, lines
// starting with # and a header line (a first line without numbers) are
// skipped.
func parseCalendar(text string) ([]store.MatchdaySettings, error) {
	var out []store.MatchdaySettings
	seen := map[int]int{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	header := true
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		first := header
		header = false
		if first && !strings.ContainsAny(line, "0123456789") {
			continue
		}
		fail := func(msg string) error { return BadRequest(fmt.Sprintf("Zeile %d: %s", i+1, msg)) }
		if len(out) == maxImportLines {
			return nil, fail("Höchstens " + strconv.Itoa(maxImportLines) + " Spieltage auf einmal.")
		}
		fields := calendarSep.Split(line, -1)
		if len(fields) < 3 || len(fields) > 4 {
			return nil, fail("Erwartet sind Nummer, Beginn, Ende und optional das Set.")
		}
		no, ok := number(fields[0])
		if !ok {
			return nil, fail("„" + fields[0] + "“ ist keine Spieltagsnummer.")
		}
		from, ok1 := isoDate(fields[1])
		to, ok2 := isoDate(fields[2])
		if !ok1 || !ok2 {
			return nil, fail("Daten bitte als 7.9.2026 oder 2026-09-07.")
		}
		md := store.MatchdaySettings{No: no, DateFrom: from, DateTo: to}
		if len(fields) == 4 && fields[3] != "" && fields[3] != "-" && fields[3] != "–" {
			set, ok := number(fields[3])
			if !ok {
				return nil, fail("„" + fields[3] + "“ ist keine Set-Nummer.")
			}
			md.SetNo = &set
		}
		if msg := checkMatchday(md); msg != "" {
			return nil, fail(msg)
		}
		if prev, dup := seen[no]; dup {
			return nil, fail(fmt.Sprintf("Spieltag %d steht schon in Zeile %d.", no, prev))
		}
		seen[no] = i + 1
		out = append(out, md)
	}
	if len(out) == 0 {
		return nil, BadRequest("Der Kalender ist leer.")
	}
	return out, nil
}

func number(s string) (int, bool) {
	m := leadingNumber.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// isoDate reads 2026-09-07 or 7.9.2026 (also 07.09.2026) as YYYY-MM-DD.
func isoDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := germanDate.FindStringSubmatch(s); m != nil {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		s = fmt.Sprintf("%s-%02d-%02d", m[3], month, day)
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return "", false
	}
	return d.Format(time.DateOnly), true
}
