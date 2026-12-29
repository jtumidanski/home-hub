package main

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/categoryclient"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/ingredient"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/normalization"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/objectstore"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/plan"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/planitem"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipe"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipeimage"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB         *gorm.DB
	Categories *categoryclient.Client
	Store      objectstore.Store
	Reaper     *recipeimage.ObjectReaper
}

// mountAPI mounts the public API. Every route requires membership of the
// selected tenant and household. Parsing changes nothing, so read-only agent
// tokens may call it despite the POST.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc,
		sharedauth.WithReadOnlyRoute(http.MethodPost, "/api/v1/recipes/parse"),
	))

	recipe.InitializeRoutes(d.DB)(l, si, api)
	ingredient.InitializeRoutes(d.DB, d.Categories)(l, si, api)
	normalization.InitializeRoutes(d.DB)(l, si, api)
	plan.InitializeRoutes(d.DB, d.Categories)(l, si, api)
	planitem.InitializeRoutes(d.DB, plan.NewPlanProvider(d.DB), plan.NewRecipeValidator(d.DB))(l, si, api)
	recipeimage.InitializeRoutes(d.DB, d.Store, recipe.ImageVisibility(d.DB), d.Reaper)(l, si, api)
}
