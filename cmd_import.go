package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"inkwell/internal/importer"
	"inkwell/internal/store"
)

func importCommand(st *store.Store, cfg config, args []string) error {
	fl := flag.NewFlagSet("import", flag.ContinueOnError)
	from := fl.String("from", originalSite, "the original site's base URL")
	archive := fl.String("from-archive", "", "read a site recorded with --record from this directory instead")
	dryRun := fl.Bool("dry-run", false, "only import into a temporary copy of the database and print the diff and report")
	force := fl.Bool("force", false, "write to the database even if verification fails")
	record := fl.String("record", "", "save every response in this directory, for --from-archive")
	noFiles := fl.Bool("no-files", false, "skip team logos, player and streamer photos")
	oldRules := fl.Int("old-rules-through", 2, "the last season played with one playoff division and one direct move")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("import: unexpected arguments %q", fl.Args())
	}
	fromSet := false
	fl.Visit(func(f *flag.Flag) { fromSet = fromSet || f.Name == "from" })
	if fromSet && *archive != "" {
		return errors.New("import: --from and --from-archive exclude each other")
	}
	src := importer.NewHTTP(*from, cfg.importerUserAgent())
	if *archive != "" {
		src = importer.NewDir(*archive)
	}
	if *record != "" {
		src = importer.Record(src, *record)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	res, err := importer.Run(ctx, st, importer.Options{
		Source: src, DataDir: cfg.dataDir, DryRun: *dryRun, NoFiles: *noFiles, Force: *force,
		MapOptions: importer.MapOptions{OldRulesThrough: *oldRules}, Log: log.Printf,
	})
	if err != nil {
		return fmt.Errorf("import: %w", err)
	}
	out := cfg.stdout()
	fmt.Fprint(out, res.Diff)
	fmt.Fprint(out, res.Report)
	switch {
	case *dryRun:
		fmt.Fprintln(out, "dry run: nothing was written")
	case !res.Applied:
		fmt.Fprintln(out, "verification failed: nothing was written (--force writes anyway)")
	case res.Report.Failed():
		fmt.Fprintln(out, "verification failed, written anyway (--force)")
	default:
		fmt.Fprintln(out, "written")
	}
	if res.Report.Failed() {
		return fmt.Errorf("import: verification found %d differences", len(res.Report.Failures))
	}
	return nil
}
