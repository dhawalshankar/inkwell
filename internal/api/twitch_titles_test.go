package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTwitchTitleJob(t *testing.T) {
	f := twitchAPI(t)
	connectLtd1(t, f)
	job := f.a.TwitchTitleJob()
	if job == nil {
		t.Fatal("no job with Twitch on")
	}
	ctx := context.Background()
	titles := func() int { return len(f.fake.find("PATCH", "/helix/channels")) }

	at(f.a, roomKickoff.Add(-16*time.Minute))
	if _, err := job.Run(ctx, roomKickoff.Add(-16*time.Minute)); err != nil || titles() != 0 {
		t.Fatalf("set %d titles 16 minutes before (%v)", titles(), err)
	}
	at(f.a, roomKickoff.Add(-14*time.Minute))
	detail, err := job.Run(ctx, roomKickoff.Add(-14*time.Minute))
	if err != nil || titles() != 1 || detail != "Titel gesetzt: 1, fehlgeschlagen: 0" {
		t.Fatalf("%d titles, %q, %v", titles(), detail, err)
	}
	if body := f.fake.last().Body; !strings.Contains(body, "Lorcana Teamliga") || !strings.Contains(body, "vs") {
		t.Errorf("title %s", body)
	}
	if e := hasAudit(t, f.s, "twitch.title"); e == nil || e.AccountID != nil || e.Detail == nil || !strings.Contains(*e.Detail, `"auto":true`) {
		t.Errorf("audit %+v", e)
	}
	if _, err := job.Run(ctx, roomKickoff.Add(-9*time.Minute)); err != nil || titles() != 1 {
		t.Fatalf("set the title again: %d", titles())
	}
}

func TestTwitchTitleJobLeavesAHandSetTitle(t *testing.T) {
	f := twitchAPI(t)
	connectLtd1(t, f)
	at(f.a, roomKickoff.Add(-30*time.Minute))
	wantStatus(t, post(t, f.a, "/api/streamer/matches/1/twitch/title", `{"title":"Großes Finale"}`, f.streamer...), http.StatusOK, "")
	if _, err := f.a.TwitchTitleJob().Run(context.Background(), roomKickoff.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := len(f.fake.find("PATCH", "/helix/channels")); n != 1 {
		t.Fatalf("%d title changes, want only the streamer's", n)
	}
}

func TestTwitchTitleJobOff(t *testing.T) {
	if casterAPI(t).a.TwitchTitleJob() != nil {
		t.Fatal("a title job without Twitch")
	}
}
