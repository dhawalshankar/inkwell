package twitch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClient(t *testing.T) {
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			r.ParseForm()
			form = r.PostForm
			w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":60}`))
		case "/helix/channels":
			http.Error(w, `{"error":"Bad Request","status":400,"message":"title too long"}`, http.StatusBadRequest)
		case "/helix/users":
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	c := &Client{ClientID: "cid", ClientSecret: "sec", AuthBase: srv.URL, APIBase: srv.URL}
	ctx, now := context.Background(), time.Date(2026, 11, 16, 18, 0, 0, 0, time.UTC)

	tok, err := c.Refresh(ctx, "r1", now)
	if err != nil || tok.Access != "a2" || tok.Refresh != "r2" || !tok.ExpiresAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("refresh = %+v, %v", tok, err)
	}
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "r1" || form.Get("client_secret") != "sec" {
		t.Fatalf("refresh form %v", form)
	}
	var apiErr *APIError
	if err := c.SetTitle(ctx, "a2", "1", "x"); !errors.As(err, &apiErr) || apiErr.Status != 400 || apiErr.Message != "title too long" {
		t.Fatalf("set title: %v", err)
	}
	if _, err := c.UserByLogin(ctx, "a2", "friend"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("user: %v", err)
	}
	u := c.AuthorizeURL("https://liga.example/api/twitch/callback", "st")
	if !strings.HasPrefix(u, srv.URL+"/oauth2/authorize?") || !strings.Contains(u, "state=st") {
		t.Fatalf("authorize %s", u)
	}
	if !strings.HasPrefix((&Client{}).AuthorizeURL("x", "y"), "https://id.twitch.tv/oauth2/authorize?") {
		t.Fatal("default auth base")
	}
}
