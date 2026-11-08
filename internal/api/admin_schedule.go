package api

import "net/http"

func (a *API) routeAdminSchedule(admin func(handlerFunc) http.Handler) {}
