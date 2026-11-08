package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type chatJSONResponse struct {
	CanWrite bool `json:"canWrite"`
	Messages []struct {
		ID     int64  `json:"id"`
		Body   string `json:"body"`
		Mine   bool   `json:"mine"`
		Author struct {
			Name *string `json:"name"`
			Team *struct {
				Slug string `json:"slug"`
			} `json:"team"`
		} `json:"author"`
	} `json:"messages"`
}

func TestManagerChat(t *testing.T) {
	a, s, crows, bears := scheduleLeague(t)
	_, admin := loggedIn(t, s, "admin@example.org", "admin")
	adminC := []string{"Cookie", cookie + "=" + admin}
	crowsChat, bearsChat := "/api/manager/team/crows/matches/20/chat", "/api/manager/team/bears/matches/20/chat"

	for _, body := range []string{`{"body":"   "}`, `{"body":"` + strings.Repeat("ä", 2001) + `"}`} {
		rec := post(t, a, crowsChat, body, crows...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"body"`) {
			t.Fatalf("%s", rec.Body)
		}
	}
	rec := post(t, a, crowsChat, `{"body":" Passt der 3.12.? "}`, crows...)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"body":"Passt der 3.12.?"`) || !strings.Contains(rec.Body.String(), `"mine":true`) {
		t.Fatalf("posted = %s", rec.Body)
	}
	wantStatus(t, post(t, a, bearsChat, `{"body":"Ja"}`, bears...), http.StatusOK, "")
	wantStatus(t, post(t, a, bearsChat, `{"body":"Ich schau zu"}`, adminC...), http.StatusOK, "")

	all := decode[chatJSONResponse](t, get(t, a, bearsChat, bears...).Body.Bytes())
	if !all.CanWrite || len(all.Messages) != 3 || all.Messages[0].Mine || !all.Messages[1].Mine ||
		all.Messages[0].Author.Team == nil || all.Messages[0].Author.Team.Slug != "crows" || all.Messages[2].Author.Team != nil ||
		*all.Messages[0].Author.Name != "Name crows@example.org" {
		t.Fatalf("chat = %+v", all)
	}
	first := strconv.FormatInt(all.Messages[0].ID, 10)
	if after := decode[chatJSONResponse](t, get(t, a, crowsChat+"?after="+first, crows...).Body.Bytes()); len(after.Messages) != 2 || after.Messages[0].Body != "Ja" {
		t.Fatalf("after = %+v", after)
	}
	wantStatus(t, get(t, a, crowsChat+"?after=x", crows...), http.StatusBadRequest, "bad_request")

	wantStatus(t, post(t, a, crowsChat+"/"+first+"/delete", `{}`, crows...), http.StatusForbidden, "forbidden")
	for _, id := range []string{"999", "x", "99999999999999999999"} {
		wantStatus(t, post(t, a, crowsChat+"/"+id+"/delete", `{}`, adminC...), http.StatusNotFound, "not_found")
	}
	wantStatus(t, post(t, a, crowsChat+"/"+first+"/delete", `{}`, adminC...), http.StatusNoContent, "")
	if left := decode[chatJSONResponse](t, get(t, a, crowsChat, crows...).Body.Bytes()); len(left.Messages) != 2 {
		t.Fatalf("left = %+v", left)
	}

	exec(t, s, "UPDATE matches SET has_result = 1 WHERE id = 20")
	if closed := decode[chatJSONResponse](t, get(t, a, crowsChat, crows...).Body.Bytes()); closed.CanWrite {
		t.Fatal("chat open after the result")
	}
	wantStatus(t, post(t, a, crowsChat, `{"body":"Noch was"}`, crows...), http.StatusConflict, "conflict")
}
