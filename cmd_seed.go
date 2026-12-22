package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"inkwell/internal/cards"
	"inkwell/internal/demo"
	"inkwell/internal/store"
)

// The fixture league as numbered files, for `seed` and SEED=demo.
const demoDir = "testdata/demo"

// SEED=season-4 keeps a Season 4 league for testers (internal/demo), made
// from the fixture league and, until the first card sync, the fixture cards.
const (
	seedSeason4     = "season-4"
	fixtureCardsDir = "testdata/lorcast"
)

func demoKeeper(st *store.Store) *demo.Keeper {
	return &demo.Keeper{Store: st, Files: demo.Files{League: os.DirFS(demoDir), Cards: cards.DirSource(fixtureCardsDir)}}
}

func seedCommand(st *store.Store, args []string) error {
	dir := demoDir
	if len(args) > 0 {
		dir = args[0]
	}
	return seed(context.Background(), st, dir)
}

func seed(ctx context.Context, st *store.Store, dir string) error {
	loaded, err := st.SeedDemo(ctx, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("seed %s: %w", dir, err)
	}
	if len(loaded) == 0 {
		log.Printf("seed %s: demo data is up to date", dir)
	} else {
		log.Printf("seed %s: loaded %s", dir, strings.Join(loaded, ", "))
	}
	return nil
}

// seedOnStart runs the demo seed when SEED is set. "demo" fills an empty database with the fixture league
// and later adds new demo files to it; a database the demo seed didn't fill
// (real data, e.g. a copy of production) is left alone. Nothing is deleted.
// "season-4" builds its league as a background job instead.
func seedOnStart(ctx context.Context, st *store.Store, mode string) error {
	switch mode {
	case "", seedSeason4:
		return nil
	case "demo":
		err := seed(ctx, st, demoDir)
		if errors.Is(err, store.ErrNotEmpty) {
			log.Printf("SEED=demo: database has data the demo seed didn't load, not seeding")
			return nil
		}
		return err
	default:
		return fmt.Errorf("unknown SEED %q (known: demo, "+seedSeason4+")", mode)
	}
}
