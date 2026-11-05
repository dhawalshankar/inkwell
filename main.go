package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"inkwell/internal/api"
	"inkwell/internal/cards"
	"inkwell/internal/store"
)

type config struct {
	dataDir   string
	webDir    string
	port      string
	publicURL string
	// Where cards are synced from: the Lorcast API, or a directory like testdata/lorcast.
	lorcast  string
	cardSync bool
}

func (c config) userAgent() string { return "Inkwell (+" + c.publicURL + ")" }

func (c config) images(st *store.Store) *cards.Images {
	return &cards.Images{Dir: filepath.Join(c.dataDir, "cache", "cards"), Store: st, UserAgent: c.userAgent()}
}

func main() {
	cfg := config{
		dataDir:   envOr("DATA_DIR", "data"),
		webDir:    envOr("WEB_DIR", "web/dist"),
		port:      envOr("PORT", "8080"),
		publicURL: strings.TrimRight(envOr("PUBLIC_URL", "https://inkwell.siebert.ai"), "/"),
		lorcast:   envOr("LORCAST_URL", "https://api.lorcast.com/v0"),
		cardSync:  os.Getenv("CARD_SYNC") != "off",
	}
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.dataDir, "inkwell.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	if len(os.Args) > 1 {
		if err := runCommand(st, cfg, os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := seedOnStart(context.Background(), st, os.Getenv("SEED")); err != nil {
		log.Fatal(err)
	}

	images := cfg.images(st)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           routes(st, cfg, images),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.cardSync {
		go cards.Keep(ctx, st, cards.NewSource(cfg.lorcast, cfg.userAgent()), images)
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("listening on %s", httpSrv.Addr)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-drained
}

func runCommand(st *store.Store, cfg config, args []string) error {
	switch args[0] {
	case "seed":
		dir := demoDir
		if len(args) > 1 {
			dir = args[1]
		}
		return seed(context.Background(), st, dir)
	case "cards-sync":
		// From $LORCAST_URL, or the URL or directory given.
		from := cfg.lorcast
		if len(args) > 1 {
			from = args[1]
		}
		res, err := cards.Sync(context.Background(), st, cards.NewSource(from, cfg.userAgent()))
		if err != nil {
			return fmt.Errorf("cards-sync %s: %w", from, err)
		}
		cfg.images(st).Forget(res.ChangedImages)
		log.Printf("synced %d cards in %d sets from %s", res.Cards, res.Sets, from)
		return nil
	default:
		return fmt.Errorf("unknown command %q (known: seed, cards-sync)", args[0])
	}
}

// The fixture league as numbered files, for `seed` and SEED=demo.
const demoDir = "testdata/demo"

func seed(ctx context.Context, st *store.Store, dir string) error {
	loaded, err := st.SeedDemo(ctx, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("seed %s: %w", dir, err)
	}
	if len(loaded) == 0 {
		log.Printf("seed %s: demo data is up to date", dir)
	} else {
		log.Printf("seed %s: loaded %s", dir, strings.Join(loaded, ", "))
	}
	return nil
}

// seedOnStart runs the demo seed when SEED is set, which only the staging stack
// does (.doco-cd.yml). "demo" fills an empty database with the fixture league
// and later adds new demo files to it; a database the demo seed didn't fill
// (real data, e.g. a copy of production) is left alone. Nothing is deleted.
func seedOnStart(ctx context.Context, st *store.Store, mode string) error {
	switch mode {
	case "":
		return nil
	case "demo":
		err := seed(ctx, st, demoDir)
		if errors.Is(err, store.ErrNotEmpty) {
			log.Printf("SEED=demo: database has data the demo seed didn't load, not seeding")
			return nil
		}
		return err
	default:
		return fmt.Errorf("unknown SEED %q (known: demo)", mode)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func routes(st *store.Store, cfg config, images *cards.Images) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	a := api.New(st, cfg.publicURL)
	mux.Handle("/api/", a)
	mux.Handle("GET /calendar.ics", a)
	mux.Handle("GET /media/cards/{id}", images)
	mux.Handle("/", &spa{dir: cfg.webDir, publicURL: cfg.publicURL, lookup: a})
	return secureHeaders(mux)
}

// Only 'self': third-party content (card images, map tiles) must be proxied
// through our origin rather than allowed here. The style nonce is for the
// <style> elements Radix injects at runtime (scroll lock); see spa.go.
func contentSecurityPolicy(styleNonce string) string {
	style := "style-src 'self'"
	if styleNonce != "" {
		style += " 'nonce-" + styleNonce + "'"
	}
	return "default-src 'self'; script-src 'self'; " + style + "; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; " +
		"base-uri 'self'; form-action 'self'; frame-ancestors 'self'"
}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := w.Header()
		hdr.Set("Content-Security-Policy", contentSecurityPolicy(""))
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		hdr.Set("X-Frame-Options", "SAMEORIGIN")
		h.ServeHTTP(w, r)
	})
}
