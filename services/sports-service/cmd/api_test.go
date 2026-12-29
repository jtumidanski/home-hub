package main

import (
	"testing"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
)

func TestRoutesGuarded(t *testing.T) {
	l, _ := test.NewNullLogger()
	env := authtest.NewEnv(t)
	fc := authtest.NewFakeChecker()
	router := mux.NewRouter()
	// No handler is reached by a guarded router, so no dependencies are needed.
	mountAPI(router, l, env.Validator, fc, apiDeps{})
	authtest.AssertRoutesGuarded(t, router, env, fc)
}
