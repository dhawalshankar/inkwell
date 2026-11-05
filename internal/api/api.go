package api

import (
	"net/http"
	"strconv"
	"time"

	"inkwell/internal/store"
)

type API struct {
	store *store.Store
	build string
	mux   *http.ServeMux
}

func New(s *store.Store) *API {
	a := &API{
		store: s,
		build: strconv.FormatInt(time.Now().UnixNano(), 36),
		mux:   http.NewServeMux(),
	}
	a.mux.Handle("GET /api/table/{division}", a.cached(handlerFunc(a.table)))
	a.mux.Handle("GET /api/public/postseason", a.cached(handlerFunc(a.postseason)))
	a.mux.Handle("GET /api/", handlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		return NotFound("Unbekannter API-Pfad")
	}))
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.mux.ServeHTTP(w, r) }
