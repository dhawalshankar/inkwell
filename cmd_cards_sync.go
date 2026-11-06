package main

import (
	"context"
	"fmt"
	"log"

	"inkwell/internal/cards"
	"inkwell/internal/store"
)

func cardsSyncCommand(st *store.Store, cfg config, args []string) error {
	// From $LORCAST_URL, or the URL or directory given.
	from := cfg.lorcast
	if len(args) > 0 {
		from = args[0]
	}
	res, err := cards.Sync(context.Background(), st, cards.NewSource(from, cfg.userAgent()))
	if err != nil {
		return fmt.Errorf("cards-sync %s: %w", from, err)
	}
	cfg.images(st).Forget(res.ChangedImages)
	log.Printf("synced %d cards in %d sets from %s", res.Cards, res.Sets, from)
	return nil
}
