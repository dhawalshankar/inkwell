package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"html/template"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

type pageMeta struct {
	Title       string
	Description string
}

var defaultMeta = pageMeta{
	Title:       "Inkwell · Lorcana Teamliga",
	Description: "Tabelle, Spieltage und Ergebnisse der deutschen Lorcana-Teamliga.",
}

var pageMetas = map[string]pageMeta{
	"/tabelle": {
		Title:       "Tabelle · Inkwell",
		Description: "Der aktuelle Stand aller Divisionen der Lorcana-Teamliga.",
	},
	"/kalender": {
		Title:       "Kalender · Inkwell",
		Description: "Alle Spieltage und Matches der Lorcana-Teamliga, mit Ergebnissen und Streams.",
	},
}

// matchTitles looks up a match page's head; *api.API implements it.
type matchTitles interface {
	MatchTitle(r *http.Request, id int64) (title, description string, ok bool, err error)
}

var headTemplate = template.Must(template.New("head").Parse(`<title>{{.Title}}</title>
    <meta name="csp-nonce" content="{{.Nonce}}" />
    <meta name="description" content="{{.Description}}" />{{if .URL}}
    <link rel="canonical" href="{{.URL}}" />{{end}}
    <meta property="og:type" content="website" />
    <meta property="og:site_name" content="Inkwell" />
    <meta property="og:locale" content="de_DE" />
    <meta property="og:title" content="{{.Title}}" />
    <meta property="og:description" content="{{.Description}}" />
    {{- if .URL}}
    <meta property="og:url" content="{{.URL}}" />{{end}}`))

// spa serves the built frontend; unknown paths get index.html so client-side routes work on reload.
// Missing assets stay 404, so a tab still holding an old build's chunk names fails loudly.
type spa struct {
	dir       string
	publicURL string
	lookup    matchTitles
}

func (s *spa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	name := filepath.Join(s.dir, filepath.FromSlash(clean))
	isAsset := strings.HasPrefix(clean, "/assets/")
	if clean != "/index.html" {
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			if isAsset {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFile(w, r, name)
			return
		}
	}
	if isAsset {
		http.NotFound(w, r)
		return
	}
	s.index(w, r, clean)
}

// index is read per request rather than cached, so a rebuilt frontend is picked up
// without a restart; the file is small.
func (s *spa) index(w http.ResponseWriter, r *http.Request, clean string) {
	page, err := os.ReadFile(filepath.Join(s.dir, "index.html"))
	if err != nil {
		log.Printf("spa: %v", err)
		http.Error(w, "frontend not built", http.StatusServiceUnavailable)
		return
	}
	// Unknown paths get no canonical URL, so crawlers aren't invited to index them.
	meta, url := defaultMeta, ""
	if clean == "/" {
		url = s.publicURL + "/"
	} else if m, ok := pageMetas[clean]; ok {
		meta, url = m, s.publicURL+clean
	} else if m, ok := s.matchMeta(r, clean); ok {
		meta, url = m, s.publicURL+clean
	}
	nonce := base64.RawURLEncoding.EncodeToString(randomBytes(16))
	var head bytes.Buffer
	err = headTemplate.Execute(&head, struct {
		pageMeta
		URL   string
		Nonce string
	}{meta, url, nonce})
	if err != nil {
		log.Printf("spa: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy(nonce))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(spliceHead(page, head.Bytes()))
}

// matchMeta is the head of /match/{id} for an existing match. A failed lookup only
// costs the page its specific title, so it is logged and the default used.
func (s *spa) matchMeta(r *http.Request, clean string) (pageMeta, bool) {
	rest, found := strings.CutPrefix(clean, "/match/")
	if !found || s.lookup == nil {
		return pageMeta{}, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != rest {
		return pageMeta{}, false
	}
	title, description, ok, err := s.lookup.MatchTitle(r, id)
	if err != nil {
		log.Printf("spa: match %d: %v", id, err)
	}
	if !ok {
		return pageMeta{}, false
	}
	return pageMeta{Title: title + " · Inkwell", Description: description}, true
}

// spliceHead replaces the build's static <title> with the per-route head, or
// adds it before </head> if the build has no title.
func spliceHead(page, head []byte) []byte {
	if start := bytes.Index(page, []byte("<title>")); start >= 0 {
		if end := bytes.Index(page[start:], []byte("</title>")); end >= 0 {
			end += start + len("</title>")
			return concat(page[:start], head, page[end:])
		}
	}
	if i := bytes.Index(page, []byte("</head>")); i >= 0 {
		return concat(page[:i], head, []byte("\n  "), page[i:])
	}
	return page
}

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}
