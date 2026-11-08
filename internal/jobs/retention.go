package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"inkwell/internal/store"
)

// Prune deletes page view counts and contact messages past their retention
// (store.PageViewDays, store.ContactHandledDays, store.ContactKeepYears).
func Prune(ctx context.Context, st *store.Store, now time.Time) error {
	views, errViews := st.PrunePageViews(ctx, now)
	messages, errMessages := st.PruneContactMessages(ctx, now)
	if views > 0 || messages > 0 {
		log.Printf("jobs: deleted %d rows of page views and %d contact messages past their retention", views, messages)
	}
	return errors.Join(errViews, errMessages)
}

func prune(ctx context.Context, st *store.Store) {
	if err := Prune(ctx, st, time.Now()); err != nil && ctx.Err() == nil {
		log.Printf("jobs: prune: %v", err)
	}
}
