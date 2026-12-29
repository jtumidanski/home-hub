package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/workout-service/internal/exercise"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/performance"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/planneditem"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/region"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/summary"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/theme"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/today"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/week"
	"github.com/jtumidanski/home-hub/services/workout-service/internal/weekview"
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

	// Order matters: more specific routes before generic
	// /workouts/weeks/{weekStart}/... routes.
	today.InitializeRoutes(d.DB)(l, si, api)
	summary.InitializeRoutes(d.DB)(l, si, api)
	performance.InitializeRoutes(d.DB)(l, si, api)
	weekview.InitializeRoutes(d.DB)(l, si, api)
	planneditem.InitializeRoutes(d.DB)(l, si, api)
	week.InitializeRoutes(d.DB)(l, si, api)
	exercise.InitializeRoutes(d.DB)(l, si, api)
	region.InitializeRoutes(d.DB)(l, si, api)
	theme.InitializeRoutes(d.DB)(l, si, api)
}
