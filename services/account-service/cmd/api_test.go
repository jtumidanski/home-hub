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

	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/householdpreference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/invitation"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/retention"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/database"
)

var identityRoutes = []string{
	"GET /api/v1/contexts/current",
	"POST /api/v1/tenants",
	"GET /api/v1/tenants/{id}",
	"POST /api/v1/households",
	"GET /api/v1/invitations/mine",
	"POST /api/v1/invitations/{id}/accept",
	"POST /api/v1/invitations/{id}/decline",
}

func setupRouter(t *testing.T) (*mux.Router, *authtest.Env, *authtest.FakeChecker) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	for _, migrate := range []func(*gorm.DB) error{
		tenant.Migration,
		household.Migration,
		membership.Migration,
		preference.Migration,
		householdpreference.Migration,
		invitation.Migration,
		retention.Migration,
	} {
		if err := migrate(db); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	}

	env := authtest.NewEnv(t)
	fc := authtest.NewFakeChecker()
	router := mux.NewRouter()
	mountAPI(router, l, env.Validator, fc, apiDeps{DB: db})
	return router, env, fc
}

func TestMainRoutesGuarded(t *testing.T) {
	router, env, fc := setupRouter(t)
	authtest.AssertRoutesGuarded(t, router, env, fc, identityRoutes...)
}

func TestSplitPathsUseTheIntendedMiddleware(t *testing.T) {
	router, env, fc := setupRouter(t)
	token := env.AgentToken(t, sharedauth.Claims{UserID: uuid.New(), Email: "user@example.com"})

	serve := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req.Header.Set("X-Tenant-ID", uuid.NewString())
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	main := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/households"},
		{http.MethodGet, "/api/v1/tenants"},
		{http.MethodGet, "/api/v1/invitations?filter[householdId]=" + uuid.NewString()},
		{http.MethodPost, "/api/v1/invitations"},
		{http.MethodDelete, "/api/v1/invitations/" + uuid.NewString()},
	}
	for _, tt := range main {
		t.Run("checked "+tt.method+" "+tt.path, func(t *testing.T) {
			before := len(fc.Calls())
			rec := serve(tt.method, tt.path, "")
			if rec.Code != http.StatusForbidden {
				t.Errorf("status %d, want 403: %s", rec.Code, rec.Body.String())
			}
			if n := len(fc.Calls()) - before; n != 1 {
				t.Errorf("%d membership checks, want 1", n)
			}
		})
	}

	identity := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/contexts/current", ""},
		{http.MethodPost, "/api/v1/tenants", `{"data":{"type":"tenants","attributes":{"name":"Mine"}}}`},
		{http.MethodGet, "/api/v1/tenants/" + uuid.NewString(), ""},
		{http.MethodPost, "/api/v1/households", `{"data":{"type":"households","attributes":{"name":"Home","timezone":"UTC","units":"metric"}}}`},
		{http.MethodGet, "/api/v1/invitations/mine", ""},
		{http.MethodPost, "/api/v1/invitations/" + uuid.NewString() + "/accept", ""},
		{http.MethodPost, "/api/v1/invitations/" + uuid.NewString() + "/decline", ""},
	}
	for _, tt := range identity {
		t.Run("identity "+tt.method+" "+tt.path, func(t *testing.T) {
			before := len(fc.Calls())
			rec := serve(tt.method, tt.path, tt.body)
			if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusMethodNotAllowed {
				t.Errorf("status %d: %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "context_forbidden") {
				t.Errorf("body %s, want no context_forbidden", rec.Body.String())
			}
			if n := len(fc.Calls()) - before; n != 0 {
				t.Errorf("%d membership checks, want 0", n)
			}

			anonymous := httptest.NewRecorder()
			router.ServeHTTP(anonymous, httptest.NewRequest(tt.method, tt.path, nil))
			if anonymous.Code != http.StatusUnauthorized {
				t.Errorf("without a cookie: status %d, want 401", anonymous.Code)
			}
		})
	}
}
