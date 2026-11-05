package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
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

var acceptedImages = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true}

const (
	maxSourceImageBytes = 25 << 20
	maxImageBytes       = 5 << 20
	maxImageSide        = 1024
	// A small file can claim a huge image, and decoding one costs up to 8 bytes
	// per pixel (16-bit PNG) before scaling.
	maxImagePixels = 4096 * 4096
	jpegQuality    = 85
)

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

// NewFileSink downloads from src into dataDir: logos to uploads/teams (public),
// photos to private/players, named by content hash. A file is fetched once to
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
	out, ext, reason := reencode(data)
	if reason != "" {
		return "", nil, &FileProblem{URL: url, Reason: reason}
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])[:32] + "." + ext, out, nil
}

// decoding lets one image at a time be decoded, as a full-size photo takes
// tens of MB once decoded.
var decoding sync.Mutex

// reencode decodes an image and encodes it again, scaled down to fit
// maxImageSide: JPEG stays JPEG, anything else becomes PNG. That also drops
// whatever metadata the original file carried. The output is deterministic, so
// the same source gives the same name on every import.
func reencode(data []byte) (out []byte, ext, problem string) {
	decoding.Lock()
	defer decoding.Unlock()
	if len(data) > maxSourceImageBytes {
		return nil, "", fmt.Sprintf("%d bytes, over %d", len(data), maxSourceImageBytes)
	}
	if ct := http.DetectContentType(data); !acceptedImages[ct] {
		return nil, "", "not a PNG, JPEG, WebP or GIF image (" + ct + ")"
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", "can't decode: " + err.Error()
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, "", fmt.Sprintf("%d×%d pixels", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", "can't decode: " + err.Error()
	}
	img = fit(img, maxImageSide)
	var buf bytes.Buffer
	if format == "jpeg" {
		ext, err = "jpg", jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
	} else {
		ext, err = "png", png.Encode(&buf, img)
	}
	if err != nil {
		return nil, "", "can't encode: " + err.Error()
	}
	if buf.Len() > maxImageBytes {
		return nil, "", fmt.Sprintf("%d bytes after re-encoding, over %d", buf.Len(), maxImageBytes)
	}
	return buf.Bytes(), ext, ""
}

func fit(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= side && h <= side {
		return img
	}
	nw, nh := side, side
	if w >= h {
		nh = max(1, (h*side+w/2)/w)
	} else {
		nw = max(1, (w*side+h/2)/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
