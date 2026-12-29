package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	Scoreboard *scoreboard.Service
}

// mountAPI mounts the public API. Every route requires membership of the
// selected tenant and household.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc))

	scoreboard.InitializeRoutes(d.Scoreboard)(l, si, api)
}
