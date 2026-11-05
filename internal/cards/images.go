package cards

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"inkwell/internal/store"
)

// Images serves GET /media/cards/{id}: a card's image, fetched from Lorcast the
// first time it is asked for and kept in Dir.
type Images struct {
	Dir       string
	Store     *store.Store
	UserAgent string
	Client    *http.Client

	mu       sync.Mutex
	inflight map[string]*fetch
	slots    chan struct{}
	once     sync.Once
}

type fetch struct {
	done chan struct{}
	path string
	err  error
}

var cardID = regexp.MustCompile(`^crd_[0-9a-f]{32}$`)

const (
	maxImage = 4 << 20
	// Upstream fetches at once, so a deck page with 20 new cards doesn't hit Lorcast's CDN with 20.
	parallelFetches = 4
)

var imageTypes = map[string]string{".avif": "image/avif", ".webp": "image/webp", ".png": "image/png", ".jpg": "image/jpeg"}

func (im *Images) init() {
	im.once.Do(func() {
		im.inflight = map[string]*fetch{}
		im.slots = make(chan struct{}, parallelFetches)
		if im.Client == nil {
			im.Client = &http.Client{Timeout: 20 * time.Second}
		}
	})
}

func (im *Images) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	im.init()
	id := r.PathValue("id")
	if !cardID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	file, err := im.cached(r.Context(), id)
	if errors.Is(err, errNoImage) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("cards: image %s: %v", id, err)
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "card image unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", imageTypes[filepath.Ext(file)])
	// A changed image gets a new upstream URL, and the sync then drops the cached
	// copy; a week is how long a browser may keep showing the old one.
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeFile(w, r, file)
}

var errNoImage = errors.New("card has no image")

// cached is the path of the card's image in Dir, fetched first if needed. Concurrent
// requests for the same card share one fetch.
func (im *Images) cached(ctx context.Context, id string) (string, error) {
	for ext := range imageTypes {
		p := filepath.Join(im.Dir, id+ext)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	im.mu.Lock()
	f, ok := im.inflight[id]
	if !ok {
		f = &fetch{done: make(chan struct{})}
		im.inflight[id] = f
		go func() {
			// Not the request's context: a visitor leaving shouldn't waste the fetch.
			fctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			f.path, f.err = im.download(fctx, id)
			im.mu.Lock()
			delete(im.inflight, id)
			im.mu.Unlock()
			close(f.done)
		}()
	}
	im.mu.Unlock()
	select {
	case <-f.done:
		return f.path, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (im *Images) download(ctx context.Context, id string) (string, error) {
	raw, err := im.Store.CardImageURL(ctx, id)
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", errNoImage
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != ImageHost {
		return "", fmt.Errorf("image URL %q isn't on %s", raw, ImageHost)
	}
	ext := strings.ToLower(path.Ext(u.Path))
	if _, ok := imageTypes[ext]; !ok {
		return "", fmt.Errorf("image URL %q has an unknown type", raw)
	}

	select {
	case im.slots <- struct{}{}:
		defer func() { <-im.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", im.UserAgent)
	resp, err := im.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); !strings.HasPrefix(ct, "image/") {
		return "", fmt.Errorf("GET %s: content type %q", u, ct)
	}

	if err := os.MkdirAll(im.Dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(im.Dir, id+".*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxImage+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if n > maxImage {
		return "", fmt.Errorf("GET %s: image over %d bytes", u, maxImage)
	}
	final := filepath.Join(im.Dir, id+ext)
	return final, os.Rename(tmp.Name(), final)
}

// Forget drops cached images, after a sync found that they changed upstream.
func (im *Images) Forget(ids []string) {
	for _, id := range ids {
		if !cardID.MatchString(id) {
			continue
		}
		for ext := range imageTypes {
			if err := os.Remove(filepath.Join(im.Dir, id+ext)); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("cards: %v", err)
			}
		}
	}
}
