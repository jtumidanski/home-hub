package main

import (
	"context"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/weather-service/internal/config"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/forecast"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/locationofinterest"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/openmeteo"
	"github.com/jtumidanski/home-hub/services/weather-service/internal/refresh"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "weather-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	sharedauth.MustHaveInternalToken(l, cfg.InternalToken)

	// Migration order matters: locations_of_interest must exist before
	// forecast.Migration adds the FK on weather_caches.location_id.
	db := database.Connect(l, cfg.DB,
		database.SetMigrations(
			locationofinterest.Migration,
			forecast.Migration,
		),
	)

	client := openmeteo.NewClient()
	authValidator := sharedauth.NewValidator(l, cfg.JWKSURL)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker := sharedauth.NewHTTPChecker(cfg.AccountServiceURL, cfg.InternalToken)
	if err := checker.WaitReady(ctx, l); err != nil {
		l.WithError(err).Fatal("membership check unavailable")
	}

	go refresh.StartRefreshLoop(ctx, db, client, cfg.RefreshInterval, l)

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			mountAPI(router, l, authValidator, checker, apiDeps{DB: db, Client: client, CacheTTL: cfg.CacheTTL})
		}).
		Run()
}
