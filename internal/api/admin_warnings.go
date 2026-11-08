package api

import "net/http"

func (a *API) routeAdminWarnings(admin func(handlerFunc) http.Handler) {}
