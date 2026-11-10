package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func contentAdmin(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	exec(t, s, `INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 3', '2026-09-01', 1)`)
	return a, []string{"Cookie", cookie + "=" + session}
}

func TestAdminContentOnlyForAdmins(t *testing.T) {
	a, s := newTestAPI(t)
	_, judge := loggedIn(t, s, "judge@example.org", "judge")
	for _, path := range []string{"/api/admin/pages", "/api/admin/pages/regelwerk", "/api/admin/news"} {
		wantStatus(t, get(t, a, path), http.StatusUnauthorized, "unauthorized")
		wantStatus(t, get(t, a, path, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	}
	wantStatus(t, post(t, a, "/api/admin/pages/regelwerk", `{"title":"x","body":"y"}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/admin/news", `{}`, "Cookie", cookie+"="+judge), http.StatusForbidden, "forbidden")
}

func TestAdminPages(t *testing.T) {
	a, c := contentAdmin(t)

	list := decode[struct{ Pages []adminPageJSON }](t, get(t, a, "/api/admin/pages", c...).Body.Bytes())
	if len(list.Pages) != 8 || list.Pages[0].Slug != "regelwerk" || list.Pages[0].UpdatedAt != nil || list.Pages[0].UpdatedBy != nil {
		t.Fatalf("pages = %+v", list.Pages)
	}

	body := "## Regeln\n\nÄÖÜ"
	rec := post(t, a, "/api/admin/pages/regelwerk", fmt.Sprintf(`{"title":" Regeln ","body":%q}`, body), c...)
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[adminPageDetailJSON](t, rec.Body.Bytes())
	if got.Title != "Regeln" || got.Body != body || got.BodyLength != 14 || got.UpdatedAt == nil || got.UpdatedBy == nil || *got.UpdatedBy == "" {
		t.Fatalf("updated = %+v", got)
	}
	if one := decode[adminPageDetailJSON](t, get(t, a, "/api/admin/pages/regelwerk", c...).Body.Bytes()); one.Body != body {
		t.Fatalf("detail = %+v", one)
	}
	if pub := getJSON[pageResponse](t, a, "/api/public/page/regelwerk"); pub.Body != body || pub.Title != "Regeln" {
		t.Fatalf("public = %+v", pub)
	}

	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	e := audit.Entries[0]
	if e.Action != "page.update" || *e.Target != "regelwerk" || strings.Contains(string(e.Detail), "Regeln\\n") ||
		string(e.Detail) != `{"body":{"changed":true,"length":14},"title":{"from":"Regelwerk","to":"Regeln"}}` {
		t.Fatalf("audit = %s %s", e.Action, e.Detail)
	}

	// Saving the same text again changes and audits nothing.
	post(t, a, "/api/admin/pages/regelwerk", fmt.Sprintf(`{"title":"Regeln","body":%q}`, body), c...)
	if n := sqlString(t, a.store, `SELECT count(*) FROM audit_log WHERE action = 'page.update'`); n != "1" {
		t.Fatalf("audit entries = %s", n)
	}

	wantStatus(t, post(t, a, "/api/admin/pages/nope", `{"title":"x","body":""}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, a, "/api/admin/pages/nope", c...), http.StatusNotFound, "not_found")
	for _, bad := range []string{
		`{"body":""}`,
		`{"title":"x"}`,
		`{"title":"  ","body":""}`,
		fmt.Sprintf(`{"title":%q,"body":""}`, strings.Repeat("a", 81)),
		fmt.Sprintf(`{"title":"x","body":%q}`, strings.Repeat("ä", 100_001)),
	} {
		wantStatus(t, post(t, a, "/api/admin/pages/regelwerk", bad, c...), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, post(t, a, "/api/admin/pages/regelwerk", fmt.Sprintf(`{"title":"x","body":%q}`, strings.Repeat("ä", 100_000)), c...), http.StatusOK, "")
}

func TestAdminNewsLifecycle(t *testing.T) {
	a, c := contentAdmin(t)
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	past := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)

	mk := func(body string) adminNewsJSON {
		rec := post(t, a, "/api/admin/news", body, c...)
		wantStatus(t, rec, http.StatusOK, "")
		return decode[adminNewsJSON](t, rec.Body.Bytes())
	}
	draft := mk(`{"title":"Entwurf","slug":"entwurf","body":"geheim","season":null,"publishedAt":null,"pinned":false}`)
	later := mk(fmt.Sprintf(`{"title":"Später","slug":"spaeter","body":"bald","season":1,"publishedAt":%q,"pinned":true}`, future))
	live := mk(fmt.Sprintf(`{"title":"Jetzt","slug":"jetzt","body":"da","publishedAt":%q}`, past))
	if draft.State != "draft" || later.State != "scheduled" || live.State != "published" || later.Season == nil || !later.Pinned {
		t.Fatalf("created = %+v %+v %+v", draft, later, live)
	}

	list := decode[struct {
		Posts   []adminNewsJSON
		Seasons []struct{ ID int64 }
	}](t, get(t, a, "/api/admin/news", c...).Body.Bytes())
	if len(list.Posts) != 3 || len(list.Seasons) != 1 || list.Posts[0].Slug != "spaeter" || list.Posts[2].Slug != "jetzt" && list.Posts[2].Slug != "entwurf" {
		t.Fatalf("list = %+v", list)
	}

	// Only the published, reached post is public, in the list and on its own.
	pub := getJSON[newsResponse](t, a, "/api/public/news?season=1")
	if postSlugs(pub) != "jetzt" {
		t.Fatalf("public posts = %s", postSlugs(pub))
	}
	one := getJSON[newsPostResponse](t, a, "/api/public/news/jetzt")
	if one.Title != "Jetzt" || one.Body != "da" || one.Season != nil || one.SeasonName != nil || one.PublishedAt != past {
		t.Fatalf("single post = %+v", one)
	}
	wantStatus(t, get(t, a, "/api/public/news/entwurf"), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, a, "/api/public/news/spaeter"), http.StatusNotFound, "not_found")
	wantStatus(t, get(t, a, "/api/public/news/gibtsnicht"), http.StatusNotFound, "not_found")

	// Publishing the draft makes it public; a local German time is read as Berlin time.
	rec := post(t, a, fmt.Sprintf("/api/admin/news/%d", draft.ID), fmt.Sprintf(`{"title":"Entwurf","slug":"entwurf","body":"jetzt öffentlich","publishedAt":%q}`, past), c...)
	wantStatus(t, rec, http.StatusOK, "")
	wantStatus(t, get(t, a, "/api/public/news/entwurf"), http.StatusOK, "")
	rec = post(t, a, fmt.Sprintf("/api/admin/news/%d", later.ID), `{"title":"Später","slug":"spaeter","body":"bald","season":1,"publishedAt":"2099-07-01T18:30","pinned":true}`, c...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[adminNewsJSON](t, rec.Body.Bytes()); *got.PublishedAt != "2099-07-01T16:30:00Z" || got.State != "scheduled" || got.UpdatedAt == nil {
		t.Fatalf("scheduled = %+v", got)
	}

	// Audit: the update names what changed and, for the body, only its length.
	audit := decode[auditResponse](t, get(t, a, "/api/admin/audit?logins=0", c...).Body.Bytes())
	var update string
	for _, e := range audit.Entries {
		if e.Action == "news.update" && *e.Target == "Später" {
			update = string(e.Detail)
		}
		if strings.Contains(string(e.Detail), "öffentlich") || strings.Contains(string(e.Detail), "geheim") {
			t.Fatalf("audit has body text: %s", e.Detail)
		}
	}
	if update != `{"from":{"publishedAt":"`+future+`"},"to":{"publishedAt":"2099-07-01T16:30:00Z"}}` {
		t.Fatalf("update audit = %s", update)
	}
	if n := sqlString(t, a.store, `SELECT count(*) FROM audit_log WHERE action = 'news.create'`); n != "3" {
		t.Fatalf("create entries = %s", n)
	}

	// Saving without changes writes nothing.
	post(t, a, fmt.Sprintf("/api/admin/news/%d", live.ID), fmt.Sprintf(`{"title":"Jetzt","slug":"jetzt","body":"da","publishedAt":%q}`, past), c...)
	if n := sqlString(t, a.store, `SELECT count(*) FROM audit_log WHERE action = 'news.update' AND target = 'Jetzt'`); n != "0" {
		t.Fatalf("no-op update audited: %s", n)
	}

	wantStatus(t, post(t, a, "/api/admin/news/999", `{"title":"x","slug":"x","body":""}`, c...), http.StatusNotFound, "not_found")
	wantStatus(t, post(t, a, "/api/admin/news/999/delete", `{}`, c...), http.StatusNotFound, "not_found")
	if rec := post(t, a, fmt.Sprintf("/api/admin/news/%d/delete", live.ID), `{}`, c...); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, get(t, a, "/api/public/news/jetzt"), http.StatusNotFound, "not_found")
	if n := sqlString(t, a.store, `SELECT count(*) FROM audit_log WHERE action = 'news.delete' AND target = 'Jetzt'`); n != "1" {
		t.Fatalf("delete entries = %s", n)
	}
}

func TestAdminNewsValidation(t *testing.T) {
	a, c := contentAdmin(t)
	const ok = `{"title":"Titel","slug":"titel","body":"x","season":1,"publishedAt":null,"pinned":false}`
	wantStatus(t, post(t, a, "/api/admin/news", ok, c...), http.StatusOK, "")

	for name, body := range map[string]string{
		"no title":     strings.Replace(ok, `"title":"Titel",`, ``, 1),
		"empty title":  strings.Replace(ok, `"Titel"`, `" "`, 1),
		"long title":   strings.Replace(ok, `"Titel"`, `"`+strings.Repeat("a", 121)+`"`, 1),
		"upper slug":   strings.Replace(ok, `"titel"`, `"Titel"`, 1),
		"umlaut slug":  strings.Replace(ok, `"titel"`, `"tütel"`, 1),
		"double dash":  strings.Replace(ok, `"titel"`, `"ti--tel"`, 1),
		"empty slug":   strings.Replace(ok, `"titel"`, `""`, 1),
		"long body":    strings.Replace(ok, `"x"`, `"`+strings.Repeat("a", 100_001)+`"`, 1),
		"bad time":     strings.Replace(ok, `"publishedAt":null`, `"publishedAt":"morgen"`, 1),
		"time no zone": strings.Replace(ok, `"publishedAt":null`, `"publishedAt":"2026-11-10 18:00"`, 1),
	} {
		if rec := post(t, a, "/api/admin/news", body, c...); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}

	// A taken slug is a conflict on the slug field; the same post may keep its own.
	rec := post(t, a, "/api/admin/news", strings.Replace(ok, `"Titel"`, `"Anderer"`, 1), c...)
	wantStatus(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), `"slug"`) {
		t.Fatalf("conflict body = %s", rec.Body)
	}
	other := decode[adminNewsJSON](t, post(t, a, "/api/admin/news", strings.Replace(strings.Replace(ok, `"Titel"`, `"Anderer"`, 1), `"titel"`, `"anderer"`, 1), c...).Body.Bytes())
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/news/%d", other.ID), ok, c...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, fmt.Sprintf("/api/admin/news/%d", other.ID), strings.Replace(ok, `"titel"`, `"anderer"`, 1), c...), http.StatusOK, "")

	// An unknown season is refused.
	wantStatus(t, post(t, a, "/api/admin/news", strings.Replace(strings.Replace(ok, `"season":1`, `"season":9`, 1), `"titel"`, `"neu"`, 1), c...), http.StatusNotFound, "not_found")
}

func TestNewsExcerpt(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "Neuigkeiten aus der Lorcana-Teamliga."},
		{"## Titel\n\nDer **erste** Absatz\nüber zwei Zeilen.\n\nZweiter.", "Der erste Absatz über zwei Zeilen."},
		{strings.Repeat("a", 200), strings.Repeat("a", 157) + "…"},
	} {
		if got := newsExcerpt(tc.in); got != tc.want {
			t.Errorf("newsExcerpt(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNewsTitle(t *testing.T) {
	a, s := newTestAPI(t)
	exec(t, s, `INSERT INTO news (slug, title, body, published_at) VALUES
		('da', 'Da', 'Erster Satz.', '2025-01-01T00:00:00Z'), ('entwurf', 'Entwurf', 'x', NULL), ('spaeter', 'Später', 'x', '2099-01-01T00:00:00Z')`)
	r := httptest.NewRequest(http.MethodGet, "/news/da", nil)
	if title, desc, ok, err := a.NewsTitle(r, "da"); err != nil || !ok || title != "Da" || desc != "Erster Satz." {
		t.Errorf("NewsTitle(da) = %q %q %v %v", title, desc, ok, err)
	}
	for _, slug := range []string{"entwurf", "spaeter", "nope"} {
		if _, _, ok, err := a.NewsTitle(r, slug); err != nil || ok {
			t.Errorf("NewsTitle(%s) = %v %v", slug, ok, err)
		}
	}
}
