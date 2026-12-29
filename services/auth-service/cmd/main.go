package main

import (
	"context"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/auth-service/internal/apikey"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/config"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/externalidentity"
	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/oidcprovider"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/refreshtoken"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/user"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "auth-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	sharedauth.MustHaveInternalToken(l, cfg.InternalToken)

	db := database.Connect(l, cfg.DB,
		database.SetMigrations(
			user.Migration,
			apikey.Migration,
			externalidentity.Migration,
			oidcprovider.Migration,
			refreshtoken.Migration,
		),
	)

	if err := user.MigrateAvatarData(db); err != nil {
		l.WithError(err).Fatal("failed to migrate avatar data")
	}

	issuer, err := authjwt.NewIssuer(cfg.JWTPrivateKey, cfg.JWTKeyID)
	if err != nil {
		l.WithError(err).Fatal("failed to initialize JWT issuer")
	}

	// No WaitReady: login must not depend on account-service. Only key creation
	// and key exchange use the checker, and they answer 503 until
	// account-service is reachable.
	checker := sharedauth.NewHTTPChecker(cfg.AccountServiceURL, cfg.InternalToken)

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			apikey.InitializeInternalRoutes(db, issuer, checker, cfg.InternalToken)(l, router)
			mountAPI(router, l, checker, apiDeps{DB: db, Issuer: issuer, OIDC: cfg.OIDC})
		}).
		Run()
}
