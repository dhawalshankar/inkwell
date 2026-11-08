package api

import "net/http"

func (a *API) routeAdminSurveys(admin func(handlerFunc) http.Handler) {}
