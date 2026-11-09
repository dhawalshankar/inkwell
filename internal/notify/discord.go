// Package notify tells people about league events: mails to team managers
// (internal/mail) and posts to the league's Discord through a webhook.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Webhooks picks the Discord webhook for a purpose ("results", "news",
// "streams"); nil skips the post. A *Discord is one webhook for all of them.
type Webhooks interface {
	Webhook(ctx context.Context, purpose string) *Discord
}

// Webhook is d itself, whatever the purpose; a nil d stays nil.
func (d *Discord) Webhook(context.Context, string) *Discord { return d }

// Discord posts to a channel webhook.
type Discord struct {
	URL    string
	Client *http.Client
	// MaxWait caps how long a rate limit is waited out (once per post).
	MaxWait time.Duration
}

func NewDiscord(webhookURL string) *Discord {
	if webhookURL == "" {
		return nil
	}
	return &Discord{URL: webhookURL, Client: &http.Client{Timeout: 10 * time.Second}, MaxWait: 30 * time.Second}
}

// Discord limits a message to 2000 characters.
const discordMax = 2000

// Post sends one message. Mentions are switched off, so a team called
// "@everyone" pings nobody. A 429 is waited out once (retry_after) and the
// post tried again; anything else that fails is returned, never retried here.
func (d *Discord) Post(ctx context.Context, content string) error {
	if r := []rune(content); len(r) > discordMax {
		content = string(r[:discordMax-1]) + "…"
	}
	body, err := json.Marshal(map[string]any{"content": content, "allowed_mentions": map[string]any{"parse": []string{}}})
	if err != nil {
		return err
	}
	wait, err := d.post(ctx, body)
	if wait < 0 || err == nil {
		return err
	}
	if wait > d.MaxWait {
		return fmt.Errorf("discord: rate limited for %s", wait.Round(time.Second))
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	_, err = d.post(ctx, body)
	return err
}

// post returns how long to wait before trying again after a 429, or -1.
func (d *Discord) post(ctx context.Context, body []byte) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(body))
	if err != nil {
		return -1, errors.New("discord: bad webhook URL")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.Client.Do(req)
	if err != nil {
		// The URL holds the webhook's secret, so it stays out of the error.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return -1, fmt.Errorf("discord: %w", err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return -1, nil
	case res.StatusCode == http.StatusTooManyRequests:
		return retryAfter(res.Header, data), fmt.Errorf("discord: rate limited")
	}
	return -1, fmt.Errorf("discord: %s", res.Status)
}

func retryAfter(h http.Header, body []byte) time.Duration {
	var limit struct {
		RetryAfter float64 `json:"retry_after"`
	}
	if json.Unmarshal(body, &limit) == nil && limit.RetryAfter > 0 {
		return time.Duration(limit.RetryAfter * float64(time.Second))
	}
	if s, err := strconv.ParseFloat(h.Get("Retry-After"), 64); err == nil && s > 0 {
		return time.Duration(s * float64(time.Second))
	}
	return time.Second
}
