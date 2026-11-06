package api

import (
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"inkwell/internal/imagefile"
)

// An upload larger than this isn't a logo.
const maxLogoUpload = 8 << 20

// WithDataDir sets where uploaded files go (uploads/ below it); without it,
// uploads are refused and logos aren't served.
func (a *API) WithDataDir(dir string) *API {
	a.dataDir = dir
	return a
}

// upload is mutation for a file sent as the request body: the same same-site
// checks, an image type instead of JSON (a cross-site form can't send one
// without a preflight), and room for an image.
func (a *API) upload(h handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.sameSite(r); err != nil {
			return err
		}
		switch r.Header.Get("Content-Type") {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
		default:
			return &Error{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Erwartet ein Bild (PNG, JPEG, WebP oder GIF)."}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxLogoUpload)
		return h(w, r)
	}
}

// saveImage reads an uploaded image from the body, re-encodes it and stores
// it in dir below the data directory, named by its content. It returns the
// file's path relative to the data directory; what names the upload in logs.
func (a *API) saveImage(r *http.Request, dir, what string) (string, error) {
	data, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return "", &Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "Das Bild ist zu groß (höchstens 8 MB)."}
	}
	if err != nil {
		return "", BadRequest("Das Bild kam nicht vollständig an.")
	}
	out, ext, problem := imagefile.Reencode(data)
	if problem != "" {
		log.Printf("%s: %s", what, problem)
		return "", BadRequest("Das Bild ließ sich nicht lesen. Erlaubt sind PNG, JPEG, WebP und GIF bis 4096 × 4096 Pixel.")
	}
	rel := path.Join(dir, imagefile.Name(out, ext))
	full := filepath.Join(a.dataDir, filepath.FromSlash(rel))
	// A file that is already there may be unused and old enough for the sweep
	// (internal/jobs) to remove; touching it keeps it until our row commits.
	now := time.Now()
	if err := os.Chtimes(full, now, now); errors.Is(err, os.ErrNotExist) {
		if err := writeFileAtomic(full, out); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return rel, nil
}

// storedFile is where a stored image path in dir lives on disk, or "" for a
// path outside dir (the database is trusted, but not that much).
func (a *API) storedFile(dir, rel string) string {
	if a.dataDir == "" || path.Dir(rel) != dir || imagefile.ContentType(path.Ext(rel)) == "" {
		return ""
	}
	return filepath.Join(a.dataDir, filepath.FromSlash(rel))
}

// serveFile serves a stored image. Its name is a content hash, so it is the ETag.
func serveFile(w http.ResponseWriter, r *http.Request, full, rel, cacheControl string) error {
	f, err := os.Open(full)
	if errors.Is(err, os.ErrNotExist) {
		log.Printf("stored file %s is missing", rel)
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", imagefile.ContentType(path.Ext(rel)))
	h.Set("ETag", `"`+strings.TrimSuffix(path.Base(rel), path.Ext(rel))+`"`)
	h.Set("Cache-Control", cacheControl)
	http.ServeContent(w, r, "", info.ModTime(), f)
	return nil
}

func writeFileAtomic(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".upload-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
