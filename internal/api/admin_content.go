package api

import "net/http"

func (a *API) routeAdminContent(admin func(handlerFunc) http.Handler) {}
