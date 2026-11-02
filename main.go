package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type server struct {
	store  *Store
	webDir string
}

func main() {
	dataDir := envOr("DATA_DIR", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(dataDir, "inkwell.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	srv := &server{store: store, webDir: envOr("WEB_DIR", "web/dist")}
	httpSrv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           srv.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/public/table", s.table)
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.HandleFunc("GET /", s.spa)
	return mux
}

// spa serves the built frontend; unknown paths get index.html so client-side routes work on reload.
// Missing assets stay 404, so a tab still holding an old build's chunk names fails loudly.
func (s *server) spa(w http.ResponseWriter, r *http.Request) {
	clean := path.Clean("/" + r.URL.Path)
	name := filepath.Join(s.webDir, filepath.FromSlash(clean))
	isAsset := strings.HasPrefix(clean, "/assets/")
	if info, err := os.Stat(name); err == nil && !info.IsDir() {
		if isAsset {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFile(w, r, name)
		return
	}
	if isAsset {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

func (s *server) fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

type tableResponse struct {
	Season    *Season         `json:"season"`
	Divisions []DivisionTable `json:"divisions"`
}

func (s *server) table(w http.ResponseWriter, r *http.Request) {
	resp := tableResponse{Divisions: []DivisionTable{}}
	season, ok, err := s.store.CurrentSeason()
	if err != nil {
		s.fail(w, err)
		return
	}
	if ok {
		if resp.Divisions, err = s.store.Standings(season.ID); err != nil {
			s.fail(w, err)
			return
		}
		resp.Season = &season
	}
	writeJSON(w, resp)
}
