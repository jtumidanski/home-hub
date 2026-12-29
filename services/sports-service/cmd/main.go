package main

import (
	"context"
	"time"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/config"
	"github.com/jtumidanski/home-hub/services/sports-service/internal/espn"
	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "sports-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	client := espn.NewClient(cfg.NFLProviderBaseURL, nil, l)
	svc := scoreboard.NewService(client, time.Now)
	authValidator := sharedauth.NewValidator(l, cfg.JWKSURL)
	si := server.GetServerInformation()

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			api := router.PathPrefix("/api/v1").Subrouter()
			api.Use(sharedauth.LegacyMiddleware(l, authValidator))

			scoreboard.InitializeRoutes(svc)(l, si, api)
		}).
		Run()
}
