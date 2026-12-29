package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/weather-service/internal/forecast"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/geocoding"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/locationofinterest"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/openmeteo"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB       *gorm.DB
	Client   *openmeteo.Client
	CacheTTL time.Duration
}

// mountAPI mounts the public API. Every route requires membership of the
// selected tenant and household.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	makeWarmer := func(reqL logrus.FieldLogger, r *http.Request) locationofinterest.CacheWarmer {
		return forecast.NewProcessor(reqL, r.Context(), d.DB, d.Client, d.CacheTTL, nil)
	}

	makeResolver := func(reqL logrus.FieldLogger, r *http.Request) forecast.LocationResolver {
		return locationResolverAdapter{
			proc: locationofinterest.NewProcessor(reqL, r.Context(), d.DB, nil),
		}
	}

	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc))

	forecast.InitializeRoutes(d.DB, d.Client, d.CacheTTL, makeResolver)(l, si, api)
	geocoding.InitializeRoutes(d.Client)(l, si, api)
	locationofinterest.InitializeRoutes(d.DB, makeWarmer)(l, si, api)
}

// locationResolverAdapter bridges locationofinterest.Processor to the
// forecast.LocationResolver interface, avoiding an import cycle.
type locationResolverAdapter struct {
	proc *locationofinterest.Processor
}

func (a locationResolverAdapter) ResolveLocation(householdID, locationID uuid.UUID) (float64, float64, error) {
	m, err := a.proc.Get(householdID, locationID)
	if err != nil {
		if errors.Is(err, locationofinterest.ErrNotFound) {
			return 0, 0, forecast.ErrLocationNotFound
		}
		return 0, 0, err
	}
	return m.Latitude(), m.Longitude(), nil
}
