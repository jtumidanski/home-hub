package main

import (
	"context"
	"time"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/config"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/ratelimit"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

const (
	// writeTimeout leaves room for a tool that makes several downstream calls.
	writeTimeout = 60 * time.Second
	// Each key may make callsPerWindow tool calls in any rateWindow.
	callsPerWindow = 120
	rateWindow     = time.Minute
	serverVersion  = "1.0.0"
)

func main() {
	l := logging.NewLogger()
	cfg, err := config.Load()
	if err != nil {
		l.WithError(err).Fatal("invalid configuration")
	}

	shutdownTracing := logging.InitTracing(l, "mcp-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	exchanger := authn.NewHTTPExchanger(cfg.AuthServiceURL, cfg.InternalToken)
	read, full := tools.NewServers(tools.Deps{
		API: downstream.New(nil),
		URLs: tools.URLs{
			Account:  cfg.AccountServiceURL,
			Recipe:   cfg.RecipeServiceURL,
			Category: cfg.CategoryServiceURL,
			Shopping: cfg.ShoppingServiceURL,
		},
		Limiter: ratelimit.NewSlidingWindow(callsPerWindow, rateWindow),
		Log:     l,
	}, serverVersion)

	server.New(l).
		WithAddr(":" + cfg.Port).
		WithWriteTimeout(writeTimeout).
		AddRouteInitializer(func(router *mux.Router) {
			mountMCP(router, l, exchanger, cfg.AllowedOrigins, read, full)
		}).
		Run()
}
