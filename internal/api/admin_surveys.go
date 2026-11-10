package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

// The admin's surveys page (/admin/umfragen): questions for the teams'
// managers, whether they're open, and the answers by team.

func (a *API) routeAdminSurveys(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/surveys", admin(a.adminSurveys))
	a.mux.Handle("POST /api/admin/surveys", admin(a.mutationUpTo(64<<10, a.adminCreateSurvey)))
	a.mux.Handle("POST /api/admin/surveys/{id}", admin(a.mutationUpTo(64<<10, a.adminUpdateSurvey)))
	a.mux.Handle("POST /api/admin/surveys/{id}/open", admin(a.mutation(a.adminOpenSurvey)))
	a.mux.Handle("POST /api/admin/surveys/{id}/close", admin(a.mutation(a.adminCloseSurvey)))
	a.mux.Handle("POST /api/admin/surveys/{id}/delete", admin(a.mutation(a.adminDeleteSurvey)))
	a.mux.Handle("GET /api/admin/surveys/{id}/responses", admin(a.adminSurveyResponses))
	a.mux.Handle("GET /api/admin/surveys/{id}/responses.csv", admin(a.adminSurveyCSV))
}

const (
	maxSurveyQuestions = 30
	maxQuestionLabel   = 300
	maxOptions         = 20
	maxOptionLength    = 100
	maxSurveyTitle     = 120
	maxSurveyIntro     = 2000
)

type surveyJSON struct {
	ID        int64                  `json:"id"`
	Season    *managerSeasonJSON     `json:"season"`
	Title     string                 `json:"title"`
	Intro     string                 `json:"intro"`
	Questions []store.SurveyQuestion `json:"questions"`
	OpensAt   *string                `json:"opensAt"`
	ClosesAt  *string                `json:"closesAt"`
	State     string                 `json:"state"`
	Responses int                    `json:"responses"`
	Audience  int                    `json:"audience"`
}

func (a *API) toSurveyJSON(sv store.Survey) surveyJSON {
	out := surveyJSON{ID: sv.ID, Title: sv.Title, Intro: sv.Intro, Questions: sv.Questions, OpensAt: sv.OpensAt, ClosesAt: sv.ClosesAt,
		State: sv.State(a.now()), Responses: sv.Responses, Audience: sv.Audience}
	if sv.SeasonID != nil {
		out.Season = &managerSeasonJSON{*sv.SeasonID, *sv.SeasonName}
	}
	return out
}

func surveyError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoSurvey):
		return NotFound("Keine solche Umfrage.")
	case errors.Is(err, store.ErrQuestionsLocked):
		return Conflict("Es gibt schon Antworten. Die Fragen bleiben, wie sie sind.").On("questions")
	case errors.Is(err, store.ErrSurveyDraft):
		return BadRequest("Ein Entwurf schließt nicht. Öffne die Umfrage zuerst.").On("closesAt")
	case errors.Is(err, store.ErrSurveyEmpty):
		return Conflict("Die Umfrage hat noch keine Fragen.")
	case errors.Is(err, store.ErrSurveyOpen):
		return Conflict("Die Umfrage ist schon offen.")
	case errors.Is(err, store.ErrSurveyClosed):
		return Conflict("Die Umfrage ist nicht offen.")
	case errors.Is(err, store.ErrNoSeason):
		return BadRequest("Keine solche Saison.").On("season")
	}
	return err
}

func (a *API) adminSurveys(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.Surveys(r.Context())
	if err != nil {
		return err
	}
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Surveys []surveyJSON   `json:"surveys"`
		Seasons []store.Season `json:"seasons"`
	}{make([]surveyJSON, len(list)), seasons}
	for i, sv := range list {
		out.Surveys[i] = a.toSurveyJSON(sv)
	}
	writeJSON(w, out)
	return nil
}

type surveyRequest struct {
	Season    *int64                 `json:"season"`
	Title     string                 `json:"title"`
	Intro     string                 `json:"intro"`
	Questions []store.SurveyQuestion `json:"questions"`
	ClosesAt  *string                `json:"closesAt"`
}

func (req surveyRequest) settings() (store.SurveySettings, error) {
	sv := store.SurveySettings{SeasonID: req.Season, Title: strings.TrimSpace(req.Title), Intro: strings.TrimSpace(req.Intro)}
	switch {
	case sv.Title == "":
		return sv, BadRequest("Bitte gib der Umfrage einen Titel.").On("title")
	case utf8.RuneCountInString(sv.Title) > maxSurveyTitle:
		return sv, BadRequest("Der Titel darf höchstens 120 Zeichen lang sein.").On("title")
	case utf8.RuneCountInString(sv.Intro) > maxSurveyIntro:
		return sv, BadRequest("Die Einleitung darf höchstens 2000 Zeichen lang sein.").On("intro")
	}
	var err error
	if sv.Questions, err = checkQuestions(req.Questions); err != nil {
		return sv, err
	}
	if at := blankToNil(req.ClosesAt); at != nil {
		utc, ok := parseScheduledAt(*at)
		if !ok {
			return sv, BadRequest("Bitte gib den Schluss als Datum und Uhrzeit an.").On("closesAt")
		}
		sv.ClosesAt = &utc
	}
	return sv, nil
}

// checkQuestions cleans the questions and gives the ones without an id the
// next free q<n>.
func checkQuestions(in []store.SurveyQuestion) ([]store.SurveyQuestion, error) {
	bad := func(msg string) error { return BadRequest(msg).On("questions") }
	if len(in) > maxSurveyQuestions {
		return nil, bad("Eine Umfrage hat höchstens 30 Fragen.")
	}
	out := make([]store.SurveyQuestion, len(in))
	used := map[string]bool{}
	next := 1
	for _, q := range in {
		if q.ID = strings.TrimSpace(q.ID); q.ID != "" {
			if used[q.ID] {
				return nil, bad("Zwei Fragen haben dieselbe Kennung.")
			}
			used[q.ID] = true
		}
	}
	for i, q := range in {
		q.Label = strings.TrimSpace(q.Label)
		n := strconv.Itoa(i + 1)
		switch {
		case q.Label == "":
			return nil, bad("Frage " + n + " braucht einen Text.")
		case utf8.RuneCountInString(q.Label) > maxQuestionLabel:
			return nil, bad("Frage " + n + " ist länger als 300 Zeichen.")
		case !slices.Contains([]string{"text", "choice", "multi", "yesno"}, q.Kind):
			return nil, bad("Frage " + n + " hat keine bekannte Art.")
		}
		options := []string{}
		if q.Kind == "choice" || q.Kind == "multi" {
			for _, o := range q.Options {
				if o = strings.TrimSpace(o); o == "" || slices.Contains(options, o) {
					continue
				}
				if utf8.RuneCountInString(o) > maxOptionLength {
					return nil, bad("Eine Antwort bei Frage " + n + " ist länger als 100 Zeichen.")
				}
				options = append(options, o)
			}
			if len(options) < 2 || len(options) > maxOptions {
				return nil, bad("Frage " + n + " braucht zwei bis zwanzig verschiedene Antworten.")
			}
		}
		q.Options = options
		if q.ID == "" {
			for used["q"+strconv.Itoa(next)] {
				next++
			}
			q.ID = "q" + strconv.Itoa(next)
			used[q.ID] = true
		}
		out[i] = q
	}
	return out, nil
}

func (a *API) adminCreateSurvey(w http.ResponseWriter, r *http.Request) error {
	var req surveyRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	sv, err := req.settings()
	if err != nil {
		return err
	}
	if sv.ClosesAt != nil {
		return surveyError(store.ErrSurveyDraft)
	}
	id, err := a.store.CreateSurvey(r.Context(), sv, &accountFrom(r).ID, a.now())
	if err != nil {
		return surveyError(err)
	}
	return a.writeSurvey(w, r, id)
}

func (a *API) adminUpdateSurvey(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Umfrage.")
	if err != nil {
		return err
	}
	var req surveyRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	sv, err := req.settings()
	if err != nil {
		return err
	}
	if err := a.store.UpdateSurvey(r.Context(), id, sv, &accountFrom(r).ID, a.now()); err != nil {
		return surveyError(err)
	}
	return a.writeSurvey(w, r, id)
}

func (a *API) writeSurvey(w http.ResponseWriter, r *http.Request, id int64) error {
	sv, err := a.store.Survey(r.Context(), id)
	if err != nil {
		return surveyError(err)
	}
	writeJSON(w, a.toSurveyJSON(sv))
	return nil
}

func (a *API) surveyAction(do func(r *http.Request, id int64) error) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r, "id", "Keine solche Umfrage.")
		if err != nil {
			return err
		}
		if err := do(r, id); err != nil {
			return surveyError(err)
		}
		return a.writeSurvey(w, r, id)
	}
}

func (a *API) adminOpenSurvey(w http.ResponseWriter, r *http.Request) error {
	return a.surveyAction(func(r *http.Request, id int64) error {
		if err := a.store.OpenSurvey(r.Context(), id, &accountFrom(r).ID, a.now()); err != nil {
			return err
		}
		a.kickNotify()
		return nil
	})(w, r)
}

func (a *API) adminCloseSurvey(w http.ResponseWriter, r *http.Request) error {
	return a.surveyAction(func(r *http.Request, id int64) error {
		return a.store.CloseSurvey(r.Context(), id, &accountFrom(r).ID, a.now())
	})(w, r)
}

func (a *API) adminDeleteSurvey(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Keine solche Umfrage.")
	if err != nil {
		return err
	}
	if err := a.store.DeleteSurvey(r.Context(), id, &accountFrom(r).ID); err != nil {
		return surveyError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type surveyTeamJSON struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type surveyResponseJSON struct {
	Team        surveyTeamJSON `json:"team"`
	SubmittedAt string         `json:"submittedAt"`
	SubmittedBy *string        `json:"submittedBy"`
	Answers     map[string]any `json:"answers"`
}

func (a *API) loadSurveyResponses(r *http.Request) (store.Survey, []store.SurveyResponse, []store.MatchTeam, error) {
	id, err := pathID(r, "id", "Keine solche Umfrage.")
	if err != nil {
		return store.Survey{}, nil, nil, err
	}
	sv, responses, missing, err := a.store.SurveyResponses(r.Context(), id)
	return sv, responses, missing, surveyError(err)
}

func (a *API) adminSurveyResponses(w http.ResponseWriter, r *http.Request) error {
	sv, responses, missing, err := a.loadSurveyResponses(r)
	if err != nil {
		return err
	}
	out := struct {
		Survey    surveyJSON           `json:"survey"`
		Responses []surveyResponseJSON `json:"responses"`
		Missing   []surveyTeamJSON     `json:"missing"`
	}{a.toSurveyJSON(sv), make([]surveyResponseJSON, len(responses)), make([]surveyTeamJSON, len(missing))}
	for i, resp := range responses {
		out.Responses[i] = surveyResponseJSON{surveyTeamJSON{resp.Team.Slug, resp.Team.Name}, resp.SubmittedAt, resp.SubmittedBy, resp.Answers}
	}
	for i, t := range missing {
		out.Missing[i] = surveyTeamJSON{t.Slug, t.Name}
	}
	writeJSON(w, out)
	return nil
}

// csvCell keeps a spreadsheet from running a cell as a formula.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func answerText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		if v {
			return "Ja"
		}
		return "Nein"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i], _ = item.(string)
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

// adminSurveyCSV is one row per answering team: UTF-8 with a BOM and ";" so a
// German Excel opens it right.
func (a *API) adminSurveyCSV(w http.ResponseWriter, r *http.Request) error {
	sv, responses, _, err := a.loadSurveyResponses(r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="umfrage-%d.csv"`, sv.ID))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	header := []string{"Team", "Eingereicht", "Eingereicht von"}
	for _, q := range sv.Questions {
		header = append(header, csvCell(q.Label))
	}
	_ = cw.Write(header)
	for _, resp := range responses {
		row := []string{csvCell(resp.Team.Name), resp.SubmittedAt, csvCell(deref(resp.SubmittedBy))}
		for _, q := range sv.Questions {
			row = append(row, csvCell(answerText(resp.Answers[q.ID])))
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	return nil
}
