package main

import (
	"context"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/services/dashboard-service/internal/config"
	"github.com/jtumidanski/home-hub/services/dashboard-service/internal/dashboard"
	"github.com/jtumidanski/home-hub/services/dashboard-service/internal/events"
	"github.com/jtumidanski/home-hub/services/dashboard-service/internal/retention"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	kcons "github.com/jtumidanski/home-hub/shared/go/kafka/consumer"
	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func main() {
	l := logging.NewLogger()
	cfg := config.Load()

	shutdownTracing := logging.InitTracing(l, "dashboard-service")
	defer func() { _ = shutdownTracing(context.Background()) }()

	db := database.Connect(l, cfg.DB,
		database.SetMigrations(dashboard.Migration),
	)

	authValidator := sharedauth.NewValidator(l, cfg.JWKSURL)
	si := server.GetServerInformation()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	kafkaHandler := events.NewHandler(l, db)
	kafkaMgr := kcons.New(kcons.Config{
		Brokers: cfg.KafkaBrokers,
		Topic:   cfg.TopicUserLifecycle,
		GroupID: cfg.KafkaConsumerGroup,
	}, kafkaHandler.Dispatch, l)
	go kafkaMgr.Run(ctx)
	defer func() { _ = kafkaMgr.Close() }()

	server.New(l).
		WithAddr(":" + cfg.Port).
		AddRouteInitializer(func(router *mux.Router) {
			if _, err := retention.Setup(ctx, l, db, router, cfg.AccountServiceURL, cfg.InternalToken, cfg.RetentionInterval); err != nil {
				l.WithError(err).Fatal("retention setup failed")
			}

			api := router.PathPrefix("/api/v1").Subrouter()
			api.Use(sharedauth.LegacyMiddleware(l, authValidator))

			dashboard.InitializeRoutes(db)(l, si, api)
		}).
		Run()
}
