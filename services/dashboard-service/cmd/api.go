package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/dashboard-service/internal/dashboard"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB *gorm.DB
}

// mountAPI mounts the public API. Every route requires membership of the
// selected tenant and household.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc))

	dashboard.InitializeRoutes(d.DB)(l, si, api)
}
