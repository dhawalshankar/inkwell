package api

import "net/http"

func (a *API) routeManagerSchedule(manager func(handlerFunc) http.Handler) {}
