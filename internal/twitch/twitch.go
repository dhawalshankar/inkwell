// Package twitch is the little of Twitch's OAuth and Helix APIs the league
// uses on its own channels: connect a channel, set the stream title, run a
// commercial and start a raid.
package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	AuthURL = "https://id.twitch.tv"
	APIURL  = "https://api.twitch.tv"
)

var Scopes = []string{"channel:manage:broadcast", "channel:edit:commercial", "channel:manage:raids"}

// ErrUnauthorized: Twitch refused the token (expired or revoked).
var ErrUnauthorized = errors.New("twitch: token refused")

// ErrNoUser: no Twitch channel has that login.
var ErrNoUser = errors.New("twitch: no such user")

// APIError is any other refusal. Message is Twitch's own (English), which
// never holds a token.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("twitch: %d %s", e.Status, e.Message) }

type Client struct {
	ClientID, ClientSecret string
	// Base URLs without a trailing slash; empty: Twitch's own.
	AuthBase, APIBase string
	HTTP              *http.Client
}

type Token struct {
	Access    string    `json:"access"`
	Refresh   string    `json:"refresh"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type User struct {
	ID, Login string
}

func (c *Client) authBase() string {
	if c.AuthBase != "" {
		return c.AuthBase
	}
	return AuthURL
}

func (c *Client) apiBase() string {
	if c.APIBase != "" {
		return c.APIBase
	}
	return APIURL
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// AuthorizeURL is where an admin grants the league's scopes on a channel.
// force_verify lets them pick another Twitch account than the one logged in.
func (c *Client) AuthorizeURL(redirectURI, state string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {c.ClientID},
		"redirect_uri":  {redirectURI},
		"scope":         {strings.Join(Scopes, " ")},
		"state":         {state},
		"force_verify":  {"true"},
	}
	return c.authBase() + "/oauth2/authorize?" + q.Encode()
}

func (c *Client) Exchange(ctx context.Context, code, redirectURI string, now time.Time) (Token, error) {
	return c.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}}, now)
}

func (c *Client) Refresh(ctx context.Context, refresh string, now time.Time) (Token, error) {
	return c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}, now)
}

func (c *Client) token(ctx context.Context, form url.Values, now time.Time) (Token, error) {
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authBase()+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := c.do(req, &resp); err != nil {
		return Token{}, err
	}
	if resp.AccessToken == "" {
		return Token{}, &APIError{Status: http.StatusBadGateway, Message: "no access token"}
	}
	return Token{resp.AccessToken, resp.RefreshToken, now.Add(time.Duration(resp.ExpiresIn) * time.Second)}, nil
}

// Validate names the channel a token belongs to.
func (c *Client) Validate(ctx context.Context, access string) (User, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.authBase()+"/oauth2/validate", nil)
	if err != nil {
		return User{}, err
	}
	req.Header.Set("Authorization", "OAuth "+access)
	var resp struct {
		UserID string `json:"user_id"`
		Login  string `json:"login"`
	}
	if err := c.do(req, &resp); err != nil {
		return User{}, err
	}
	return User{resp.UserID, resp.Login}, nil
}

func (c *Client) helix(ctx context.Context, method, path string, query url.Values, body any, access string, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	u := c.apiBase() + "/helix" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Client-Id", c.ClientID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	res, err := c.client().Do(req)
	if err != nil {
		// The URL holds no token, but drop it anyway: url.Error repeats it.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("twitch: %s %s: %w", req.Method, req.URL.Path, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if res.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		return &APIError{Status: res.StatusCode, Message: e.Message}
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}

func (c *Client) SetTitle(ctx context.Context, access, broadcasterID, title string) error {
	return c.helix(ctx, http.MethodPatch, "/channels", url.Values{"broadcaster_id": {broadcasterID}},
		map[string]string{"title": title}, access, nil)
}

// StartCommercial runs an ad break of length seconds; retryAfter is when the
// next one can start.
func (c *Client) StartCommercial(ctx context.Context, access, broadcasterID string, length int) (retryAfter int, err error) {
	var resp struct {
		Data []struct {
			RetryAfter int `json:"retry_after"`
		} `json:"data"`
	}
	err = c.helix(ctx, http.MethodPost, "/channels/commercial", nil,
		map[string]any{"broadcaster_id": broadcasterID, "length": length}, access, &resp)
	if err != nil {
		return 0, err
	}
	if len(resp.Data) > 0 {
		retryAfter = resp.Data[0].RetryAfter
	}
	return retryAfter, nil
}

func (c *Client) UserByLogin(ctx context.Context, access, login string) (User, error) {
	var resp struct {
		Data []struct {
			ID    string `json:"id"`
			Login string `json:"login"`
		} `json:"data"`
	}
	if err := c.helix(ctx, http.MethodGet, "/users", url.Values{"login": {login}}, nil, access, &resp); err != nil {
		return User{}, err
	}
	if len(resp.Data) == 0 {
		return User{}, ErrNoUser
	}
	return User{resp.Data[0].ID, resp.Data[0].Login}, nil
}

func (c *Client) StartRaid(ctx context.Context, access, fromID, toID string) error {
	return c.helix(ctx, http.MethodPost, "/raids", url.Values{"from_broadcaster_id": {fromID}, "to_broadcaster_id": {toID}},
		nil, access, nil)
}
