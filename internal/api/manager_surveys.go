package api

import "net/http"

func (a *API) routeManagerSurveys(manager func(handlerFunc) http.Handler) {}
