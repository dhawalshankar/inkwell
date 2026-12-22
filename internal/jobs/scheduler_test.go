package jobs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type counter struct {
	mu   sync.Mutex
	runs map[string]int
}

func (c *counter) job(name string, every time.Duration, nightly bool, err error) Job {
	return Job{Name: name, Every: every, Nightly: nightly, Run: func(context.Context, time.Time) (string, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.runs[name]++
		return "erledigt", err
	}}
}

func (c *counter) get(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runs[name]
}

func TestSchedulerRunsJobsWhenDue(t *testing.T) {
	st := newStore(t)
	c := &counter{runs: map[string]int{}}
	clock := time.Date(2026, 11, 8, 14, 0, 0, 0, time.UTC)
	s := NewScheduler(st, c.job("often", 5*time.Minute, false, nil), c.job("nightly", 0, true, errors.New("kaputt")))
	s.Now = func() time.Time { return clock }
	step := func(at time.Time) {
		t.Helper()
		clock = at
		if err := s.RunDue(at); err != nil {
			t.Fatal(err)
		}
		s.Wait()
	}

	step(clock)
	if c.get("often") != 1 || c.get("nightly") != 1 {
		t.Fatalf("first tick ran %v; a job that never ran is due", c.runs)
	}
	step(clock.Add(4 * time.Minute))
	if c.get("often") != 1 {
		t.Fatal("ran before its interval")
	}
	step(clock.Add(time.Minute))
	if c.get("often") != 2 || c.get("nightly") != 1 {
		t.Fatalf("after 5 minutes ran %v", c.runs)
	}
	step(time.Date(2026, 11, 9, 2, 59, 0, 0, time.UTC))
	if c.get("nightly") != 1 {
		t.Fatal("the nightly job ran again before the night")
	}
	step(time.Date(2026, 11, 9, 3, 0, 0, 0, time.UTC))
	if c.get("nightly") != 2 {
		t.Fatal("the nightly job didn't run at night")
	}

	// A restart: the persisted runs decide, so nothing runs again at once.
	restarted := NewScheduler(st, c.job("often", 5*time.Minute, false, nil), c.job("nightly", 0, true, nil))
	restarted.Now = s.Now
	if err := restarted.RunDue(clock.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	restarted.Wait()
	if c.get("nightly") != 2 || c.get("often") != 3 {
		t.Fatalf("after the restart ran %v", c.runs)
	}

	last, err := st.LastJobRuns(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r := last["nightly"]; r.Status != "error" || r.Error == nil || *r.Error != "kaputt" || r.FinishedAt == nil {
		t.Errorf("nightly's last run = %+v", r)
	}
	if r := last["often"]; r.Status != "ok" || r.Detail == nil || *r.Detail != "erledigt" {
		t.Errorf("often's last run = %+v", r)
	}
}

func TestSchedulerRunNow(t *testing.T) {
	st := newStore(t)
	if _, err := st.Invite(context.Background(), "admin@example.org", []string{"admin"}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	admin, err := st.AccountByEmail(context.Background(), "admin@example.org")
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	s := NewScheduler(st, Job{Name: "slow", Every: time.Hour, Run: func(context.Context, time.Time) (string, error) {
		started <- struct{}{}
		<-release
		return "", nil
	}})
	if err := s.RunNow("unknown", admin.ID); !errors.Is(err, ErrUnknownJob) {
		t.Fatalf("unknown job: %v", err)
	}
	if err := s.RunNow("slow", admin.ID); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := s.RunNow("slow", admin.ID); !errors.Is(err, ErrJobRunning) || !s.Running("slow") {
		t.Fatalf("second run while running: %v", err)
	}
	s.Kick("slow")
	release <- struct{}{}
	<-started
	release <- struct{}{}
	s.Wait()
	if s.Running("slow") {
		t.Fatal("still running")
	}
	runs, err := st.JobRuns(context.Background(), "slow", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].TriggeredBy == nil || runs[0].TriggeredBy != nil {
		t.Fatalf("runs %+v, want the manual one and the kicked one", runs)
	}
}

func TestSchedulerMarksInterruptedRuns(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.StartJobRun(ctx, "backup", nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	s := NewScheduler(st)
	done := make(chan struct{})
	go func() {
		s.Run(runCtx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		last, err := st.LastJobRuns(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if last["backup"].Status == "error" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the interrupted run stayed running")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestSchedulerRunsOverdueJobsAgain(t *testing.T) {
	st := newStore(t)
	c := &counter{runs: map[string]int{}}
	overdue := true
	j := c.job("nightly", 0, true, errors.New("kaputt"))
	j.Overdue = func(context.Context) bool { return overdue }
	s := NewScheduler(st, j)
	start := time.Date(2026, 11, 8, 14, 0, 0, 0, time.UTC)
	for _, tick := range []struct {
		after time.Duration
		runs  int
	}{{0, 1}, {4 * time.Minute, 1}, {5 * time.Minute, 2}, {6 * time.Minute, 2}} {
		now := start.Add(tick.after)
		s.Now = func() time.Time { return now }
		if err := s.RunDue(now); err != nil {
			t.Fatal(err)
		}
		s.Wait()
		if got := c.get("nightly"); got != tick.runs {
			t.Errorf("after %v: %d runs, want %d", tick.after, got, tick.runs)
		}
	}
	overdue = false
	if err := s.RunDue(start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s.Wait()
	if got := c.get("nightly"); got != 2 {
		t.Errorf("%d runs once it isn't overdue", got)
	}
}
