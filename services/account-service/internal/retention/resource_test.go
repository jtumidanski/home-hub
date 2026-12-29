package retention

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	sharedretention "github.com/jtumidanski/home-hub/shared/go/retention"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

type fakeFanout struct {
	purges int
}

func (f *fakeFanout) Purge(context.Context, uuid.UUID, sharedretention.ScopeKind, uuid.UUID, sharedretention.Category, bool) (PurgeResult, error) {
	f.purges++
	return PurgeResult{RunId: uuid.New()}, nil
}

func (f *fakeFanout) ListRuns(context.Context, uuid.UUID, RunScope, string, string, string) ([]RunRest, error) {
	return nil, nil
}

func setupHandlerTest(t *testing.T) (*mux.Router, *gorm.DB, *fakeFanout) {
	t.Helper()
	db := setupTestDB(t)
	if err := membership.Migration(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	fan := &fakeFanout{}
	InitializeRoutes(db, fan)(l, server.GetServerInformation(), router)
	return router, db, fan
}

func seedMembership(t *testing.T, db *gorm.DB, tenantID, householdID, userID uuid.UUID, role string) {
	t.Helper()
	l, _ := test.NewNullLogger()
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(tenantID, householdID, userID, role); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

func serve(router http.Handler, tenant tenantctx.Tenant, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req.WithContext(tenantctx.WithContext(req.Context(), tenant)))
	return w
}

func TestPatchHouseholdPolicyAccess(t *testing.T) {
	tests := []struct {
		name, role, target string
		wantStatus         int
	}{
		{"owner", "owner", "mine", http.StatusOK},
		{"admin", "admin", "mine", http.StatusOK},
		{"viewer", "viewer", "mine", http.StatusForbidden},
		{"non-member", "owner", "other", http.StatusNotFound},
		{"household of the inactive tenant", "owner", "foreign", http.StatusNotFound},
		{"unknown", "owner", "unknown", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, db, _ := setupHandlerTest(t)
			tenantID, userID := uuid.New(), uuid.New()
			households := map[string]uuid.UUID{"mine": uuid.New(), "other": uuid.New(), "foreign": uuid.New(), "unknown": uuid.New()}
			seedMembership(t, db, tenantID, households["mine"], userID, tt.role)
			seedMembership(t, db, tenantID, households["other"], uuid.New(), "owner")
			seedMembership(t, db, uuid.New(), households["foreign"], userID, "owner")

			id := households[tt.target].String()
			body := `{"data":{"type":"retention-policies","id":"` + id + `","attributes":{"categories":{"` +
				string(sharedretention.CatProductivityCompletedTasks) + `":180}}}}`
			w := serve(router, tenantctx.New(tenantID, households["mine"], userID), http.MethodPatch, "/retention-policies/household/"+id, body)
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			var overrides int64
			if err := db.Model(&Entity{}).Count(&overrides).Error; err != nil {
				t.Fatalf("count: %v", err)
			}
			want := int64(0)
			if tt.wantStatus == http.StatusOK {
				want = 1
			}
			if overrides != want {
				t.Errorf("overrides %d, want %d", overrides, want)
			}
		})
	}
}

func TestPurgeHouseholdAccess(t *testing.T) {
	tests := []struct {
		name, role   string
		member       bool
		noActive     bool
		lookupBroken bool
		wantStatus   int
	}{
		{name: "owner", role: "owner", member: true, wantStatus: http.StatusAccepted},
		{name: "viewer", role: "viewer", member: true, wantStatus: http.StatusForbidden},
		{name: "non-member", wantStatus: http.StatusForbidden},
		{name: "no active household", role: "owner", member: true, noActive: true, wantStatus: http.StatusForbidden},
		{name: "lookup failure", lookupBroken: true, wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, db, fan := setupHandlerTest(t)
			tenantID, userID, householdID := uuid.New(), uuid.New(), uuid.New()
			if tt.member {
				seedMembership(t, db, tenantID, householdID, userID, tt.role)
			}
			if tt.lookupBroken {
				if err := db.Migrator().DropTable("memberships"); err != nil {
					t.Fatalf("drop: %v", err)
				}
			}
			active := householdID
			if tt.noActive {
				active = uuid.Nil
			}
			body := `{"data":{"type":"retention-purges","attributes":{"category":"` +
				string(sharedretention.CatProductivityCompletedTasks) + `","scope":"household"}}}`
			w := serve(router, tenantctx.New(tenantID, active, userID), http.MethodPost, "/retention-policies/purge", body)
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			wantPurges := 0
			if tt.wantStatus == http.StatusAccepted {
				wantPurges = 1
			}
			if fan.purges != wantPurges {
				t.Errorf("purges %d, want %d", fan.purges, wantPurges)
			}
		})
	}
}
