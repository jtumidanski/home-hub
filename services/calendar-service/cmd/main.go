package main

import (
	"context"
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/calendar-service/internal/config"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/connection"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/crypto"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/event"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/googlecal"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/oauthstate"
	calendarretention "github.com/jtumidanski/home-hub/services/calendar-service/internal/retention"
	"github.com/jtumidanski/home-hub/services/calendar-service/internal/source"
	calendarsync "github.com/jtumidanski/home-hub/services/calendar-service/internal/sync"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "calendar-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	sharedauth.MustHaveInternalToken(l, cfg.InternalToken)

	db := database.Connect(l, cfg.DB,
		database.SetMigrations(
			oauthstate.Migration,
			connection.Migration,
			source.Migration,
			event.Migration,
		),
	)

	enc, err := crypto.NewEncryptor(cfg.TokenEncryptionKey)
	if err != nil {
		log.Fatalf("failed to initialize token encryptor: %v", err)
	}

	gcClient := googlecal.NewClient(cfg.GoogleCalendarClientID, cfg.GoogleCalendarSecret, l)
	authValidator := sharedauth.NewValidator(l, cfg.JWKSURL)

	syncEngine := calendarsync.NewEngine(db, gcClient, enc, l)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker := sharedauth.NewHTTPChecker(cfg.AccountServiceURL, cfg.InternalToken)
	if err := checker.WaitReady(ctx, l); err != nil {
		l.WithError(err).Fatal("membership check unavailable")
	}

	go syncEngine.StartLoop(ctx, cfg.SyncInterval)

	syncTrigger := func(conn connection.Model) {
		syncEngine.SyncConnection(conn)
	}

	syncConnectionDirect := func(conn connection.Model) {
		syncEngine.SyncConnection(conn)
	}

	cascadeDelete := func(ctx context.Context, connectionID uuid.UUID) {
		syncEngine.DeleteConnectionData(ctx, connectionID)
	}

	ownerCheck := func(db *gorm.DB, l logrus.FieldLogger, r *http.Request, connID uuid.UUID) (uuid.UUID, error) {
		proc := connection.NewProcessor(l, r.Context(), db)
		conn, err := proc.ByIDProvider(connID)()
		if err != nil {
			return uuid.Nil, err
		}
		return conn.UserID(), nil
	}

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			if _, err := calendarretention.Setup(ctx, l, db, router, cfg.AccountServiceURL, cfg.InternalToken, cfg.RetentionInterval); err != nil {
				l.WithError(err).Fatal("retention setup failed")
			}

			mountAPI(router, l, authValidator, checker, apiDeps{
				DB:             db,
				GCClient:       gcClient,
				Encryptor:      enc,
				Config:         cfg,
				SyncTrigger:    syncTrigger,
				SyncConnection: syncConnectionDirect,
				CascadeDelete:  cascadeDelete,
				OwnerCheck:     ownerCheck,
			})
		}).
		Run()
}
