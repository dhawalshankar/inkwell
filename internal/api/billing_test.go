package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAdminBilling(t *testing.T) {
	a, admin, manager, other := surveySetup(t)
	exec(t, a.store, `UPDATE matchdays SET date_from = '2026-11-09', date_to = '2026-11-22' WHERE id = 1`)

	wantStatus(t, get(t, a, "/api/admin/billing", manager...), http.StatusForbidden, "forbidden")
	type billing struct {
		DueOn  *string
		Format string
		Teams  []adminBillingJSON
	}
	got := decode[billing](t, get(t, a, "/api/admin/billing", admin...).Body.Bytes())
	if got.DueOn == nil || *got.DueOn != "2026-11-09" || len(got.Teams) != 2 || got.Teams[0].Team.Slug != "bears" ||
		got.Teams[0].AmountCents != 6000 || got.Teams[0].Status != "open" || got.Teams[0].Overdue {
		t.Fatalf("billing = %+v", got)
	}

	path := "/api/admin/billing/1/1"
	for name, body := range map[string]string{
		"status":      `{"status":"later"}`,
		"amountCents": `{"status":"paid","amountCents":-1}`,
		"paidOn":      `{"status":"paid","paidOn":"morgen"}`,
		"note":        `{"status":"paid","note":"` + strings.Repeat("x", 501) + `"}`,
	} {
		rec := post(t, a, path, body, admin...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+name+`"`) {
			t.Errorf("%s: %s", name, rec.Body)
		}
	}
	wantStatus(t, post(t, a, "/api/admin/billing/1/3", `{"status":"paid"}`, admin...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, path, `{"status":"paid"}`, manager...), http.StatusForbidden, "forbidden")

	rec := post(t, a, path, `{"status":"paid","amountCents":15000,"paidOn":"2026-11-07","note":" Rabatt "}`, admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if row := decode[adminBillingJSON](t, rec.Body.Bytes()); row.Status != "paid" || row.AmountCents != 15000 || *row.PaidOn != "2026-11-07" || *row.Note != "Rabatt" || row.DefaultAmount != 6000 {
		t.Fatalf("row = %+v", row)
	}

	type view struct {
		Season      *managerSeasonJSON
		Format      string
		Division    *int
		Status      *string
		AmountCents *int
		Note        *string
		DueOn       *string
		Overdue     bool
	}
	mine := decode[view](t, get(t, a, "/api/manager/team/crows/billing", manager...).Body.Bytes())
	if mine.Season == nil || *mine.Status != "paid" || *mine.AmountCents != 15000 || *mine.Note != "Rabatt" || *mine.DueOn != "2026-11-09" {
		t.Fatalf("manager's view = %+v", mine)
	}
	wantStatus(t, get(t, a, "/api/manager/team/bears/billing", manager...), http.StatusNotFound, "not_found")
	theirs := decode[view](t, get(t, a, "/api/manager/team/bears/billing", other...).Body.Bytes())
	if *theirs.Status != "open" || *theirs.AmountCents != 6000 || theirs.Overdue {
		t.Fatalf("other team's view = %+v", theirs)
	}

	a.now = func() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) }
	if late := decode[view](t, get(t, a, "/api/manager/team/bears/billing", other...).Body.Bytes()); !late.Overdue {
		t.Fatalf("after the due date: %+v", late)
	}
	ducks := decode[view](t, get(t, a, "/api/manager/team/crows/billing", manager...).Body.Bytes())
	if ducks.Overdue {
		t.Fatal("a paid fee is overdue")
	}

	exec(t, a.store, "UPDATE seasons SET competition_format = 'dach2027' WHERE id = 1")
	if got := decode[billing](t, get(t, a, "/api/admin/billing", admin...).Body.Bytes()); got.Format != "dach2027" || got.DueOn != nil {
		t.Errorf("a dach2027 season = %+v", got)
	}
	if v := decode[view](t, get(t, a, "/api/manager/team/bears/billing", other...).Body.Bytes()); v.Format != "dach2027" || v.DueOn != nil || v.Overdue {
		t.Errorf("the manager's view of a dach2027 season = %+v", v)
	}
}
