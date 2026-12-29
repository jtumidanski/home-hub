package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/appcontext"
	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/householdpreference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/invitation"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/retention"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB  *gorm.DB
	Fan retention.Fanout
}

// mountAPI mounts the public API as two subrouters with one prefix. The
// identity routes are about the user alone and check no membership; everything
// else requires membership of the selected tenant and household. The identity
// subrouter must be registered first: a path both serve with different methods
// falls through to the second.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	identity := router.PathPrefix("/api/v1").Subrouter()
	identity.Use(sharedauth.IdentityMiddleware(l, v))

	tenant.InitializeIdentityRoutes(d.DB)(l, si, identity)
	household.InitializeIdentityRoutes(d.DB)(l, si, identity)
	invitation.InitializeIdentityRoutes(d.DB)(l, si, identity)
	appcontext.InitializeIdentityRoutes(d.DB)(l, si, identity)

	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc))

	tenant.InitializeRoutes(d.DB)(l, si, api)
	household.InitializeRoutes(d.DB)(l, si, api)
	membership.InitializeRoutes(d.DB)(l, si, api)
	preference.InitializeRoutes(d.DB)(l, si, api)
	householdpreference.InitializeRoutes(d.DB)(l, si, api)
	invitation.InitializeRoutes(d.DB)(l, si, api)
	retention.InitializeRoutes(d.DB, d.Fan)(l, si, api)
}
