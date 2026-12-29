package main

import (
	"context"
	"time"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/config"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

// writeTimeout leaves room for a tool that makes several downstream calls.
const writeTimeout = 60 * time.Second

func main() {
	l := logging.NewLogger()
	cfg, err := config.Load()
	if err != nil {
		l.WithError(err).Fatal("invalid configuration")
	}

	shutdownTracing := logging.InitTracing(l, "mcp-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	exchanger := authn.NewHTTPExchanger(cfg.AuthServiceURL, cfg.InternalToken)
	read, full := newMCPServer(), newMCPServer()

	server.New(l).
		WithAddr(":" + cfg.Port).
		WithWriteTimeout(writeTimeout).
		AddRouteInitializer(func(router *mux.Router) {
			mountMCP(router, l, exchanger, cfg.AllowedOrigins, read, full)
		}).
		Run()
}
