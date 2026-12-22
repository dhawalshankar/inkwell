package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The admin's fee page (/admin/beitraege): who has paid the season's fee
// (Regelwerk §1.2 (6)). Inkwell only keeps the status.

func (a *API) routeAdminBilling(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/billing", admin(a.adminBilling))
	a.mux.Handle("POST /api/admin/billing/{season}/{team}", admin(a.mutation(a.adminSetBilling)))
}

const (
	maxFeeCents = 1_000_000
	maxBillNote = 500
)

type adminBillingJSON struct {
	Team          managerTeamRefJSON `json:"team"`
	Division      int                `json:"division"`
	Status        string             `json:"status"`
	AmountCents   int                `json:"amountCents"`
	DefaultAmount int                `json:"defaultAmountCents"`
	AmountSet     *int               `json:"amountSetCents"`
	PaidOn        *string            `json:"paidOn"`
	Note          *string            `json:"note"`
	UpdatedAt     *string            `json:"updatedAt"`
	Overdue       bool               `json:"overdue"`
}

type managerTeamRefJSON struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func toAdminBilling(b store.TeamBilling) adminBillingJSON {
	return adminBillingJSON{managerTeamRefJSON{b.Team.ID, b.Team.Slug, b.Team.Name}, b.Division, b.Status, b.AmountCents, b.DefaultAmount,
		b.AmountSet, b.PaidOn, b.Note, b.UpdatedAt, b.Overdue}
}

func (a *API) adminBilling(w http.ResponseWriter, r *http.Request) error {
	seasons, err := a.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	season, err := adminSeason(r, seasons)
	if err != nil {
		return err
	}
	out := struct {
		Season  *store.Season      `json:"season"`
		Format  string             `json:"format"`
		Seasons []store.Season     `json:"seasons"`
		DueOn   *string            `json:"dueOn"`
		Teams   []adminBillingJSON `json:"teams"`
	}{season, formatName(league.FormatLegacy), seasons, nil, []adminBillingJSON{}}
	if season != nil {
		format, err := a.store.SeasonCompetitionFormat(r.Context(), season.ID)
		if err != nil {
			return err
		}
		out.Format = formatName(format)
		due, rows, err := a.store.SeasonBilling(r.Context(), season.ID, a.now())
		if err != nil {
			return err
		}
		out.DueOn = due
		for _, b := range rows {
			out.Teams = append(out.Teams, toAdminBilling(b))
		}
	}
	writeJSON(w, out)
	return nil
}

func (a *API) adminSetBilling(w http.ResponseWriter, r *http.Request) error {
	season, err := pathID(r, "season", "Keine solche Saison.")
	if err != nil {
		return err
	}
	team, err := pathID(r, "team", "Kein solches Team.")
	if err != nil {
		return err
	}
	var req struct {
		Status      string  `json:"status"`
		AmountCents *int    `json:"amountCents"`
		PaidOn      *string `json:"paidOn"`
		Note        *string `json:"note"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	b := store.BillingSettings{Status: req.Status, AmountCents: req.AmountCents, PaidOn: blankToNil(req.PaidOn), Note: blankToNil(req.Note)}
	if b.Note != nil {
		note := strings.TrimSpace(*b.Note)
		b.Note = blankToNil(&note)
	}
	switch {
	case !slices.Contains(store.BillingStatuses, b.Status):
		return BadRequest("Bitte wähl einen Status.").On("status")
	case b.AmountCents != nil && (*b.AmountCents < 0 || *b.AmountCents > maxFeeCents):
		return BadRequest("Der Betrag muss zwischen 0 und 10.000 € liegen.").On("amountCents")
	case b.Note != nil && utf8.RuneCountInString(*b.Note) > maxBillNote:
		return BadRequest("Die Notiz darf höchstens 500 Zeichen lang sein.").On("note")
	}
	if b.PaidOn != nil {
		if _, err := time.Parse("2006-01-02", *b.PaidOn); err != nil {
			return BadRequest("Bitte gib das Datum als JJJJ-MM-TT an.").On("paidOn")
		}
	}
	if b.Status != "paid" {
		b.PaidOn = nil
	}
	row, err := a.store.SetBilling(r.Context(), season, team, b, &accountFrom(r).ID, a.now())
	if errors.Is(err, store.ErrNoEntry) {
		return NotFound("Das Team spielt in dieser Saison nicht mit.")
	}
	if err != nil {
		return err
	}
	writeJSON(w, toAdminBilling(row))
	return nil
}
