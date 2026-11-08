package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"inkwell/internal/store"
)

// Prune deletes page view counts, contact messages, match chats and job runs
// past their retention (store.PageViewDays, store.ContactHandledDays,
// store.ContactKeepYears, store.ChatRetentionDays, store.JobRunDays).
func Prune(ctx context.Context, st *store.Store, now time.Time) error {
	views, errViews := st.PrunePageViews(ctx, now)
	messages, errMessages := st.PruneContactMessages(ctx, now)
	if views > 0 || messages > 0 {
		log.Printf("jobs: deleted %d rows of page views and %d contact messages past their retention", views, messages)
	}
	chat, errChat := st.PruneMatchChat(ctx, now)
	if chat > 0 {
		log.Printf("jobs: deleted %d chat messages of matches past their retention", chat)
	}
	_, errRuns := st.PruneJobRuns(ctx, now)
	return errors.Join(errViews, errMessages, errChat, errRuns)
}
