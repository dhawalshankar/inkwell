package api

import "net/http"

func (a *API) routeAdminPlayoffs(admin func(handlerFunc) http.Handler) {}
