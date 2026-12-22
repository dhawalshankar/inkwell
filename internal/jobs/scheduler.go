package jobs

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"inkwell/internal/store"
)

// Job is a piece of background work. It runs every Every, or with Nightly
// once a night at nightHour; Run returns a short German summary for the
// admins' job list.
type Job struct {
	Name    string
	Every   time.Duration
	Nightly bool
	Run     func(ctx context.Context, now time.Time) (string, error)
	// Overdue, if set, makes the job due before its time, but no sooner than
	// overdueWait after its last start.
	Overdue func(ctx context.Context) bool
}

const overdueWait = 5 * time.Minute

var (
	ErrUnknownJob = errors.New("no such job")
	ErrJobRunning = errors.New("job is running")
)

// Scheduler runs the jobs in-process. Each run is a job_runs row, so after a
// restart a job is due by its last run, not again at once: a nightly job that
// ran since last night's nightHour waits for the next one. One job never runs
// twice at a time; different jobs run side by side.
type Scheduler struct {
	store *store.Store
	jobs  []Job
	Now   func() time.Time
	// How often Run looks for due jobs.
	Tick time.Duration

	mu      sync.Mutex
	running map[string]bool
	// A job kicked while it ran runs once more after it.
	again map[string]bool
	ctx   context.Context
	wg    sync.WaitGroup
}

func NewScheduler(st *store.Store, jobs ...Job) *Scheduler {
	return &Scheduler{store: st, jobs: jobs, Now: time.Now, Tick: 30 * time.Second,
		running: map[string]bool{}, again: map[string]bool{}, ctx: context.Background()}
}

// Add is only safe before Run.
func (s *Scheduler) Add(jobs ...Job) { s.jobs = append(s.jobs, jobs...) }

func (s *Scheduler) Jobs() []Job { return s.jobs }

func (s *Scheduler) job(name string) (Job, bool) {
	for _, j := range s.jobs {
		if j.Name == name {
			return j, true
		}
	}
	return Job{}, false
}

// Run looks for due jobs at once and then every Tick until ctx ends, and
// waits for the runs it started.
func (s *Scheduler) Run(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	if n, err := s.store.InterruptJobRuns(ctx, s.Now()); err != nil {
		log.Printf("jobs: %v", err)
	} else if n > 0 {
		log.Printf("jobs: %d runs were cut short by a restart", n)
	}
	ticker := time.NewTicker(s.Tick)
	defer ticker.Stop()
	for {
		if err := s.RunDue(s.Now()); err != nil && ctx.Err() == nil {
			log.Printf("jobs: %v", err)
		}
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) Wait() { s.wg.Wait() }

func (s *Scheduler) RunDue(now time.Time) error {
	last, err := s.store.LastJobRuns(s.context())
	if err != nil {
		return err
	}
	for _, j := range s.jobs {
		var lastStart *time.Time
		if r, ok := last[j.Name]; ok {
			if t, err := time.Parse(time.RFC3339, r.StartedAt); err == nil {
				lastStart = &t
			}
		}
		if due(j, lastStart, now) || j.Overdue != nil && now.Sub(*lastStart) >= overdueWait && j.Overdue(s.context()) {
			s.start(j, nil)
		}
	}
	return nil
}

func due(j Job, last *time.Time, now time.Time) bool {
	if last == nil {
		return true
	}
	if j.Nightly {
		return last.Before(lastNight(now))
	}
	return now.Sub(*last) >= j.Every
}

func (s *Scheduler) RunNow(name string, by int64) error {
	j, ok := s.job(name)
	if !ok {
		return ErrUnknownJob
	}
	if !s.start(j, &by) {
		return ErrJobRunning
	}
	return nil
}

// Kick runs the job soon, without waiting for its time: once more after the
// current run if it is running. Unknown names are ignored.
func (s *Scheduler) Kick(name string) {
	if s == nil {
		return
	}
	j, ok := s.job(name)
	if !ok {
		return
	}
	if !s.start(j, nil) {
		s.mu.Lock()
		s.again[name] = true
		s.mu.Unlock()
	}
}

func (s *Scheduler) Running(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[name]
}

func (s *Scheduler) context() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

func (s *Scheduler) start(j Job, by *int64) bool {
	s.mu.Lock()
	if s.running[j.Name] || s.ctx.Err() != nil {
		s.mu.Unlock()
		return false
	}
	s.running[j.Name] = true
	ctx := s.ctx
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		for {
			s.run(ctx, j, by)
			by = nil
			s.mu.Lock()
			again := s.again[j.Name] && ctx.Err() == nil
			delete(s.again, j.Name)
			if !again {
				delete(s.running, j.Name)
			}
			s.mu.Unlock()
			if !again {
				return
			}
		}
	}()
	return true
}

func (s *Scheduler) run(ctx context.Context, j Job, by *int64) {
	now := s.Now()
	id, err := s.store.StartJobRun(ctx, j.Name, by, now)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("jobs: %s: %v", j.Name, err)
		}
		return
	}
	detail, runErr := safeRun(ctx, j, now)
	if runErr != nil && ctx.Err() == nil {
		log.Printf("jobs: %s: %v", j.Name, runErr)
	}
	// The run is recorded even when ctx ended with the shutdown.
	if err := s.store.FinishJobRun(context.WithoutCancel(ctx), id, detail, runErr, s.Now()); err != nil {
		log.Printf("jobs: %s: %v", j.Name, err)
	}
}

func safeRun(ctx context.Context, j Job, now time.Time) (detail string, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return j.Run(ctx, now)
}

// nightHour is when the nightly jobs run, in the server's time zone.
const nightHour = 3

// lastNight is the latest nightHour at or before now.
func lastNight(now time.Time) time.Time {
	night := time.Date(now.Year(), now.Month(), now.Day(), nightHour, 0, 0, 0, now.Location())
	if night.After(now) {
		night = night.AddDate(0, 0, -1)
	}
	return night
}
