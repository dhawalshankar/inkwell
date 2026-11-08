package api

import "net/http"

func (a *API) routeAdminBilling(admin func(handlerFunc) http.Handler) {}
