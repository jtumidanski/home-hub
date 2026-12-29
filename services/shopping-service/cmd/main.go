package main

import (
	"context"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/shopping-service/internal/config"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/item"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/list"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/wishlist"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "shopping-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	sharedauth.MustHaveInternalToken(l, cfg.InternalToken)

	db := database.Connect(l, cfg.DB,
		database.WithHouseholdFilter(),
		database.SetMigrations(
			list.Migration,
			item.Migration,
			wishlist.Migration,
		),
	)

	authValidator := sharedauth.NewValidator(l, cfg.JWKSURL)

	checker := sharedauth.NewHTTPChecker(cfg.AccountServiceURL, cfg.InternalToken)
	if err := checker.WaitReady(context.Background(), l); err != nil {
		l.WithError(err).Fatal("membership check unavailable")
	}

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			mountAPI(router, l, authValidator, checker, apiDeps{DB: db, CategoryURL: cfg.CategoryServiceURL, RecipeURL: cfg.RecipeServiceURL})
		}).
		Run()
}
