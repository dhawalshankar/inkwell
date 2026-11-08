package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"inkwell/internal/store"
)

// Prune deletes page view counts, contact messages, match chats, contest
// entries and recruit applications past their retention (store.PageViewDays,
// store.ContactHandledDays, store.ContactKeepYears, store.ChatRetentionDays,
// store.ContestEntryDays, store.ContestWinnerDays, store.RecruitHandledDays,
// store.RecruitOpenDays).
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
	entries, errEntries := st.PurgeContestData(ctx, now)
	applications, errApplications := st.PruneRecruitApplications(ctx, now)
	if entries > 0 || applications > 0 {
		log.Printf("jobs: deleted %d contest entries and %d recruit applications past their retention", entries, applications)
	}
	return errors.Join(errViews, errMessages, errChat, errEntries, errApplications)
}

func prune(ctx context.Context, st *store.Store) {
	if err := Prune(ctx, st, time.Now()); err != nil && ctx.Err() == nil {
		log.Printf("jobs: prune: %v", err)
	}
}
