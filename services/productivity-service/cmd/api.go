package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/productivity-service/internal/reminder"
	"github.com/jtumidanski/home-hub/services/productivity-service/internal/reminder/dismissal"
	"github.com/jtumidanski/home-hub/services/productivity-service/internal/reminder/snooze"
	"github.com/jtumidanski/home-hub/services/productivity-service/internal/summary"
	"github.com/jtumidanski/home-hub/services/productivity-service/internal/task"
	"github.com/jtumidanski/home-hub/services/productivity-service/internal/task/restoration"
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

	task.InitializeRoutes(d.DB)(l, si, api)
	restoration.InitializeRoutes(d.DB)(l, si, api)
	reminder.InitializeRoutes(d.DB)(l, si, api)
	snooze.InitializeRoutes(d.DB)(l, si, api)
	dismissal.InitializeRoutes(d.DB)(l, si, api)
	summary.InitializeRoutes(d.DB)(l, si, api)
}
