package api

import (
	"errors"
	"net/http"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// A manager's surveys and fee on the dashboard (/manager/umfragen, /manager/beitrag).

func (a *API) routeManagerSurveys(manager func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/manager/team/{slug}/surveys", manager(a.managerSurveys))
	a.mux.Handle("POST /api/manager/team/{slug}/surveys/{id}", manager(a.mutationUpTo(256<<10, a.managerAnswerSurvey)))
	a.mux.Handle("GET /api/manager/team/{slug}/billing", manager(a.managerBilling))
}

type managerSurveyJSON struct {
	ID          int64                  `json:"id"`
	Title       string                 `json:"title"`
	Intro       string                 `json:"intro"`
	Questions   []store.SurveyQuestion `json:"questions"`
	State       string                 `json:"state"`
	ClosesAt    *string                `json:"closesAt"`
	Answers     map[string]any         `json:"answers"`
	SubmittedAt *string                `json:"submittedAt"`
}

func (a *API) toManagerSurvey(sv store.ManagerSurvey) managerSurveyJSON {
	return managerSurveyJSON{sv.ID, sv.Title, sv.Intro, sv.Questions, sv.State(a.now()), sv.ClosesAt, sv.Answers, sv.SubmittedAt}
}

func (a *API) managerSurveys(w http.ResponseWriter, r *http.Request) error {
	team, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	list, err := a.store.TeamSurveys(r.Context(), team, a.now())
	if err != nil {
		return err
	}
	out := struct {
		Surveys []managerSurveyJSON `json:"surveys"`
	}{make([]managerSurveyJSON, len(list))}
	for i, sv := range list {
		out.Surveys[i] = a.toManagerSurvey(sv)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) managerAnswerSurvey(w http.ResponseWriter, r *http.Request) error {
	team, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id", "Keine solche Umfrage.")
	if err != nil {
		return err
	}
	var req struct {
		Answers map[string]any `json:"answers"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	sv, err := a.store.AnswerSurvey(r.Context(), team, id, req.Answers, &accountFrom(r).ID, a.now())
	var ae *store.AnswerError
	if errors.As(err, &ae) {
		return BadRequest(ae.Message).On(ae.Question)
	}
	if err != nil {
		return surveyError(err)
	}
	writeJSON(w, a.toManagerSurvey(sv))
	return nil
}

func (a *API) managerBilling(w http.ResponseWriter, r *http.Request) error {
	team, err := a.managedTeam(r)
	if err != nil {
		return err
	}
	out := struct {
		Season      *managerSeasonJSON `json:"season"`
		Format      string             `json:"format"`
		Division    *int               `json:"division"`
		Status      *string            `json:"status"`
		AmountCents *int               `json:"amountCents"`
		PaidOn      *string            `json:"paidOn"`
		Note        *string            `json:"note"`
		DueOn       *string            `json:"dueOn"`
		Overdue     bool               `json:"overdue"`
	}{Format: formatName(league.FormatLegacy)}
	season, ok, err := a.store.CurrentSeason(r.Context())
	if err != nil {
		return err
	}
	if ok {
		out.Season = &managerSeasonJSON{season.ID, season.Name}
		format, err := a.store.SeasonCompetitionFormat(r.Context(), season.ID)
		if err != nil {
			return err
		}
		out.Format = formatName(format)
		due, b, err := a.store.TeamBillingFor(r.Context(), season.ID, team, a.now())
		switch {
		case errors.Is(err, store.ErrNoEntry):
		case err != nil:
			return err
		default:
			out.Division, out.Status, out.AmountCents, out.PaidOn, out.Note, out.DueOn, out.Overdue =
				&b.Division, &b.Status, &b.AmountCents, b.PaidOn, b.Note, due, b.Overdue
		}
	}
	writeJSON(w, out)
	return nil
}
