// Command staging-export writes a sanitized copy of a local Inkwell database
// for staging. It is deliberately not an inkwell subcommand, so it never ships
// in the server image; see docs/staging-export.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"inkwell/internal/sanitize"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	fl := flag.NewFlagSet("staging-export", flag.ContinueOnError)
	source := fl.String("source", "", "the local database with imported real data (only read)")
	out := fl.String("out", "", "a new directory for the export, a DATA_DIR for staging")
	seed := fl.Uint64("seed", 1, "picks the synthetic team names; same source and seed, same export")
	work := fl.String("work-dir", "", "where the private snapshot of the source lives while the export runs")
	keep := fl.Bool("keep-failed", false, "keep an export whose checks failed, for a local look")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *source == "" || *out == "" || fl.NArg() > 0 {
		return fmt.Errorf("usage: staging-export --source PATH/inkwell.db --out NEW_DIR [--seed N] [--work-dir DIR] [--keep-failed]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report, err := sanitize.Export(ctx, sanitize.Options{
		Source: *source, Out: *out, Seed: *seed, WorkDir: *work, KeepFailed: *keep, Log: log.Printf,
	})
	if err != nil {
		return err
	}
	fmt.Print(report)
	if report.Failed() {
		if *keep {
			return fmt.Errorf("checks failed; the export in %s is for a local look only, never for staging", *out)
		}
		return fmt.Errorf("checks failed; nothing was kept")
	}
	return nil
}
