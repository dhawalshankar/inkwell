package api

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"
)

func TestManagerDACHStaff(t *testing.T) {
	f := dachRosterAPI(t)
	_, judge := loggedInAt(t, f.s, dachRosterNow, "judge@example.org", "judge")
	exec(t, f.s, `INSERT INTO accounts (id, email, name, password_hash) VALUES (50, 'coach@example.org', '', 'x'), (51, 'gone@example.org', 'Gone', 'x');
		UPDATE accounts SET disabled_at = '2027-01-01T00:00:00Z' WHERE id = 51`)
	const base = "/api/manager/team/crows/dach-staff"

	wantStatus(t, get(t, f.a, base), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, f.a, base, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, f.a, base, f.rival...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, base, `{"email":"coach@example.org","role":"staff","name":"Coach"}`, f.rival...), http.StatusNotFound, "not_found")

	got := decode[dachStaffResponse](t, get(t, f.a, base, f.manager...).Body.Bytes())
	if got.Season.ID != 4 || len(got.Staff) != 0 || !got.CanEdit {
		t.Fatalf("empty staff = %+v", got)
	}

	for _, tc := range []struct{ body, status, field string }{
		{`{"email":"","role":"staff","name":"Coach"}`, "bad_request", "email"},
		{`{"email":"nobody@example.org","role":"staff","name":"Coach"}`, "bad_request", "email"},
		{`{"email":"gone@example.org","role":"staff","name":"Coach"}`, "bad_request", "email"},
		{`{"email":"coach@example.org","role":"staff","name":"   "}`, "bad_request", "name"},
		{`{"email":"coach@example.org","role":"staff","name":"Co\u202ech"}`, "bad_request", "name"},
		{`{"email":"coach@example.org","role":"judge","name":"Coach"}`, "bad_request", "role"},
		{`{"email":"m@example.org","role":"staff","name":"Me"}`, "conflict", "email"},
		{`{"email":"r@example.org","role":"staff","name":"Rival"}`, "conflict", "email"},
	} {
		rec := post(t, f.a, base, tc.body, f.manager...)
		code := map[string]int{"bad_request": http.StatusBadRequest, "conflict": http.StatusConflict}[tc.status]
		wantStatus(t, rec, code, tc.status)
		if !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Fatalf("%s: %s", tc.body, rec.Body.String())
		}
	}
	// The unknown and the disabled address answer alike.
	unknown := post(t, f.a, base, `{"email":"nobody@example.org","role":"staff","name":"Coach"}`, f.manager...).Body.String()
	disabled := post(t, f.a, base, `{"email":"gone@example.org","role":"staff","name":"Coach"}`, f.manager...).Body.String()
	if unknown != disabled {
		t.Fatalf("unknown %s, disabled %s", unknown, disabled)
	}

	rec := post(t, f.a, base, `{"email":" Coach@Example.org ","role":"deputy","name":"  Coach \t Eins ","by":null,"team":2}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	got = decode[dachStaffResponse](t, rec.Body.Bytes())
	if len(got.Staff) != 1 || got.Staff[0].AccountID != 50 || got.Staff[0].Role != "deputy" || got.Staff[0].Name != "Coach Eins" {
		t.Fatalf("designated = %+v", got)
	}
	if strings.Contains(rec.Body.String(), "@") {
		t.Fatalf("staff list shows an email: %s", rec.Body.String())
	}
	staff, err := f.s.TeamStaff(context.Background(), 4, 2)
	if err != nil || len(staff) != 0 {
		t.Fatalf("the body picked the team: %+v %v", staff, err)
	}
	var by int64
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT designated_by FROM team_staff WHERE account_id = 50").Scan(&by)
	}); err != nil || by != f.managerID {
		t.Fatalf("designated by %d %v", by, err)
	}

	// Staff of one team can't serve the other.
	wantStatus(t, post(t, f.a, "/api/manager/team/badgers/dach-staff", `{"email":"coach@example.org","role":"staff","name":"Coach"}`, f.rival...),
		http.StatusConflict, "conflict")

	wantStatus(t, post(t, f.a, base+"/50/revoke", `{}`, f.rival...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, f.a, base+"/x/revoke", `{}`, f.manager...), http.StatusNotFound, "not_found")
	rec = post(t, f.a, base+"/50/revoke", `{}`, f.manager...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[dachStaffResponse](t, rec.Body.Bytes()); len(got.Staff) != 0 {
		t.Fatalf("after revocation = %+v", got)
	}
	wantStatus(t, post(t, f.a, base+"/50/revoke", `{}`, f.manager...), http.StatusNotFound, "not_found")

	if got := decode[dachStaffResponse](t, get(t, f.a, base, f.admin...).Body.Bytes()); !got.CanEdit {
		t.Fatalf("admin's staff = %+v", got)
	}
}

func TestManagerDACHStaffNeedsDACHSeason(t *testing.T) {
	f := dachRosterAPI(t)
	exec(t, f.s, "UPDATE seasons SET competition_format = 'legacy' WHERE id = 4")
	wantStatus(t, get(t, f.a, "/api/manager/team/crows/dach-staff", f.manager...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, "/api/manager/team/crows/dach-staff", `{"email":"r@example.org","role":"staff","name":"X"}`, f.manager...),
		http.StatusConflict, "conflict")
}
