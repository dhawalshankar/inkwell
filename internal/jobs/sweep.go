// Package jobs runs the server's background work.
package jobs

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"inkwell/internal/store"
)

// mediaDirs are where uploads and the importer write, below the data directory.
var mediaDirs = []string{"uploads", "private"}

// FileGrace is how old an unreferenced file must be before the sweep removes
// it. Files are written before the transaction that refers to them commits
// (an import fetches all its files first), and a reused file is touched.
const FileGrace = 6 * time.Hour

// SweepFiles removes the files under uploads/ and private/ in dataDir that no
// row refers to and that weren't modified within grace of now. It returns
// their paths relative to dataDir.
func SweepFiles(ctx context.Context, st *store.Store, dataDir string, grace time.Duration, now time.Time) ([]string, error) {
	// Loaded before the walk: a file a row starts using after this was
	// touched or written after it, so it is too young to go.
	used, err := st.StoredFiles(ctx)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, dir := range mediaDirs {
		err := filepath.WalkDir(filepath.Join(dataDir, dir), func(full string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(dataDir, full)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if used[rel] {
				return nil
			}
			info, err := os.Lstat(full)
			if err != nil || now.Sub(info.ModTime()) < grace {
				return nil
			}
			if err := os.Remove(full); err != nil {
				log.Printf("jobs: remove %s: %v", rel, err)
				return nil
			}
			removed = append(removed, rel)
			return nil
		})
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}
