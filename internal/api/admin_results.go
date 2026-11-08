package api

import "net/http"

func (a *API) routeAdminResults(admin func(handlerFunc) http.Handler) {}
