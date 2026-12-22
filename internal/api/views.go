package api

import (
	"context"
	"log"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"inkwell/internal/store"
)

// Views counts page views per day and path, cookieless: no IDs, addresses or
// user agents are kept. Counts are buffered and written by Flush, not per request.
type Views struct {
	store  *store.Store
	now    func() time.Time
	mu     sync.Mutex
	counts map[string]map[string]int
}

// maxViewPaths bounds the paths a day keeps apart, in memory and stored.
const maxViewPaths = 500

const viewFlushEvery = time.Minute

func NewViews(s *store.Store) *Views {
	return &Views{store: s, now: time.Now, counts: map[string]map[string]int{}}
}

// Count counts a view of p (a path, maybe with query or fragment) by r's
// visitor, unless the path isn't a public page or the visitor isn't a person.
func (v *Views) Count(r *http.Request, p string) {
	if p, ok := viewPath(p); ok && humanView(r) {
		v.add(p)
	}
}

func (v *Views) add(p string) {
	day := v.now().Format(time.DateOnly)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.addLocked(day, p, 1)
}

// Flush writes the buffered counts. Counts it couldn't write stay buffered.
func (v *Views) Flush(ctx context.Context) error {
	v.mu.Lock()
	counts := v.counts
	v.counts = map[string]map[string]int{}
	v.mu.Unlock()
	if len(counts) == 0 {
		return nil
	}
	err := v.store.AddPageViews(ctx, counts, maxViewPaths)
	if err != nil {
		v.mu.Lock()
		for day, paths := range counts {
			for p, n := range paths {
				v.addLocked(day, p, n)
			}
		}
		v.mu.Unlock()
	}
	return err
}

func (v *Views) addLocked(day, p string, n int) {
	paths := v.counts[day]
	if paths == nil {
		paths = map[string]int{}
		v.counts[day] = paths
	}
	if _, known := paths[p]; !known && len(paths) >= maxViewPaths {
		p = store.OtherPaths
	}
	paths[p] += n
}

// Run flushes every minute until ctx ends. The last flush is the caller's,
// once nothing counts any more.
func (v *Views) Run(ctx context.Context) {
	tick := time.NewTicker(viewFlushEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := v.Flush(ctx); err != nil && ctx.Err() == nil {
				log.Printf("page views: %v", err)
			}
		}
	}
}

// unviewed are first path segments that are never counted: not pages, private
// pages, and pages whose links carry tokens.
var unviewed = map[string]bool{
	"api": true, "media": true, "assets": true, "admin": true, "konto": true, "login": true,
	"passwort-reset": true, "account-signup": true, "roster": true, "manager-signup": true,
	"caster": true, "judge-test": true, "overlay": true, "r": true, "alter-link": true, "_kit": true, "healthz": true,
}

// viewPath is p as counted: without query and fragment, lowercased, cleaned,
// and only if it looks like a public page (up to three segments of slug
// characters) outside unviewed.
func viewPath(p string) (string, bool) {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if !strings.HasPrefix(p, "/") || len(p) > 120 {
		return "", false
	}
	p = path.Clean(strings.ToLower(p))
	if p == "/" {
		return p, true
	}
	segments := strings.Split(p[1:], "/")
	if len(segments) > 3 || unviewed[segments[0]] {
		return "", false
	}
	for _, s := range segments {
		if s == "" || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return "", false
		}
	}
	return p, true
}

var botMarkers = []string{"bot", "crawl", "spider", "slurp", "preview"}

// humanView tells a person's view from a bot's or a prefetch. A browser always
// sends a user agent.
func humanView(r *http.Request) bool {
	for _, h := range []string{"Sec-Purpose", "Purpose", "X-Purpose", "X-Moz"} {
		if strings.Contains(strings.ToLower(r.Header.Get(h)), "prefetch") {
			return false
		}
	}
	ua := strings.ToLower(r.UserAgent())
	if ua == "" {
		return false
	}
	for _, m := range botMarkers {
		if strings.Contains(ua, m) {
			return false
		}
	}
	return true
}

const (
	viewWindow   = 10 * time.Minute
	viewsPerAddr = 120
)

// view is the beacon the SPA sends on client-side navigation; the page it
// loaded with was counted when its HTML was served. It always answers 204, so
// it tells nothing about what was counted.
func (a *API) view(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if p, ok := viewPath(req.Path); ok && a.viewPage != nil && humanView(r) &&
		a.limits.take(a.now(), viewWindow, limitKey{"view-ip:" + clientIP(r), viewsPerAddr}) {
		if canonical, known := a.viewPage(r, p); known {
			a.views.add(canonical)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// page gives a beacon path's canonical path if the server knows the page;
// without it the beacon counts nothing.
func (a *API) WithViews(v *Views, page func(r *http.Request, path string) (canonical string, ok bool)) *API {
	a.views, a.viewPage = v, page
	return a
}

func (a *API) Views() *Views { return a.views }
