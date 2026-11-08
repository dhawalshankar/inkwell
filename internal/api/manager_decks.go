package api

import "net/http"

func (a *API) routeManagerDecks(manager func(handlerFunc) http.Handler) {}
