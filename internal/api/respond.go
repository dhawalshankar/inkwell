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
	// The request field the error is about, if it is about one, so a form can
	// show it there.
	Field   string `json:"field,omitempty"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func (e *Error) On(field string) *Error {
	c := *e
	c.Field = field
	return &c
}

func BadRequest(msg string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: msg}
}
func Unauthorized(msg string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: msg}
}
func Forbidden(msg string) *Error {
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Message: msg}
}
func NotFound(msg string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: msg}
}
func Conflict(msg string) *Error {
	return &Error{Status: http.StatusConflict, Code: "conflict", Message: msg}
}

var errInternal = &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Interner Fehler"}

// errBusy answers a password check that found too many others waiting (auth.ErrBusy).
var errBusy = &Error{Status: http.StatusServiceUnavailable, Code: "busy", Message: "Gerade melden sich zu viele an. Bitte versuch es gleich noch einmal."}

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
