package tenant_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func TestGetTenantVisibility(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	for _, migrate := range []func(*gorm.DB) error{tenant.Migration, household.Migration, membership.Migration} {
		if err := migrate(db); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	}
	router := mux.NewRouter()
	tenant.InitializeIdentityRoutes(db)(l, server.GetServerInformation(), router)

	creator, member := uuid.New(), uuid.New()
	ten, err := tenant.NewProcessor(l, context.Background(), db).Create("Visible", creator)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	hh, err := household.NewProcessor(l, context.Background(), db).Create(ten.Id(), "Home", "UTC", "metric")
	if err != nil {
		t.Fatalf("create household: %v", err)
	}
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(ten.Id(), hh.Id(), member, "viewer"); err != nil {
		t.Fatalf("create membership: %v", err)
	}

	tests := []struct {
		name       string
		userID     uuid.UUID
		tenantID   uuid.UUID
		wantStatus int
	}{
		{"member", member, ten.Id(), http.StatusOK},
		{"creator", creator, ten.Id(), http.StatusOK},
		{"stranger", uuid.New(), ten.Id(), http.StatusNotFound},
		{"unknown id", member, uuid.New(), http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/tenants/"+tt.tenantID.String(), nil)
			req = req.WithContext(tenantctx.WithContext(req.Context(), tenantctx.New(uuid.Nil, uuid.Nil, tt.userID)))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d: %s", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}
