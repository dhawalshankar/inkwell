package importer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"inkwell/internal/imagefile"
)

// SavedFile is where a file is, relative to the data directory, and whether
// this import added it.
type SavedFile struct {
	Path string
	New  bool
}

// FileSink stores the files of a plan. With dry set it writes nothing and only
// says where a file would go and whether it would be new.
type FileSink interface {
	Save(ctx context.Context, f FileRow, dry bool) (SavedFile, error)
}

// FileProblem is a file that couldn't be used: missing, not an accepted image,
// too large. The import goes on without it.
type FileProblem struct {
	URL    string
	Reason string
}

func (p *FileProblem) Error() string { return p.URL + ": " + p.Reason }

type diskSink struct {
	src     Source
	dataDir string

	mu sync.Mutex
	// Only names: the import runs next to the live server in little memory, so a
	// file's bytes are fetched again when it is written instead of kept.
	fetched map[string]fetchedFile
}

type fetchedFile struct {
	name string
	err  error
}

// NewFileSink downloads from src into dataDir: logos to uploads/teams and
// streamer photos to uploads/streamers (public), player photos to
// private/players, named by content hash. A file is fetched once to
// name it and once more when it is written.
func NewFileSink(src Source, dataDir string) FileSink {
	return &diskSink{src: src, dataDir: dataDir, fetched: map[string]fetchedFile{}}
}

func fileDir(kind string) (string, error) {
	switch kind {
	case FileLogo:
		return "uploads/teams", nil
	case FilePhoto:
		return "private/players", nil
	case FileStreamerPhoto:
		return "uploads/streamers", nil
	}
	return "", fmt.Errorf("unknown file kind %q", kind)
}

func (s *diskSink) Save(ctx context.Context, f FileRow, dry bool) (SavedFile, error) {
	dir, err := fileDir(f.Kind)
	if err != nil {
		return SavedFile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	got, ok := s.fetched[f.URL]
	if !ok {
		got.name, _, got.err = s.fetch(ctx, f.URL)
		if ctx.Err() != nil {
			return SavedFile{}, ctx.Err()
		}
		s.fetched[f.URL] = got
	}
	if got.err != nil {
		return SavedFile{}, got.err
	}
	rel := path.Join(dir, got.name)
	full := filepath.Join(s.dataDir, filepath.FromSlash(rel))
	_, err = os.Stat(full)
	if err == nil && !dry {
		// A file that is already there may be unused and old enough for the
		// sweep (internal/jobs) to remove; touching it keeps it until the import commits.
		now := time.Now()
		err = os.Chtimes(full, now, now)
	}
	switch {
	case err == nil:
		return SavedFile{Path: rel}, nil
	case !errors.Is(err, fs.ErrNotExist):
		return SavedFile{}, err
	case dry:
		return SavedFile{Path: rel, New: true}, nil
	}
	name, data, err := s.fetch(ctx, f.URL)
	if err != nil {
		return SavedFile{}, err
	}
	if name != got.name {
		return SavedFile{}, &FileProblem{URL: f.URL, Reason: "changed since it was first fetched"}
	}
	if err := writeAtomic(full, data); err != nil {
		return SavedFile{}, err
	}
	return SavedFile{Path: rel, New: true}, nil
}

func (s *diskSink) fetch(ctx context.Context, url string) (name string, data []byte, err error) {
	data, _, err = s.src.File(ctx, url)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		reason := err.Error()
		if errors.Is(err, ErrNotFound) {
			reason = "not found"
		}
		return "", nil, &FileProblem{URL: url, Reason: reason}
	}
	out, ext, reason := imagefile.Reencode(data)
	if reason != "" {
		return "", nil, &FileProblem{URL: url, Reason: reason}
	}
	return imagefile.Name(out, ext), out, nil
}
