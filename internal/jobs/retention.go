package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"inkwell/internal/store"
)

// Prune deletes page view counts, contact messages and match chats past their
// retention (store.PageViewDays, store.ContactHandledDays,
// store.ContactKeepYears, store.ChatRetentionDays).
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
	return errors.Join(errViews, errMessages, errChat)
}

func prune(ctx context.Context, st *store.Store) {
	if err := Prune(ctx, st, time.Now()); err != nil && ctx.Err() == nil {
		log.Printf("jobs: prune: %v", err)
	}
}
