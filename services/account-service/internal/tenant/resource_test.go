package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupHandlerTest(t *testing.T) (*mux.Router, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	_ = db.AutoMigrate(&Entity{})
	if err := db.Exec("CREATE TABLE memberships (id text, tenant_id text, household_id text, user_id text, role text, created_at datetime)").Error; err != nil {
		t.Fatalf("create memberships: %v", err)
	}
	if err := db.Exec("CREATE TABLE households (id text, tenant_id text)").Error; err != nil {
		t.Fatalf("create households: %v", err)
	}

	router := mux.NewRouter()
	si := server.GetServerInformation()
	InitializeRoutes(db)(l, si, router)
	InitializeIdentityRoutes(db)(l, si, router)

	return router, db
}

func withTenant(r *http.Request, tenantID, userID uuid.UUID) *http.Request {
	ctx := tenantctx.WithContext(r.Context(), tenantctx.New(tenantID, uuid.Nil, userID))
	return r.WithContext(ctx)
}

func createTenantInDB(t *testing.T, db *gorm.DB, name string) Model {
	t.Helper()
	l, _ := test.NewNullLogger()
	p := NewProcessor(l, context.Background(), db)
	m, err := p.Create(name, uuid.New())
	if err != nil {
		t.Fatalf("failed to create tenant: %v", err)
	}
	return m
}

func TestHandlers(t *testing.T) {
	t.Run("POST /tenants", func(t *testing.T) {
		router, db := setupHandlerTest(t)
		userID := uuid.New()

		id := uuid.New()
		body := `{"data":{"type":"tenants","id":"` + id.String() + `","attributes":{"name":"Test Tenant"}}}`
		req := httptest.NewRequest(http.MethodPost, "/tenants", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req = withTenant(req, uuid.Nil, userID)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		var stored Entity
		if err := db.First(&stored).Error; err != nil {
			t.Fatalf("expected stored tenant: %v", err)
		}
		if stored.CreatedByUserId == nil || *stored.CreatedByUserId != userID {
			t.Errorf("expected created_by_user_id %s, got %v", userID, stored.CreatedByUserId)
		}

		if w.Code != http.StatusCreated {
			t.Errorf("expected status 201, got %d: %s", w.Code, w.Body.String())
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		data, ok := resp["data"].(map[string]interface{})
		if !ok {
			t.Fatal("expected data object in response")
		}
		if data["type"] != "tenants" {
			t.Errorf("expected type tenants, got %v", data["type"])
		}
	})

	t.Run("GET /tenants/{id}", func(t *testing.T) {
		tests := []struct {
			name       string
			setup      func(db *gorm.DB, userID uuid.UUID) uuid.UUID
			wantStatus int
		}{
			{
				name: "existing tenant",
				setup: func(db *gorm.DB, userID uuid.UUID) uuid.UUID {
					l, _ := test.NewNullLogger()
					p := NewProcessor(l, context.Background(), db)
					m, _ := p.Create("Lookup", userID)
					return m.Id()
				},
				wantStatus: http.StatusOK,
			},
			{
				name: "non-existent tenant",
				setup: func(_ *gorm.DB, _ uuid.UUID) uuid.UUID {
					return uuid.New()
				},
				wantStatus: http.StatusNotFound,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				router, db := setupHandlerTest(t)
				userID := uuid.New()
				id := tt.setup(db, userID)
				req := httptest.NewRequest(http.MethodGet, "/tenants/"+id.String(), nil)
				req = withTenant(req, uuid.Nil, userID)
				w := httptest.NewRecorder()

				router.ServeHTTP(w, req)

				if w.Code != tt.wantStatus {
					t.Errorf("expected status %d, got %d: %s", tt.wantStatus, w.Code, w.Body.String())
				}
			})
		}
	})

	t.Run("GET /tenants", func(t *testing.T) {
		router, db := setupHandlerTest(t)

		// Create a tenant and use its ID in the context
		ten := createTenantInDB(t, db, "List Tenant")

		req := httptest.NewRequest(http.MethodGet, "/tenants", nil)
		req = withTenant(req, ten.Id(), uuid.New())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
		}
	})
}
