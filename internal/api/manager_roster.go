package api

import "net/http"

func (a *API) routeManagerRoster(manager func(handlerFunc) http.Handler) {}
