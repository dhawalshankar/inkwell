package api

import "net/http"

func (a *API) routeAdminAnalytics(admin func(handlerFunc) http.Handler) {}
