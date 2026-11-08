package api

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"inkwell/internal/secretbox"
)

type kitResp struct {
	Enabled bool `json:"enabled"`
	Address *struct {
		Name    string `json:"name"`
		Street  string `json:"street"`
		Extra   string `json:"extra"`
		Country string `json:"country"`
	} `json:"address"`
	UpdatedAt *string `json:"updatedAt"`
	ShippedAt *string `json:"shippedAt"`
}

type adminJudgesResp struct {
	KitEnabled bool `json:"kitEnabled"`
	Judges     []struct {
		ID       int64  `json:"id"`
		Email    string `json:"email"`
		Status   string `json:"status"`
		Upcoming int    `json:"upcoming"`
		Slots    int    `json:"slots"`
		Kit      struct {
			HasAddress bool    `json:"hasAddress"`
			ShippedAt  *string `json:"shippedAt"`
		} `json:"kit"`
	} `json:"judges"`
}

const demoAddress = `{"name":"Jo Judge","street":"Sternweg 7","zip":"50667","city":"Köln"}`

func TestJudgeKitOff(t *testing.T) {
	a, _, judge, admin, _ := judgeAPI(t)
	if k := decode[kitResp](t, get(t, a, "/api/judge/kit", judge...).Body.Bytes()); k.Enabled || k.Address != nil {
		t.Fatalf("kit = %+v", k)
	}
	rec := post(t, a, "/api/judge/kit", demoAddress, judge...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Der Versand ist noch nicht eingerichtet.") {
		t.Fatal(rec.Body)
	}
	if list := decode[adminJudgesResp](t, get(t, a, "/api/admin/judges", admin...).Body.Bytes()); list.KitEnabled {
		t.Fatalf("admin judges = %+v", list)
	}
	wantStatus(t, post(t, a, "/api/admin/judges/3/kit/reveal", `{}`, admin...), http.StatusConflict, "conflict")
}

func TestJudgeKit(t *testing.T) {
	a, s, judge, admin, manager := judgeAPI(t)
	box, err := secretbox.FromKey(strings.Repeat("42", 32))
	if err != nil {
		t.Fatal(err)
	}
	a.WithSecrets(box)
	acc, err := s.AccountByEmail(context.Background(), "judge@example.org")
	if err != nil {
		t.Fatal(err)
	}

	rec := post(t, a, "/api/judge/kit", `{"name":"Jo","street":" ","zip":"1","city":"K"}`, judge...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")
	if !strings.Contains(rec.Body.String(), `"field":"street"`) {
		t.Fatal(rec.Body)
	}
	rec = post(t, a, "/api/judge/kit", `{"name":"Jo","street":"`+strings.Repeat("x", 201)+`","zip":"1","city":"K"}`, judge...)
	wantStatus(t, rec, http.StatusBadRequest, "bad_request")

	rec = post(t, a, "/api/judge/kit", demoAddress, judge...)
	wantStatus(t, rec, http.StatusOK, "")
	k := decode[kitResp](t, rec.Body.Bytes())
	if !k.Enabled || k.Address == nil || k.Address.Street != "Sternweg 7" || k.Address.Country != "Deutschland" || k.UpdatedAt == nil {
		t.Fatalf("saved kit = %s", rec.Body)
	}
	if again := decode[kitResp](t, get(t, a, "/api/judge/kit", judge...).Body.Bytes()); again.Address == nil || again.Address.Name != "Jo Judge" {
		t.Fatalf("kit = %+v", again)
	}
	stored, err := s.JudgeKit(context.Background(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Address) == 0 || bytes.Contains(stored.Address, []byte("Sternweg")) {
		t.Fatalf("stored address = %q", stored.Address)
	}

	list := decode[adminJudgesResp](t, get(t, a, "/api/admin/judges", admin...).Body.Bytes())
	if !list.KitEnabled || len(list.Judges) != 1 || list.Judges[0].ID != acc.ID || list.Judges[0].Status != "active" ||
		list.Judges[0].Upcoming != 1 || list.Judges[0].Slots != 3 || !list.Judges[0].Kit.HasAddress {
		t.Fatalf("admin judges = %+v", list)
	}

	path := "/api/admin/judges/" + strconv.FormatInt(acc.ID, 10) + "/kit/"
	wantStatus(t, post(t, a, path+"reveal", `{}`, manager...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, path+"reveal", `{}`, judge...), http.StatusForbidden, "forbidden")
	rec = post(t, a, path+"reveal", `{}`, admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"street":"Sternweg 7"`) {
		t.Fatal(rec.Body)
	}
	viewed := hasAudit(t, s, "judge.kit_viewed")
	if viewed == nil || viewed.Target == nil || *viewed.Target != "judge@example.org" ||
		(viewed.Detail != nil && strings.Contains(*viewed.Detail, "Sternweg")) {
		t.Fatalf("judge_kit_viewed audit = %+v", viewed)
	}
	wantStatus(t, post(t, a, "/api/admin/judges/1/kit/reveal", `{}`, admin...), http.StatusNotFound, "not_found")

	rec = post(t, a, path+"shipped", `{}`, admin...)
	wantStatus(t, rec, http.StatusOK, "")
	if after := decode[adminJudgesResp](t, rec.Body.Bytes()); after.Judges[0].Kit.HasAddress || after.Judges[0].Kit.ShippedAt == nil {
		t.Fatalf("after shipping: %+v", after)
	}
	if stored, err = s.JudgeKit(context.Background(), acc.ID); err != nil || stored.Address != nil || stored.ShippedAt == nil {
		t.Fatalf("stored after shipping = %+v, %v", stored, err)
	}
	if hasAudit(t, s, "judge.kit_shipped") == nil {
		t.Fatal("no judge_kit_shipped audit")
	}
	wantStatus(t, post(t, a, path+"reveal", `{}`, admin...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, path+"shipped", `{}`, admin...), http.StatusNotFound, "not_found")

	if k := decode[kitResp](t, post(t, a, "/api/judge/kit", demoAddress, judge...).Body.Bytes()); k.ShippedAt != nil || k.Address == nil {
		t.Fatalf("saved again after shipping: %+v", k)
	}
	rec = post(t, a, "/api/judge/kit/delete", `{}`, judge...)
	wantStatus(t, rec, http.StatusOK, "")
	if k := decode[kitResp](t, rec.Body.Bytes()); k.Address != nil || k.UpdatedAt != nil {
		t.Fatalf("after deleting: %+v", k)
	}
	if stored, _ := s.JudgeKit(context.Background(), acc.ID); stored.Address != nil {
		t.Fatal("deleted address still stored")
	}
}
