package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"inkwell/internal/auth"
)

// Error is a client-facing failure. Handlers return it; any other error is
// logged and answered with a generic 500, so internals never reach the client.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func BadRequest(msg string) *Error   { return &Error{http.StatusBadRequest, "bad_request", msg} }
func Unauthorized(msg string) *Error { return &Error{http.StatusUnauthorized, "unauthorized", msg} }
func Forbidden(msg string) *Error    { return &Error{http.StatusForbidden, "forbidden", msg} }
func NotFound(msg string) *Error     { return &Error{http.StatusNotFound, "not_found", msg} }
func Conflict(msg string) *Error     { return &Error{http.StatusConflict, "conflict", msg} }

var errInternal = &Error{http.StatusInternalServerError, "internal", "Interner Fehler"}

// errBusy answers a password check that found too many others waiting (auth.ErrBusy).
var errBusy = &Error{http.StatusServiceUnavailable, "busy", "Gerade melden sich zu viele an. Bitte versuch es gleich noch einmal."}

type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (fn handlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := fn(w, r); err != nil {
		writeError(w, r, err)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if errors.Is(err, auth.ErrBusy) {
		e = errBusy
	} else if !errors.As(err, &e) {
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		e = errInternal
	}
	// An error must not be cached under the ETag the middleware already set.
	w.Header().Del("ETag")
	w.Header().Set("Cache-Control", "no-store")
	writeJSONStatus(w, e.Status, struct {
		Error *Error `json:"error"`
	}{e})
}

func writeJSON(w http.ResponseWriter, v any) {
	writeJSONStatus(w, http.StatusOK, v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}
