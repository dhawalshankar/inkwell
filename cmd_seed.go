package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"inkwell/internal/store"
)

// The fixture league as numbered files, for `seed` and SEED=demo.
const demoDir = "testdata/demo"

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

// seedOnStart runs the demo seed when SEED is set, which only the staging stack
// does (.doco-cd.yml). "demo" fills an empty database with the fixture league
// and later adds new demo files to it; a database the demo seed didn't fill
// (real data, e.g. a copy of production) is left alone. Nothing is deleted.
func seedOnStart(ctx context.Context, st *store.Store, mode string) error {
	switch mode {
	case "":
		return nil
	case "demo":
		err := seed(ctx, st, demoDir)
		if errors.Is(err, store.ErrNotEmpty) {
			log.Printf("SEED=demo: database has data the demo seed didn't load, not seeding")
			return nil
		}
		return err
	default:
		return fmt.Errorf("unknown SEED %q (known: demo)", mode)
	}
}
