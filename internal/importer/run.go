package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"inkwell/internal/store"
)

type Options struct {
	Source Source
	// Where files go: uploads/ and private/ below it.
	DataDir    string
	DryRun     bool
	NoFiles    bool
	Force      bool
	MapOptions MapOptions
	Log        func(string, ...any)
}

type Result struct {
	Diff        *Diff
	Report      *Report
	Suggestions []AliasSuggestion
	// Whether the plan went into the database.
	Applied bool
}

// Run imports the site: fetch, map through the aliases in st, then apply to a
// temporary copy of the database and verify that. Only if the copy passes (or
// with Force) does the plan go into st and its files into the data directory;
// a dry run stops after the copy.
func Run(ctx context.Context, st *store.Store, opt Options) (*Result, error) {
	log := opt.Log
	if log == nil {
		log = func(string, ...any) {}
	}
	snap, err := Fetch(ctx, opt.Source, log)
	if err != nil {
		return nil, err
	}
	aliases, err := st.Aliases(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := Map(snap, aliases, opt.MapOptions)
	if err != nil {
		return nil, err
	}
	res := &Result{Suggestions: DetectAliases(snap, aliases)}
	for _, s := range res.Suggestions {
		log("%s", s.Command())
	}
	var sink FileSink
	if !opt.NoFiles {
		sink = NewFileSink(opt.Source, opt.DataDir)
	}
	res.Diff, res.Report, err = tryOnCopy(ctx, st, snap, plan, sink)
	if err != nil {
		return nil, err
	}
	if opt.DryRun || res.Report.Failed() && !opt.Force {
		return res, nil
	}
	if res.Diff, err = Apply(ctx, st, plan, sink, false); err != nil {
		return nil, err
	}
	res.Applied = true
	return res, nil
}

// Command is the line that makes the suggestion an alias.
func (s AliasSuggestion) Command() string {
	return fmt.Sprintf("inkwell alias add %s %s # %s", s.Alias, s.Canonical, s.Reason)
}

// tryOnCopy applies the plan to a temporary copy of st and verifies the copy.
// Files are only looked at, not written.
func tryOnCopy(ctx context.Context, st *store.Store, snap *Snapshot, plan *Plan, sink FileSink) (*Diff, *Report, error) {
	dir, err := os.MkdirTemp("", "inkwell-import-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "inkwell.db")
	if err := st.CopyTo(ctx, path); err != nil {
		return nil, nil, fmt.Errorf("copy the database: %w", err)
	}
	copied, err := store.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer copied.Close()
	diff, err := Apply(ctx, copied, plan, sink, true)
	if err != nil {
		return nil, nil, err
	}
	report, err := Verify(ctx, copied, snap, plan)
	if err != nil {
		return nil, nil, err
	}
	return diff, report, nil
}
