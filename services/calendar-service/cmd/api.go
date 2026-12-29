package main

import (
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/calendar-service/internal/config"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/connection"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/crypto"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/event"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/googlecal"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/source"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type apiDeps struct {
	DB             *gorm.DB
	GCClient       *googlecal.Client
	Encryptor      *crypto.Encryptor
	Config         config.Config
	SyncTrigger    connection.SyncTrigger
	SyncConnection event.SyncConnectionFunc
	CascadeDelete  connection.CascadeDelete
	OwnerCheck     source.ConnectionOwnerChecker
}

// mountAPI mounts the public API. Every route except the Google OAuth
// callback requires membership of the selected tenant and household.
func mountAPI(router *mux.Router, l *logrus.Logger, v *sharedauth.Validator, mc sharedauth.MembershipChecker, d apiDeps) {
	si := server.GetServerInformation()

	// Public routes (no JWT required) — must be registered first
	publicAPI := router.PathPrefix("/api/v1").Subrouter()
	connection.InitializePublicRoutes(d.DB, d.GCClient, d.Encryptor, d.Config, d.SyncTrigger)(l, si, publicAPI)

	// Protected routes (JWT required)
	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(sharedauth.Middleware(l, v, mc))

	connection.InitializeRoutes(d.DB, d.GCClient, d.Encryptor, d.Config, d.SyncTrigger, d.CascadeDelete)(l, si, api)
	source.InitializeRoutes(d.DB, d.OwnerCheck)(l, si, api)
	event.InitializeRoutes(d.DB)(l, si, api)
	event.InitializeMutationRoutes(d.DB, d.GCClient, d.Encryptor, d.SyncConnection)(l, si, api)
}
