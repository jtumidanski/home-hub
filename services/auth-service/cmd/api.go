package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/auth-service/internal/apikey"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/config"
	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/oidcprovider"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/resource"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/user"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB     *gorm.DB
	Issuer *authjwt.Issuer
	OIDC   config.OIDCConfig
}

// mountAPI mounts the public API. There is no shared middleware: routes that
// need a user authenticate it from the access_token cookie themselves.
func mountAPI(router *mux.Router, l *logrus.Logger, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	api := router.PathPrefix("/api/v1").Subrouter()

	oidcprovider.InitializeRoutes(d.OIDC)(l, si, api)
	resource.InitializeRoutes(d.DB, d.Issuer, d.OIDC)(l, si, api)
	user.InitializeRoutes(d.DB, d.Issuer)(l, si, api)
	apikey.InitializeRoutes(d.DB, d.Issuer, mc)(l, si, api)
}
