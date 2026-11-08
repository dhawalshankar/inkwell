package api

import (
	"net/http"
	"strconv"
	"strings"
)

// cached tags a public GET with the database's data_version, prefixed by the
// server's start time so a deploy that changes a response shape also changes
// its ETag. The version is read before the handler runs, so the body is never
// older than its tag.
func (a *API) cached(h http.Handler) http.Handler { return a.cachedAlso(nil, h) }

// cachedAlso is cached for a response that changes with something besides the
// data too, like the day: extra's value becomes part of the tag.
func (a *API) cachedAlso(extra func() string, h http.Handler) http.Handler {
	return handlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		version, err := a.store.DataVersion(r.Context())
		if err != nil {
			return err
		}
		tag := a.build + "-" + strconv.FormatInt(version, 36)
		if extra != nil {
			tag += "-" + extra()
		}
		etag := `W/"` + tag + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "no-cache")
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return nil
		}
		h.ServeHTTP(w, r)
		return nil
	})
}

func etagMatches(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(etag, "W/") {
			return true
		}
	}
	return false
}
