package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveGzip(t *testing.T, h http.Handler, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	compress(h).ServeHTTP(rec, req)
	return rec
}

func TestCompress(t *testing.T) {
	big := strings.Repeat("const ink = 'well';\n", 200)
	js := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Content-Length", "4000")
		io.WriteString(w, big)
	})
	rec := serveGzip(t, js, "Accept-Encoding", "br, gzip")
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Content-Length") != "" || rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers %v", rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(zr); string(got) != big {
		t.Fatalf("body changed: %d bytes", len(got))
	}

	for name, tc := range map[string]struct {
		h      http.Handler
		header []string
	}{
		"no gzip accepted": {js, nil},
		"gzip refused":     {js, []string{"Accept-Encoding", "gzip;q=0"}},
		"a range":          {js, []string{"Accept-Encoding", "gzip", "Range", "bytes=0-10"}},
		"a small body": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "2")
			io.WriteString(w, "{}")
		}), []string{"Accept-Encoding", "gzip"}},
		"an image": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/webp")
			io.WriteString(w, big)
		}), []string{"Accept-Encoding", "gzip"}},
		"an event stream": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, "event: state\ndata: {}\n\n")
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Errorf("flush: %v", err)
			}
		}), []string{"Accept-Encoding", "gzip"}},
		"not modified": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotModified)
		}), []string{"Accept-Encoding", "gzip"}},
	} {
		rec := serveGzip(t, tc.h, tc.header...)
		if rec.Header().Get("Content-Encoding") != "" {
			t.Errorf("%s: compressed", name)
		}
	}
}

func TestCompressedRoutes(t *testing.T) {
	h, _ := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("sitemap: %d %v", rec.Code, rec.Header())
	}
}
