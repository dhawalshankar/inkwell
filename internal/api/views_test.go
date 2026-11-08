package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"inkwell/internal/store"
)

const browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

func TestViewPath(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"/", "/"},
		{"/tabelle", "/tabelle"},
		{"/Tabelle/", "/tabelle"},
		{"/tabelle?division=2", "/tabelle"},
		{"/team/soot-crows#kader", "/team/soot-crows"},
		{"/match/12", "/match/12"},
		{"/player/anton-w", "/player/anton-w"},
		{"//tabelle", "/tabelle"},
		{"", ""},
		{"tabelle", ""},
		{"/api/teams", ""},
		{"/media/teams/crows", ""},
		{"/assets/app.js", ""},
		{"/admin", ""},
		{"/admin/postfach", ""},
		{"/konto", ""},
		{"/login", ""},
		{"/passwort-reset", ""},
		{"/account-signup", ""},
		{"/roster/abc123", ""},
		{"/manager-signup/abc", ""},
		{"/caster/abc", ""},
		{"/judge-test/abc", ""},
		{"/overlay/scoreboard", ""},
		{"/r/abc", ""},
		{"/rueckblick", "/rueckblick"},
		{"/regelwerk", "/regelwerk"},
		{"/wp-login.php", ""},
		{"/a/b/c/d", ""},
		{"/team/" + string(make([]byte, 200)), ""},
		{"/spieler/ä", ""},
	} {
		if got, ok := viewPath(tc.in); got != tc.want || ok != (tc.want != "") {
			t.Errorf("viewPath(%q) = %q, %v; want %q", tc.in, got, ok, tc.want)
		}
	}
}

func TestHumanView(t *testing.T) {
	for _, tc := range []struct {
		header []string
		want   bool
	}{
		{[]string{"User-Agent", browserUA}, true},
		{[]string{}, false},
		{[]string{"User-Agent", "Googlebot/2.1 (+http://www.google.com/bot.html)"}, false},
		{[]string{"User-Agent", "Mozilla/5.0 (compatible; bingbot/2.0)"}, false},
		{[]string{"User-Agent", "Baiduspider"}, false},
		{[]string{"User-Agent", "Mozilla/5.0 (compatible; Yahoo! Slurp)"}, false},
		{[]string{"User-Agent", "AhrefsCrawler"}, false},
		{[]string{"User-Agent", "WhatsApp link Preview"}, false},
		{[]string{"User-Agent", browserUA, "Sec-Purpose", "prefetch"}, false},
		{[]string{"User-Agent", browserUA, "Sec-Purpose", "prefetch;prerender"}, false},
		{[]string{"User-Agent", browserUA, "Purpose", "prefetch"}, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for i := 0; i+1 < len(tc.header); i += 2 {
			r.Header.Set(tc.header[i], tc.header[i+1])
		}
		if got := humanView(r); got != tc.want {
			t.Errorf("humanView(%v) = %v, want %v", tc.header, got, tc.want)
		}
	}
}

func TestViewsBufferUntilFlush(t *testing.T) {
	_, s := newTestAPI(t)
	ctx := context.Background()
	v := NewViews(s)
	day := time.Date(2026, 11, 8, 12, 0, 0, 0, time.Local)
	v.now = func() time.Time { return day }
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("User-Agent", browserUA)
	for _, p := range []string{"/tabelle", "/tabelle?division=1", "/admin", "/team/crows"} {
		v.Count(r, p)
	}
	r.Header.Set("User-Agent", "Googlebot")
	v.Count(r, "/tabelle")

	if top, _ := s.TopPaths(ctx, "2026-11-08", "2026-11-08", 10); len(top) != 0 {
		t.Fatalf("written before the flush: %v", top)
	}
	if err := v.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if err := v.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	top, _ := s.TopPaths(ctx, "2026-11-08", "2026-11-08", 10)
	if fmt.Sprint(top) != "[{/tabelle 2} {/team/crows 1}]" {
		t.Fatalf("top = %v", top)
	}
}

func TestViewsCapPathsInMemory(t *testing.T) {
	_, s := newTestAPI(t)
	v := NewViews(s)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("User-Agent", browserUA)
	for i := range maxViewPaths + 3 {
		v.Count(r, fmt.Sprintf("/team/t%d", i))
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, paths := range v.counts {
		if len(paths) != maxViewPaths+1 || paths[store.OtherPaths] != 3 {
			t.Fatalf("%d paths in memory, %d others", len(paths), paths[store.OtherPaths])
		}
	}
}

func TestViewBeacon(t *testing.T) {
	a, s := newTestAPI(t)
	ctx := context.Background()
	a.WithViews(a.views, func(r *http.Request, p string) (string, bool) { return p, p == "/kalender" || p == "/news" })
	ua := []string{"User-Agent", browserUA}
	wantStatus(t, post(t, a, "/api/public/view", `{"path":"/Kalender?x=1"}`, ua...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, "/api/public/view", `{"path":"/irgendwas"}`, ua...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, "/api/public/view", `{"path":"/konto"}`, ua...), http.StatusNoContent, "")
	wantStatus(t, post(t, a, "/api/public/view", `{"path":"/kalender"}`, "User-Agent", "SomeBot"), http.StatusNoContent, "")
	wantStatus(t, post(t, a, "/api/public/view", `{"path":"/kalender"}`, append(ua, "Sec-Fetch-Site", "cross-site")...), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/public/view", `nope`, ua...), http.StatusBadRequest, "bad_request")
	for range viewsPerAddr {
		post(t, a, "/api/public/view", `{"path":"/news"}`, ua...)
	}
	if err := a.views.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format(time.DateOnly)
	top, _ := s.TopPaths(ctx, today, today, 10)
	// The rate limit lets the address count viewsPerAddr views in all, unknown
	// pages included.
	if fmt.Sprint(top) != fmt.Sprintf("[{/news %d} {/kalender 1}]", viewsPerAddr-2) {
		t.Fatalf("top = %v", top)
	}
	if rec := post(t, a, "/api/public/view", `{"path":"/news"}`, ua...); rec.Code != http.StatusNoContent {
		t.Fatalf("over the limit: %d", rec.Code)
	}
}
