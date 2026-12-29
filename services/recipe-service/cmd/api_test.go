package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
)

func setupRouter(t *testing.T, grants ...authtest.Call) (*mux.Router, *authtest.Env, *authtest.FakeChecker) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	env := authtest.NewEnv(t)
	fc := authtest.NewFakeChecker(grants...)
	router := mux.NewRouter()
	mountAPI(router, l, env.Validator, fc, apiDeps{DB: db})
	return router, env, fc
}

func TestRoutesGuarded(t *testing.T) {
	router, env, fc := setupRouter(t)
	authtest.AssertRoutesGuarded(t, router, env, fc)
}

func TestReadAgentMayParse(t *testing.T) {
	grant := authtest.Call{UserID: uuid.New(), TenantID: uuid.New(), HouseholdID: uuid.New()}
	router, env, _ := setupRouter(t, grant)
	token := env.AgentToken(t, sharedauth.Claims{
		UserID:      grant.UserID,
		TenantID:    grant.TenantID,
		HouseholdID: grant.HouseholdID,
		TokenUse:    sharedauth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: sharedauth.AccessRead,
	})

	serve := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	write := serve("/api/v1/recipes", `{"data":{"type":"recipes","attributes":{"title":"Soup","source":"Boil."}}}`)
	if write.Code != http.StatusForbidden || !strings.Contains(write.Body.String(), "context_forbidden") {
		t.Errorf("POST /recipes: status %d body %s, want 403 context_forbidden", write.Code, write.Body.String())
	}

	parse := serve("/api/v1/recipes/parse", `{"data":{"type":"recipe-parse","attributes":{"source":"Boil water."}}}`)
	if parse.Code != http.StatusOK {
		t.Errorf("POST /recipes/parse: status %d, want 200: %s", parse.Code, parse.Body.String())
	}
}
