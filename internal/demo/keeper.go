package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"inkwell/internal/jobs"
	"inkwell/internal/store"
)

// JobName is the nightly reset in the scheduler, which also runs the ones an
// admin asks for, so two never overlap.
const JobName = "demo-reset"

// Keeper keeps a demo site's league at the scenario asked for last.
type Keeper struct {
	Store *store.Store
	Files Files
	Jobs  *jobs.Scheduler
	// Called after each reset, when everything read before it is outdated.
	Done func()

	mu   sync.Mutex
	next string
}

func (k *Keeper) Job() jobs.Job {
	return jobs.Job{Name: JobName, Nightly: true, Run: k.run, Overdue: k.unbuilt}
}

// unbuilt: the first build failed or was cut short, and nobody can log in to
// start another.
func (k *Keeper) unbuilt(ctx context.Context) bool {
	scenario, _, err := k.Store.DemoScenario(ctx)
	if err != nil || scenario != "" {
		return false
	}
	ok, err := k.Store.DemoReplaceable(ctx)
	return err == nil && ok
}

// Reset starts rebuilding the league as the scenario, in the background.
func (k *Keeper) Reset(scenario string, by int64) error {
	if _, err := Find(scenario); err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	before := k.next
	k.next = scenario
	if err := k.Jobs.RunNow(JobName, by); err != nil {
		k.next = before
		return err
	}
	return nil
}

func (k *Keeper) Resetting() bool { return k.Jobs.Running(JobName) }

func (k *Keeper) run(ctx context.Context, now time.Time) (string, error) {
	k.mu.Lock()
	id := k.next
	k.next = ""
	k.mu.Unlock()
	if id == "" {
		var err error
		if id, _, err = k.Store.DemoScenario(ctx); err != nil {
			return "", err
		}
	}
	sc, err := Find(id)
	if err != nil {
		// Never reset yet, or a scenario of an older version.
		if sc, err = Find(DefaultScenario); err != nil {
			return "", err
		}
	}
	err = Reset(ctx, k.Store, k.Files, sc.ID, now)
	if errors.Is(err, store.ErrNotDemo) {
		return "Keine Demo-Datenbank, nichts geändert", nil
	}
	if err != nil {
		return "", err
	}
	if k.Done != nil {
		k.Done()
	}
	return fmt.Sprintf("Demo-Liga neu aufgebaut: %s", sc.Name), nil
}

// Status is the scenario the league was built as and its guide; "" before the
// first reset.
func (k *Keeper) Status(ctx context.Context) (scenario string, g Guide, err error) {
	scenario, guide, err := k.Store.DemoScenario(ctx)
	if err != nil || scenario == "" {
		return "", g, err
	}
	return scenario, g, json.Unmarshal([]byte(guide), &g)
}
