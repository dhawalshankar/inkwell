package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func communityAdmin(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := seeded(t)
	_, session := loggedIn(t, s, "kim@example.org", "admin")
	return a, []string{"Cookie", cookie + "=" + session}
}

func TestAdminCommunityOnlyForAdmins(t *testing.T) {
	a, s := seeded(t)
	_, judge := loggedIn(t, s, "jo@example.org", "judge")
	for _, path := range []string{"/api/admin/community", "/api/admin/community/events/1", "/api/admin/calendar-events"} {
		wantStatus(t, get(t, a, path), http.StatusUnauthorized, "unauthorized")
		wantStatus(t, get(t, a, path, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	}
	for _, path := range []string{"/api/admin/community/stores", "/api/admin/community/stores/1", "/api/admin/community/stores/1/delete",
		"/api/admin/community/events", "/api/admin/community/events/1", "/api/admin/community/events/1/delete",
		"/api/admin/community/events/1/results", "/api/admin/community/players/1", "/api/admin/community/players/1/erase",
		"/api/admin/calendar-events", "/api/admin/calendar-events/1", "/api/admin/calendar-events/1/delete"} {
		wantStatus(t, post(t, a, path, `{}`), http.StatusUnauthorized, "unauthorized")
		wantStatus(t, post(t, a, path, `{}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	}
}

type adminCommunityResp struct {
	Stores []struct {
		ID     int64    `json:"id"`
		Name   string   `json:"name"`
		Lat    *float64 `json:"lat"`
		Events int      `json:"events"`
	} `json:"stores"`
	Events []struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Results int    `json:"results"`
	} `json:"events"`
	Players []struct {
		ID     int64        `json:"id"`
		Name   string       `json:"name"`
		Player *teamRefJSON `json:"player"`
		Erased bool         `json:"erased"`
		Events int          `json:"events"`
	} `json:"players"`
}

func TestAdminCommunityStoresAndEvents(t *testing.T) {
	a, c := communityAdmin(t)
	list := decode[adminCommunityResp](t, get(t, a, "/api/admin/community", c...).Body.Bytes())
	if len(list.Stores) != 4 || len(list.Events) != 10 || len(list.Players) != 8 || list.Stores[0].Events != 4 || list.Events[0].ID != 10 || list.Events[9].Results != 5 {
		t.Fatalf("list = %+v", list)
	}

	for _, tc := range []struct{ body, field string }{
		{`{"name":"","city":"Bonn"}`, "name"},
		{`{"name":"Laden","city":""}`, "city"},
		{`{"name":"Laden","city":"Bonn","lat":50.7}`, "lng"},
		{`{"name":"Laden","city":"Bonn","lat":95,"lng":7}`, "lat"},
		{`{"name":"Laden","city":"Bonn","website":"http://laden.example"}`, "website"},
	} {
		rec := post(t, a, "/api/admin/community/stores", tc.body, c...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Errorf("%s: %s", tc.body, rec.Body)
		}
	}
	rec := post(t, a, "/api/admin/community/stores", `{"name":" Neuer Laden ","city":"Bonn","state":"NRW","lat":50.73,"lng":7.1,"website":"https://laden.example"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	list = decode[adminCommunityResp](t, rec.Body.Bytes())
	added := list.Stores[len(list.Stores)-1]
	if added.Name != "Neuer Laden" || *added.Lat != 50.73 {
		t.Fatalf("added = %+v", added)
	}

	for _, tc := range []struct{ body, field string }{
		{fmt.Sprintf(`{"storeId":%d,"name":"x","startsAt":"bald","category":"locals"}`, added.ID), "startsAt"},
		{fmt.Sprintf(`{"storeId":%d,"name":"x","startsAt":"2027-01-02T15:00:00Z","category":"riesig"}`, added.ID), "category"},
		{`{"storeId":99,"name":"x","startsAt":"2027-01-02T15:00:00Z","category":"locals"}`, "storeId"},
	} {
		rec := post(t, a, "/api/admin/community/events", tc.body, c...)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Errorf("%s: %d %s", tc.body, rec.Code, rec.Body)
		}
	}
	rec = post(t, a, "/api/admin/community/events", fmt.Sprintf(`{"storeId":%d,"name":"Eröffnung","startsAt":"2027-01-02T16:00","category":"locals","counted":true,"capacity":16}`, added.ID), c...)
	wantStatus(t, rec, http.StatusOK, "")
	list = decode[adminCommunityResp](t, rec.Body.Bytes())
	var evID int64
	for _, e := range list.Events {
		if e.Name == "Eröffnung" {
			evID = e.ID
		}
	}
	if evID == 0 {
		t.Fatal("event not listed")
	}
	if !strings.Contains(rec.Body.String(), `"startsAt":"2027-01-02T15:00:00Z"`) {
		t.Fatal("a local time is German time")
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/community/stores/%d/delete", added.ID), `{}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/community/events/%d/delete", evID), `{}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/community/stores/%d/delete", added.ID), `{}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/community/stores/99", `{"name":"x","city":"y"}`, c...), http.StatusNotFound, "not_found")
}

func TestAdminCommunityResults(t *testing.T) {
	a, c := communityAdmin(t)
	rec := get(t, a, "/api/admin/community/events/3", c...)
	wantStatus(t, rec, http.StatusOK, "")
	detail := decode[struct {
		Event struct {
			Name string `json:"name"`
		} `json:"event"`
		Results []struct {
			Name   string `json:"name"`
			Place  int    `json:"place"`
			Points *int   `json:"points"`
		} `json:"results"`
	}](t, rec.Body.Bytes())
	if detail.Event.Name != "Set-Meisterschaft Herbst" || len(detail.Results) != 7 || detail.Results[0].Name != "Mira K." {
		t.Fatalf("detail = %+v", detail)
	}

	for _, bad := range []struct{ body, field string }{
		{`{"results":[{"name":"","place":1}]}`, "results.0.name"},
		{`{"results":[{"name":"A","place":0}]}`, "results.0.place"},
		{`{"results":[{"name":"A","place":1,"wins":-1}]}`, "results.0.wins"},
		{`{"results":[{"name":"A","place":1},{"name":" a ","place":2}]}`, "results.1.name"},
	} {
		rec := post(t, a, "/api/admin/community/events/6/results", bad.body, c...)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"field":"`+bad.field+`"`) {
			t.Errorf("%s: %d %s", bad.body, rec.Code, rec.Body)
		}
	}
	rec = post(t, a, "/api/admin/community/events/6/results", `{"results":[{"name":"Lumen","place":1,"wins":2},{"name":"Ganz Neu","place":2,"losses":2,"points":0}]}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if body := rec.Body.String(); !strings.Contains(body, `"name":"Ganz Neu"`) || !strings.Contains(body, `"name":"Lumen"`) {
		t.Fatalf("saved = %s", body)
	}
	list := decode[adminCommunityResp](t, get(t, a, "/api/admin/community", c...).Body.Bytes())
	if len(list.Players) != 9 {
		t.Fatalf("players = %d", len(list.Players))
	}
	wantStatus(t, post(t, a, "/api/admin/community/events/99/results", `{"results":[]}`, c...), http.StatusNotFound, "not_found")
}

func TestAdminCommunityPlayers(t *testing.T) {
	a, c := communityAdmin(t)
	rec := post(t, a, "/api/admin/community/players/1", `{"name":"Mira K.","player":"rieke-huber"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	list := decode[adminCommunityResp](t, rec.Body.Bytes())
	if p := list.Players[0]; p.Player == nil || p.Player.Slug != "rieke-huber" || p.Player.Name != "Rieke Huber" || p.Events != 4 {
		t.Fatalf("linked = %+v", p)
	}
	wantStatus(t, post(t, a, "/api/admin/community/players/2", `{"name":"Lumen","player":"rieke-huber"}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/community/players/2", `{"name":"Lumen","player":"niemand"}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/community/players/2", `{"name":"pixelfuchs","player":null}`, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/community/players/2", `{"name":"","player":null}`, c...), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/admin/community/players/99", `{"name":"x","player":null}`, c...), http.StatusNotFound, "not_found")

	rec = post(t, a, "/api/admin/community/players/3/erase", `{}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if p := decode[adminCommunityResp](t, rec.Body.Bytes()).Players[2]; !p.Erased || p.Name != "Gelöschte Person" {
		t.Fatalf("erased = %+v", p)
	}
	wantStatus(t, post(t, a, "/api/admin/community/players/3/erase", `{}`, c...), http.StatusConflict, "conflict")
	if body := get(t, a, "/api/admin/audit?logins=0", c...).Body.String(); strings.Contains(body, "Pixelfuchs") {
		t.Fatal("the audit log names the erased player")
	}
}

func TestAdminCalendarEntries(t *testing.T) {
	a, c := communityAdmin(t)
	rec := get(t, a, "/api/admin/calendar-events", c...)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"title":"Winterpause"`) {
		t.Fatal(rec.Body)
	}
	for _, tc := range []struct{ body, field string }{
		{`{"title":"","startsOn":"2027-01-01","kind":"league"}`, "title"},
		{`{"title":"x","startsOn":"1.1.2027","kind":"league"}`, "startsOn"},
		{`{"title":"x","startsOn":"2027-01-02","endsOn":"2027-01-01","kind":"league"}`, "endsOn"},
		{`{"title":"x","startsOn":"2027-01-02","kind":"party"}`, "kind"},
		{`{"title":"x","startsOn":"2027-01-02","kind":"league","url":"javascript:alert(1)"}`, "url"},
	} {
		rec := post(t, a, "/api/admin/calendar-events", tc.body, c...)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Errorf("%s: %d %s", tc.body, rec.Code, rec.Body)
		}
	}
	rec = post(t, a, "/api/admin/calendar-events", `{"title":"Playoffs","startsOn":"2026-12-12","kind":"league","url":"/tabelle"}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	entries := decode[struct {
		Entries []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		} `json:"entries"`
	}](t, rec.Body.Bytes())
	if len(entries.Entries) != 4 || entries.Entries[0].Title != "Playoffs" {
		t.Fatalf("entries = %+v", entries)
	}
	id := entries.Entries[0].ID
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/calendar-events/%d", id), `{"title":"Playoffs","startsOn":"2026-12-13","kind":"league"}`, c...), http.StatusOK, "")
	if !strings.Contains(get(t, a, "/api/public/calendar-events").Body.String(), `"date":"2026-12-13"`) {
		t.Fatal("the change isn't public")
	}
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/calendar-events/%d/delete", id), `{}`, c...), http.StatusOK, "")
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/calendar-events/%d/delete", id), `{}`, c...), http.StatusNotFound, "not_found")
}

func TestCalendarLink(t *testing.T) {
	for s, want := range map[string]bool{
		"/tabelle": true, "https://example.org/x": true,
		"//evil.example": false, "/\t/evil.example": false, "/x\r\nURL:https://evil.example": false, "/a b": false,
		"/a\\b": false, "/x\x7f": false, "http://example.org": false,
	} {
		if got := calendarLink(s); got != want {
			t.Errorf("calendarLink(%q) = %v, want %v", s, got, want)
		}
	}
}
