package jobs

import (
	"context"
	"log"
	"time"

	"inkwell/internal/store"
)

const scheduleEvery = 5 * time.Minute

// RunSchedule makes unanswered date proposals binding at their deadline
// (store.BindDueProposals), at start and then every five minutes until ctx ends.
func RunSchedule(ctx context.Context, st *store.Store) {
	ticker := time.NewTicker(scheduleEvery)
	defer ticker.Stop()
	for {
		n, err := st.BindDueProposals(ctx, time.Now())
		if err != nil && ctx.Err() == nil {
			log.Printf("jobs: bind due proposals: %v", err)
		}
		if n > 0 {
			log.Printf("jobs: %d unanswered date proposals became binding", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
