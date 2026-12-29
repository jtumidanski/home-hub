package household

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
)

func createTenant(t *testing.T, db *gorm.DB, createdBy uuid.UUID) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	ten, err := tenant.NewProcessor(l, context.Background(), db).Create("Tenant", createdBy)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	return ten.Id()
}

// seedMember adds a household to the tenant in which userID holds role.
func seedMember(t *testing.T, db *gorm.DB, tenantID, userID uuid.UUID, role string) {
	t.Helper()
	l, _ := test.NewNullLogger()
	hh, err := NewProcessor(l, context.Background(), db).Create(tenantID, "Existing", "UTC", "metric")
	if err != nil {
		t.Fatalf("create household: %v", err)
	}
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(tenantID, hh.Id(), userID, role); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

func countRows(t *testing.T, db *gorm.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := db.Table(table).Count(&n).Error; err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestCreateHouseholdAuthorization(t *testing.T) {
	userID := uuid.New()
	// Each setup returns the X-Tenant-ID header value.
	memberWith := func(role string) func(t *testing.T, db *gorm.DB) string {
		return func(t *testing.T, db *gorm.DB) string {
			tenantID := createTenant(t, db, uuid.New())
			seedMember(t, db, tenantID, userID, role)
			return tenantID.String()
		}
	}
	tests := []struct {
		name       string
		setup      func(t *testing.T, db *gorm.DB) string
		wantStatus int
	}{
		{"owner in tenant", memberWith("owner"), http.StatusCreated},
		{"admin", memberWith("admin"), http.StatusForbidden},
		{"viewer", memberWith("viewer"), http.StatusForbidden},
		{"stranger", func(t *testing.T, db *gorm.DB) string {
			tenantID := createTenant(t, db, uuid.New())
			seedMember(t, db, tenantID, uuid.New(), "owner")
			seedMember(t, db, createTenant(t, db, userID), userID, "owner")
			return tenantID.String()
		}, http.StatusForbidden},
		{"creator with no households", func(t *testing.T, db *gorm.DB) string {
			return createTenant(t, db, userID).String()
		}, http.StatusCreated},
		{"creator once a household exists", func(t *testing.T, db *gorm.DB) string {
			tenantID := createTenant(t, db, userID)
			seedMember(t, db, tenantID, uuid.New(), "owner")
			return tenantID.String()
		}, http.StatusForbidden},
		{"null creator", func(t *testing.T, db *gorm.DB) string {
			return createTenant(t, db, uuid.Nil).String()
		}, http.StatusForbidden},
		{"unknown tenant", func(*testing.T, *gorm.DB) string { return uuid.NewString() }, http.StatusForbidden},
		{"no tenant header", func(t *testing.T, db *gorm.DB) string {
			createTenant(t, db, userID)
			return ""
		}, http.StatusForbidden},
		{"malformed tenant header", func(t *testing.T, db *gorm.DB) string {
			createTenant(t, db, userID)
			return "not-a-uuid"
		}, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, db, _, _ := setupHandlerTest(t)
			header := tt.setup(t, db)
			before := countRows(t, db, "households")

			body := `{"data":{"type":"households","attributes":{"name":"My Home","timezone":"UTC","units":"metric"}}}`
			req := httptest.NewRequest(http.MethodPost, "/households", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/vnd.api+json")
			if header != "" {
				req.Header.Set("X-Tenant-ID", header)
			}
			req = withTenant(req, uuid.Nil, userID)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tt.wantStatus, w.Code, w.Body.String())
			}
			want := before
			if tt.wantStatus == http.StatusCreated {
				want++
				var owners int64
				if err := db.Table("memberships").Where("user_id = ? AND tenant_id = ? AND role = 'owner'", userID, header).Count(&owners).Error; err != nil {
					t.Fatalf("count owners: %v", err)
				}
				if owners == 0 {
					t.Error("expected the creator to be an owner")
				}
			}
			if got := countRows(t, db, "households"); got != want {
				t.Errorf("expected %d households, got %d", want, got)
			}
		})
	}
}

func TestCreateAuthorized_IsAtomic(t *testing.T) {
	l, _ := test.NewNullLogger()

	t.Run("membership insert failure", func(t *testing.T) {
		db := setupTestDB(t)
		userID := uuid.New()
		tenantID := createTenant(t, db, userID)
		boom := errors.New("forced membership failure")
		err := db.Callback().Create().Before("gorm:create").Register("test:fail", func(tx *gorm.DB) {
			if tx.Statement.Table == "memberships" {
				_ = tx.AddError(boom)
			}
		})
		if err != nil {
			t.Fatalf("register callback: %v", err)
		}

		_, err = NewProcessor(l, context.Background(), db).CreateAuthorized(tenantID, userID, "Home", "UTC", "metric")
		if !errors.Is(err, boom) {
			t.Fatalf("expected the insert error, got %v", err)
		}
		if n := countRows(t, db, "households"); n != 0 {
			t.Errorf("expected no household row, got %d", n)
		}
	})

	t.Run("validation failure", func(t *testing.T) {
		db := setupTestDB(t)
		userID := uuid.New()
		tenantID := createTenant(t, db, userID)

		_, err := NewProcessor(l, context.Background(), db).CreateAuthorized(tenantID, userID, "", "UTC", "metric")
		if !errors.Is(err, ErrNameRequired) {
			t.Fatalf("expected ErrNameRequired, got %v", err)
		}
		if n := countRows(t, db, "households"); n != 0 {
			t.Errorf("expected no household row, got %d", n)
		}
	})
}

func TestCreateAuthorized_ConcurrentFirstHousehold(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	l, _ := test.NewNullLogger()
	userID := uuid.New()
	tenantID := createTenant(t, db, userID)

	const n = 10
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, errs[i] = NewProcessor(l, context.Background(), db).CreateAuthorized(tenantID, userID, "Home", "UTC", "metric")
		})
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("call %d: %v", i, err)
		}
	}
	if got := countRows(t, db, "households"); got != n {
		t.Errorf("expected %d households, got %d", n, got)
	}
	var owned []struct{ Count int }
	err = db.Table("memberships").Select("COUNT(*) AS count").Where("role = 'owner'").Group("household_id").Find(&owned).Error
	if err != nil {
		t.Fatalf("group owners: %v", err)
	}
	if len(owned) != n {
		t.Errorf("expected %d households with an owner, got %d", n, len(owned))
	}
	for _, o := range owned {
		if o.Count != 1 {
			t.Errorf("expected 1 owner membership per household, got %d", o.Count)
		}
	}
}
