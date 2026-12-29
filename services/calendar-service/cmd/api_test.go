package main

import (
	"testing"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
)

func TestRoutesGuarded(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	env := authtest.NewEnv(t)
	fc := authtest.NewFakeChecker()
	router := mux.NewRouter()
	mountAPI(router, l, env.Validator, fc, apiDeps{DB: db})
	authtest.AssertRoutesGuarded(t, router, env, fc, "GET /api/v1/calendar/connections/google/callback")
}
