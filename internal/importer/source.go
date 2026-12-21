package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

// Source is the original site, live or recorded.
type Source interface {
	// JSON decodes the response to an API path such as "/api/table/1?season=2".
	JSON(ctx context.Context, path string, v any) error
	// File fetches a URL, absolute or relative to the site. contentType is sniffed
	// from data, not taken from the server.
	File(ctx context.Context, url string) (data []byte, contentType string, err error)
}

const (
	requestSpacing = 500 * time.Millisecond
	maxJSONBytes   = 10 << 20
	maxFileBytes   = 25 << 20
	retries        = 3
	maxRetryAfter  = time.Minute
)

type httpSource struct {
	base      *url.URL
	baseErr   error
	userAgent string
	client    *http.Client
	spacing   time.Duration
	backoff   time.Duration
	jsonLimit int64
	fileLimit int64

	// slot is held from wait until the response arrives, so requests never
	// overlap and next is only touched by the holder.
	slot chan struct{}
	next time.Time
}

// NewHTTP reads the site at base, at most two requests a second, from the
// site's own host and Google's image hosts only.
func NewHTTP(base, userAgent string) Source {
	h := &httpSource{userAgent: userAgent, spacing: requestSpacing, backoff: time.Second,
		jsonLimit: maxJSONBytes, fileLimit: maxFileBytes, slot: make(chan struct{}, 1)}
	h.base, h.baseErr = url.Parse(base)
	if h.baseErr == nil && (h.base.Scheme != "http" && h.base.Scheme != "https" || h.base.Host == "") {
		h.baseErr = fmt.Errorf("base URL %q is not http(s)", base)
	}
	h.client = &http.Client{
		Timeout: time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if err := h.allow(req.URL); err != nil {
				return err
			}
			return sleep(req.Context(), h.spacing)
		},
	}
	return h
}

// allow admits the base's scheme and host, and https from *.googleusercontent.com,
// where the original keeps most player photos.
func (h *httpSource) allow(u *url.URL) error {
	if u.Scheme == h.base.Scheme && u.Host == h.base.Host {
		return nil
	}
	if u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".googleusercontent.com") {
		return nil
	}
	return fmt.Errorf("%s: %w", u.Redacted(), errHostNotAllowed)
}

var errHostNotAllowed = errors.New("host not allowed")

// transportError is a failed connection or a body cut short: worth retrying,
// unlike a refused redirect or an oversized response.
type transportError struct{ err error }

func (e transportError) Error() string { return e.err.Error() }
func (e transportError) Unwrap() error { return e.err }

func (h *httpSource) JSON(ctx context.Context, path string, v any) error {
	body, err := h.get(ctx, path, "application/json", h.jsonLimit)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func (h *httpSource) File(ctx context.Context, rawURL string) ([]byte, string, error) {
	data, err := h.get(ctx, rawURL, "*/*", h.fileLimit)
	if err != nil {
		return nil, "", err
	}
	return data, http.DetectContentType(data), nil
}

func (h *httpSource) get(ctx context.Context, raw, accept string, limit int64) ([]byte, error) {
	if h.baseErr != nil {
		return nil, h.baseErr
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	u := h.base.ResolveReference(ref)
	if err := h.allow(u); err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		if err := h.wait(ctx); err != nil {
			return nil, err
		}
		body, resp, err := h.do(ctx, u, accept, limit)
		var transport transportError
		if errors.As(err, &transport) && ctx.Err() == nil && !errors.Is(err, errHostNotAllowed) && attempt < retries {
			if err := sleep(ctx, h.backoff<<attempt); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		switch code := resp.StatusCode; {
		case code == http.StatusOK:
			return body, nil
		case code == http.StatusNotFound:
			return nil, fmt.Errorf("GET %s: %w", u.Redacted(), ErrNotFound)
		case (code == http.StatusTooManyRequests || code >= 500) && attempt < retries:
			if err := sleep(ctx, h.retryDelay(resp.Header.Get("Retry-After"), attempt)); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("GET %s: %s", u.Redacted(), resp.Status)
		}
	}
}

func (h *httpSource) do(ctx context.Context, u *url.URL, accept string, limit int64) ([]byte, *http.Response, error) {
	defer h.answered() // Release after the response body closes, including on errors.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", h.userAgent)
	req.Header.Set("Accept", accept)
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, nil, transportError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, resp, nil
	}
	if resp.ContentLength > limit {
		return nil, nil, fmt.Errorf("GET %s: response over %d bytes", u.Redacted(), limit)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, transportError{err}
	}
	if int64(len(body)) > limit {
		return nil, nil, fmt.Errorf("GET %s: response over %d bytes", u.Redacted(), limit)
	}
	return body, resp, nil
}

// wait takes the request slot, shared by JSON and File, once spacing has
// passed since the previous response. Counting from the response rather than
// from a booked start time means a request that leaves late (a slow timer, a
// slow server) can't leave the next one less than spacing behind it.
func (h *httpSource) wait(ctx context.Context) error {
	select {
	case h.slot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := sleep(ctx, time.Until(h.next)); err != nil {
		<-h.slot
		return err
	}
	return nil
}

func (h *httpSource) answered() {
	h.next = time.Now().Add(h.spacing)
	<-h.slot
}

func (h *httpSource) retryDelay(retryAfter string, attempt int) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && s >= 0 {
		return min(time.Duration(s)*time.Second, maxRetryAfter)
	}
	return h.backoff << attempt
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// siteLayout is a recorded site in a directory: JSON responses named like the
// samples taken of the original (path without its leading "/", with "/?=&" as
// "_", plus ".json"), in api/ if that exists; files under files/ by the SHA-256
// of the URL as asked for. A response that was a 404 has no file. An archive
// also has a manifest.json that maps each file's source URL to its file.
type siteLayout struct {
	dir string
	// Relative to dir, like every name the layout gives.
	apiDir     string
	source     *url.URL
	archive    map[string]archivedFile
	archiveErr error
}

type archivedFile struct {
	name, sha256 string
	err          error
}

type archiveManifest struct {
	Source  string          `json:"source"`
	Players []manifestEntry `json:"players"`
	Teams   []manifestEntry `json:"teams"`
}

type manifestEntry struct {
	SourceURL *string `json:"sourceUrl"`
	File      *string `json:"file"`
	SHA256    string  `json:"sha256"`
}

func openLayout(dir string) siteLayout {
	l := siteLayout{dir: dir, apiDir: "."}
	if root, err := os.OpenRoot(dir); err == nil {
		if info, err := root.Stat("api"); err == nil && info.IsDir() {
			l.apiDir = "api"
		}
		root.Close()
	}
	data, err := l.read("manifest.json", "manifest.json", maxJSONBytes)
	if errors.Is(err, ErrNotFound) {
		return l
	}
	l.source, l.archive, l.archiveErr = readManifest(data, err)
	return l
}

func readManifest(data []byte, err error) (*url.URL, map[string]archivedFile, error) {
	if err != nil {
		return nil, nil, err
	}
	var m archiveManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, nil, fmt.Errorf("manifest.json: %w", err)
	}
	source, err := url.Parse(m.Source)
	if err != nil {
		return nil, nil, fmt.Errorf("manifest source: %w", err)
	}
	files := map[string]archivedFile{}
	for _, e := range append(m.Players, m.Teams...) {
		if e.SourceURL == nil || e.File == nil {
			continue
		}
		key, err := archiveKey(source, *e.SourceURL)
		if err != nil {
			return nil, nil, fmt.Errorf("manifest: %w", err)
		}
		if !filepath.IsLocal(filepath.FromSlash(*e.File)) {
			files[key] = archivedFile{err: fmt.Errorf("%s: manifest file %q is outside the archive", key, *e.File)}
			continue
		}
		files[key] = archivedFile{name: filepath.FromSlash(*e.File), sha256: e.SHA256}
	}
	return source, files, nil
}

func archiveKey(source *url.URL, rawURL string) (string, error) {
	ref, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	return source.ResolveReference(ref).String(), nil
}

var jsonNameReplacer = strings.NewReplacer("/", "_", "?", "_", "=", "_", "&", "_")

func (l siteLayout) jsonFile(path string) string {
	return filepath.Join(l.apiDir, jsonNameReplacer.Replace(strings.TrimPrefix(path, "/"))+".json")
}

func (l siteLayout) file(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return filepath.Join("files", hex.EncodeToString(sum[:]))
}

// read reads a file of the layout through an os.Root, so neither a name from
// the manifest nor a symlink in the directory can reach outside it.
func (l siteLayout) read(name, key string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(l.dir)
	if err == nil {
		defer root.Close()
		var f *os.File
		if f, err = root.Open(name); err == nil {
			defer f.Close()
			return readLimited(f, key, limit)
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", key, ErrNotFound)
	}
	return nil, err
}

func readLimited(f *os.File, key string, limit int64) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s: not a regular file of at most %d bytes", key, limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s: over %d bytes", key, limit)
	}
	return data, err
}

// archived is the archive's file for a URL; the manifest resolves relative URLs
// against its source.
func (l siteLayout) archived(rawURL string) (archivedFile, bool) {
	if l.archive == nil {
		return archivedFile{}, false
	}
	key, err := archiveKey(l.source, rawURL)
	if err != nil {
		return archivedFile{}, false
	}
	f, ok := l.archive[key]
	return f, ok
}

type dirSource struct{ layout siteLayout }

// NewDir reads a site recorded by Record (or written by hand, as the test
// fixture), or an archive of the original with a manifest.json.
func NewDir(dir string) Source { return dirSource{openLayout(dir)} }

func (d dirSource) JSON(_ context.Context, path string, v any) error {
	body, err := d.layout.read(d.layout.jsonFile(path), path, maxJSONBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func (d dirSource) File(_ context.Context, rawURL string) ([]byte, string, error) {
	if d.layout.archiveErr != nil {
		return nil, "", d.layout.archiveErr
	}
	if f, ok := d.layout.archived(rawURL); ok {
		if f.err != nil {
			return nil, "", f.err
		}
		data, err := d.layout.read(f.name, rawURL, maxFileBytes)
		if err != nil {
			return nil, "", err
		}
		if sum := sha256.Sum256(data); !strings.EqualFold(hex.EncodeToString(sum[:]), f.sha256) {
			return nil, "", fmt.Errorf("%s: %s doesn't match its sha256 in the manifest", rawURL, f.name)
		}
		return data, http.DetectContentType(data), nil
	}
	data, err := d.layout.read(d.layout.file(rawURL), rawURL, maxFileBytes)
	if err != nil {
		return nil, "", err
	}
	return data, http.DetectContentType(data), nil
}

type recorder struct {
	src    Source
	layout siteLayout
}

// Record passes src through and saves every response in dir, so NewDir(dir)
// replays the run offline.
func Record(src Source, dir string) Source { return recorder{src, openLayout(dir)} }

func (r recorder) JSON(ctx context.Context, path string, v any) error {
	var raw json.RawMessage
	if err := r.src.JSON(ctx, path, &raw); err != nil {
		return r.forget(r.layout.jsonFile(path), err)
	}
	if err := writeAtomic(filepath.Join(r.layout.dir, r.layout.jsonFile(path)), raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func (r recorder) File(ctx context.Context, rawURL string) ([]byte, string, error) {
	data, ct, err := r.src.File(ctx, rawURL)
	if err != nil {
		return nil, "", r.forget(r.layout.file(rawURL), err)
	}
	return data, ct, writeAtomic(filepath.Join(r.layout.dir, r.layout.file(rawURL)), data)
}

// forget removes what an earlier recording saved for a response that is now
// a 404, so a replay doesn't serve it.
func (r recorder) forget(name string, err error) error {
	if errors.Is(err, ErrNotFound) {
		if rerr := os.Remove(filepath.Join(r.layout.dir, name)); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			return rerr
		}
	}
	return err
}

func writeAtomic(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".record-*")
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
