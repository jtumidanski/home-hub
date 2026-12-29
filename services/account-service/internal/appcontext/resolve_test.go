package appcontext

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type seeded struct{ tenantID, householdID uuid.UUID }

// seedHome creates a tenant with one household that userID owns.
func seedHome(t *testing.T, db *gorm.DB, userID uuid.UUID) seeded {
	t.Helper()
	l, _ := test.NewNullLogger()
	ten, err := tenant.NewProcessor(l, context.Background(), db).Create("Tenant", userID)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	return addHome(t, db, ten.Id(), userID)
}

func addHome(t *testing.T, db *gorm.DB, tenantID, userID uuid.UUID) seeded {
	t.Helper()
	l, _ := test.NewNullLogger()
	hh, err := household.NewProcessor(l, context.Background(), db).Create(tenantID, "Home", "UTC", "metric")
	if err != nil {
		t.Fatalf("create household: %v", err)
	}
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(tenantID, hh.Id(), userID, "owner"); err != nil {
		t.Fatalf("create membership: %v", err)
	}
	return seeded{tenantID: tenantID, householdID: hh.Id()}
}

func setSavedHousehold(t *testing.T, db *gorm.DB, tenantID, userID, householdID uuid.UUID) {
	t.Helper()
	l, _ := test.NewNullLogger()
	p := preference.NewProcessor(l, context.Background(), db)
	pref, err := p.FindOrCreate(tenantID, userID)
	if err != nil {
		t.Fatalf("preference: %v", err)
	}
	if _, err := p.SetActiveHousehold(pref.Id(), householdID); err != nil {
		t.Fatalf("set active household: %v", err)
	}
}

func assertContext(t *testing.T, db *gorm.DB, hint, userID uuid.UUID, want seeded) {
	t.Helper()
	l, _ := test.NewNullLogger()
	resolved, err := Resolve(l, context.Background(), db, hint, userID, "")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Tenant.Id() != want.tenantID {
		t.Errorf("tenant %s, want %s", resolved.Tenant.Id(), want.tenantID)
	}
	if resolved.ActiveHousehold == nil || resolved.ActiveHousehold.Id() != want.householdID {
		t.Errorf("active household %v, want %s", resolved.ActiveHousehold, want.householdID)
	}
	pref, err := preference.NewProcessor(l, context.Background(), db).FindOrCreate(want.tenantID, userID)
	if err != nil {
		t.Fatalf("preference: %v", err)
	}
	if resolved.Preference.Id() != pref.Id() {
		t.Errorf("preference %s, want %s", resolved.Preference.Id(), pref.Id())
	}
}

func TestResolveHint(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()
	a := seedHome(t, db, userID)
	b := seedHome(t, db, userID)
	foreign := seedHome(t, db, uuid.New())

	tests := []struct {
		name string
		hint uuid.UUID
		want seeded
	}{
		{"hinted membership", b.tenantID, b},
		{"foreign hint", foreign.tenantID, a},
		{"no hint", uuid.Nil, a},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertContext(t, db, tt.hint, userID, tt.want)
		})
	}
}

func TestResolveSavedHousehold(t *testing.T) {
	t.Run("left household is replaced and persisted", func(t *testing.T) {
		db := setupTestDB(t)
		userID := uuid.New()
		first := seedHome(t, db, userID)
		left := addHome(t, db, first.tenantID, uuid.New())
		setSavedHousehold(t, db, first.tenantID, userID, left.householdID)

		assertContext(t, db, first.tenantID, userID, first)

		var pref preference.Entity
		if err := db.Where("user_id = ?", userID).First(&pref).Error; err != nil {
			t.Fatalf("preference: %v", err)
		}
		if pref.ActiveHouseholdId == nil || *pref.ActiveHouseholdId != first.householdID {
			t.Errorf("saved household %v, want %s", pref.ActiveHouseholdId, first.householdID)
		}
	})

	t.Run("valid household is unchanged", func(t *testing.T) {
		db := setupTestDB(t)
		userID := uuid.New()
		first := seedHome(t, db, userID)
		second := addHome(t, db, first.tenantID, userID)
		setSavedHousehold(t, db, first.tenantID, userID, second.householdID)

		assertContext(t, db, first.tenantID, userID, second)
	})
}

func TestResolveNoMemberships(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	other := seedHome(t, db, uuid.New())
	userID := uuid.New()

	for _, hint := range []uuid.UUID{uuid.Nil, other.tenantID, uuid.New()} {
		_, err := Resolve(l, context.Background(), db, hint, userID, "")
		if err == nil || err.Error() != "no memberships found for user "+userID.String() {
			t.Errorf("hint %s: error %v, want no memberships", hint, err)
		}
	}
}

func TestContextHandlerUsesTenantHeaderAsHint(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	env := authtest.NewEnv(t)
	router := mux.NewRouter()
	router.Use(sharedauth.IdentityMiddleware(l, env.Validator))
	InitializeIdentityRoutes(db)(l, server.GetServerInformation(), router)

	userID := uuid.New()
	seedHome(t, db, userID)
	b := seedHome(t, db, userID)

	req := httptest.NewRequest(http.MethodGet, "/contexts/current", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: env.BrowserToken(t, userID)})
	req.Header.Set("X-Tenant-ID", b.tenantID.String())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), b.householdID.String()) {
		t.Errorf("body %s, want household %s", w.Body.String(), b.householdID)
	}
}
