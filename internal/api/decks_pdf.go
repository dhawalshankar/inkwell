package api

import "net/http"

func (a *API) deckPDF(w http.ResponseWriter, r *http.Request) error {
	return NotFound("Deck nicht gefunden.")
}
