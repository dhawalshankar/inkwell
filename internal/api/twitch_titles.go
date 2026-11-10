package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"inkwell/internal/jobs"
	"inkwell/internal/store"
	"inkwell/internal/twitch"
)

// Before a stream on a connected league channel starts, the channel gets the
// match's default title once, through the same path as the streamer's title
// button, unless someone set one by hand already.

const (
	twitchTitleLead     = 15 * time.Minute
	twitchTitleAttempts = 3
)

// TwitchTitleJob sets the titles every five minutes; nil without the secret
// key. Without a Twitch app it has nothing to do.
func (a *API) TwitchTitleJob() *jobs.Job {
	if a.secrets == nil {
		return nil
	}
	return &jobs.Job{Name: "twitch-titles", Every: 5 * time.Minute, Run: a.autoTwitchTitles}
}

func (a *API) autoTwitchTitles(ctx context.Context, now time.Time) (string, error) {
	if !a.twitchEnabled(ctx) {
		return "Twitch ist nicht eingerichtet", nil
	}
	streams, err := a.store.StreamsStartingBetween(ctx, now, now.Add(twitchTitleLead))
	if err != nil {
		return "", err
	}
	keys := make([]string, len(streams))
	for i, s := range streams {
		keys[i] = "twitch.title:" + strconv.FormatInt(s.MatchID, 10)
	}
	states, err := a.store.NotificationStates(ctx, keys)
	if err != nil {
		return "", err
	}
	var set, failed int
	var lastErr error
	for i, s := range streams {
		if st, seen := states[keys[i]]; seen && (st.Status != store.NotificationError || st.Attempts >= twitchTitleAttempts) {
			continue
		}
		if s.TitleSet {
			if err := a.store.RecordNotification(ctx, keys[i], "twitch", store.NotificationSkipped, nil, now); err != nil {
				return "", err
			}
			continue
		}
		title, err := a.defaultTitle(ctx, s.MatchID)
		if err == nil {
			err = a.withTwitchToken(ctx, twitchConn{channel: s.Channel}, func(c *twitch.Client, access, broadcaster string) error {
				return c.SetTitle(ctx, access, broadcaster, title)
			})
		}
		status, errText := store.NotificationSent, (*string)(nil)
		if err != nil {
			failed++
			lastErr = err
			status = store.NotificationError
			msg := err.Error()
			errText = &msg
		} else {
			set++
			if err := a.store.AuditTwitch(ctx, nil, "twitch.title", s.MatchID, map[string]any{"channel": s.Channel, "title": title, "auto": true}); err != nil {
				return "", err
			}
		}
		if err := a.store.RecordNotification(ctx, keys[i], "twitch", status, errText, now); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("Titel gesetzt: %d, fehlgeschlagen: %d", set, failed), lastErr
}
