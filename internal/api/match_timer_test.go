package api

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type timerResp struct {
	MatchID    int64 `json:"matchId"`
	Table      *int  `json:"table"`
	DurationMs int64 `json:"durationMs"`
	ElapsedMs  int64 `json:"elapsedMs"`
	Running    bool  `json:"running"`
	Overtime   bool  `json:"overtime"`
}

func TestMatchTimer(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPlaying(t)
	now := roomKickoff
	f.a.now = func() time.Time { return now }
	const read, write = "/api/public/match/1/timer", "/api/room/1/timer"
	timer := func() timerResp {
		t.Helper()
		rec := get(t, f.a, read)
		wantStatus(t, rec, http.StatusOK, "")
		return decode[timerResp](t, rec.Body.Bytes())
	}
	if got := timer(); got.Running || got.ElapsedMs != 0 || got.DurationMs != 40*60*1000 || got.Table != nil {
		t.Fatalf("a timer never started = %+v", got)
	}
	wantStatus(t, get(t, f.a, "/api/public/match/999/timer"), http.StatusNotFound, "not_found")

	// Only the match's judge and admins run it.
	wantStatus(t, post(t, f.a, write, `{"action":"start"}`), http.StatusUnauthorized, "unauthorized")
	for _, who := range [][]string{f.ma, f.otherJudge, f.plainAccount} {
		wantStatus(t, post(t, f.a, write, `{"action":"start"}`, who...), http.StatusForbidden, "forbidden")
	}
	wantStatus(t, post(t, f.a, write, `{"action":"explode"}`, f.judge...), http.StatusBadRequest, "bad_request")
	// Only a table the match has: three are seated, a decider isn't.
	for _, table := range []string{"0", "4", "12"} {
		wantStatus(t, post(t, f.a, write, `{"action":"start","table":`+table+`}`, f.judge...), http.StatusBadRequest, "bad_request")
	}
	wantStatus(t, post(t, f.a, write, `{"action":"pause"}`, f.judge...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, write, `{"action":"resume"}`, f.judge...), http.StatusConflict, "conflict")

	wantStatus(t, post(t, f.a, write, `{"action":"start","table":2}`, f.judge...), http.StatusOK, "")
	now = now.Add(10 * time.Minute)
	if got := timer(); !got.Running || got.ElapsedMs != 10*60*1000 || got.Table == nil || *got.Table != 2 || got.Overtime {
		t.Fatalf("after 10 minutes = %+v", got)
	}
	wantStatus(t, post(t, f.a, write, `{"action":"pause"}`, f.judge...), http.StatusOK, "")
	now = now.Add(time.Hour)
	if got := timer(); got.Running || got.ElapsedMs != 10*60*1000 {
		t.Fatalf("paused = %+v", got)
	}
	wantStatus(t, post(t, f.a, write, `{"action":"resume"}`, f.admin...), http.StatusOK, "")
	// Past the 40 minutes it runs on as overtime.
	now = now.Add(31 * time.Minute)
	if got := timer(); !got.Running || !got.Overtime || got.ElapsedMs != 41*60*1000 {
		t.Fatalf("overtime = %+v", got)
	}
	// Starting again begins the next game from zero.
	rec := post(t, f.a, write, `{"action":"start","table":3}`, f.judge...)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[timerResp](t, rec.Body.Bytes()); !got.Running || got.ElapsedMs != 0 || *got.Table != 3 {
		t.Fatalf("restarted = %+v", got)
	}
	wantStatus(t, post(t, f.a, write, `{"action":"reset"}`, f.judge...), http.StatusOK, "")
	if got := timer(); got.Running || got.ElapsedMs != 0 || got.Table != nil {
		t.Fatalf("reset = %+v", got)
	}

	// A room reset takes a used timer back to zero.
	wantStatus(t, post(t, f.a, write, `{"action":"start","table":1}`, f.judge...), http.StatusOK, "")
	now = now.Add(5 * time.Minute)
	wantStatus(t, post(t, f.a, "/api/room/1/reset", `{}`, f.admin...), http.StatusOK, "")
	if got := timer(); got.Running || got.ElapsedMs != 0 {
		t.Fatalf("after the room's reset = %+v", got)
	}
}

// Finishing the match stops its timer, and it can't be started again.
func TestMatchTimerStopsWithTheMatch(t *testing.T) {
	f := roomAPI(t, "regular")
	f.toPlaying(t)
	now := roomKickoff
	f.a.now = func() time.Time { return now }
	const write = "/api/room/1/timer"
	wantStatus(t, post(t, f.a, write, `{"action":"start"}`, f.judge...), http.StatusOK, "")
	now = now.Add(20 * time.Minute)
	for table := 1; table <= 3; table++ {
		for game := 1; game <= 2; game++ {
			roomPost(t, f, f.judge, "/games", fmt.Sprintf(`{"table":%d,"game":%d,"winner":"a"}`, table, game))
		}
	}
	roomPost(t, f, f.judge, "/finish", `{}`)
	now = now.Add(time.Hour)
	got := decode[timerResp](t, get(t, f.a, "/api/public/match/1/timer").Body.Bytes())
	if got.Running || got.ElapsedMs != 20*60*1000 {
		t.Fatalf("after the finish = %+v", got)
	}
	wantStatus(t, post(t, f.a, write, `{"action":"resume"}`, f.judge...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, f.a, write, `{"action":"start"}`, f.judge...), http.StatusConflict, "conflict")
}
