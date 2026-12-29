package preference_test

import (
	"bytes"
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
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	"github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupHandlerTest(t *testing.T) (*mux.Router, *gorm.DB, uuid.UUID, uuid.UUID) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	for _, migrate := range []func(*gorm.DB) error{preference.Migration, household.Migration, membership.Migration} {
		if err := migrate(db); err != nil {
			t.Fatalf("failed to migrate: %v", err)
		}
	}

	router := mux.NewRouter()
	si := server.GetServerInformation()
	preference.InitializeRoutes(db)(l, si, router)

	tenantID := uuid.New()
	userID := uuid.New()
	return router, db, tenantID, userID
}

func withTenant(r *http.Request, tenantID, userID uuid.UUID) *http.Request {
	ctx := tenantctx.WithContext(r.Context(), tenantctx.New(tenantID, uuid.Nil, userID))
	return r.WithContext(ctx)
}

// seedHousehold creates a household in tenantID that userID belongs to.
func seedHousehold(t *testing.T, db *gorm.DB, tenantID, userID uuid.UUID) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	hh, err := household.NewProcessor(l, context.Background(), db).Create(tenantID, "Home", "UTC", "metric")
	if err != nil {
		t.Fatalf("create household: %v", err)
	}
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(tenantID, hh.Id(), userID, "viewer"); err != nil {
		t.Fatalf("create membership: %v", err)
	}
	return hh.Id()
}

func seedPreference(t *testing.T, db *gorm.DB, tenantID, userID uuid.UUID) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	m, err := preference.NewProcessor(l, context.Background(), db).FindOrCreate(tenantID, userID)
	if err != nil {
		t.Fatalf("create preference: %v", err)
	}
	return m.Id()
}

func patchPreference(router http.Handler, tenantID, userID, id uuid.UUID, members string) *httptest.ResponseRecorder {
	body := `{"data":{"type":"preferences","id":"` + id.String() + `",` + members + `}}`
	req := httptest.NewRequest(http.MethodPatch, "/preferences/"+id.String(), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, withTenant(req, tenantID, userID))
	return w
}

func attributeForm(id string) string {
	return `"attributes":{"active_household_id":"` + id + `"}`
}

func relationshipForm(id string) string {
	return `"relationships":{"activeHousehold":{"data":{"type":"households","id":"` + id + `"}}}`
}

func TestGetPreferenceAutoCreates(t *testing.T) {
	router, _, tenantID, userID := setupHandlerTest(t)
	req := httptest.NewRequest(http.MethodGet, "/preferences", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, withTenant(req, tenantID, userID))
	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200: %s", w.Code, w.Body.String())
	}
}

func TestUpdatePreference(t *testing.T) {
	type ids struct{ mine, other, foreign, elsewhere uuid.UUID }
	theme := `"attributes":{"theme":"dark"}`
	tests := []struct {
		name       string
		members    func(h ids) string
		othersRow  bool
		wantStatus int
		wantTheme  string
		wantActive func(h ids) uuid.UUID
	}{
		{name: "own theme", members: func(ids) string { return theme }, wantStatus: http.StatusOK, wantTheme: "dark"},
		{
			name: "own household by attribute", members: func(h ids) string { return attributeForm(h.mine.String()) },
			wantStatus: http.StatusOK, wantActive: func(h ids) uuid.UUID { return h.mine },
		},
		{
			name: "own household by relationship", members: func(h ids) string { return relationshipForm(h.mine.String()) },
			wantStatus: http.StatusOK, wantActive: func(h ids) uuid.UUID { return h.mine },
		},
		{
			name: "theme and own household", members: func(h ids) string { return theme + "," + relationshipForm(h.mine.String()) },
			wantStatus: http.StatusOK, wantTheme: "dark", wantActive: func(h ids) uuid.UUID { return h.mine },
		},
		{
			name: "both forms agreeing", members: func(h ids) string { return attributeForm(h.mine.String()) + "," + relationshipForm(h.mine.String()) },
			wantStatus: http.StatusOK, wantActive: func(h ids) uuid.UUID { return h.mine },
		},
		{name: "both forms differing", members: func(h ids) string {
			return attributeForm(h.mine.String()) + "," + relationshipForm(h.elsewhere.String())
		}, wantStatus: http.StatusBadRequest},
		{name: "another user's row", members: func(ids) string { return theme }, othersRow: true, wantStatus: http.StatusNotFound},
		{
			name: "another user's row with own household", members: func(h ids) string { return attributeForm(h.mine.String()) },
			othersRow: true, wantStatus: http.StatusNotFound,
		},
		{name: "household not the caller's by attribute", members: func(h ids) string { return attributeForm(h.other.String()) }, wantStatus: http.StatusForbidden},
		{name: "household not the caller's by relationship", members: func(h ids) string { return relationshipForm(h.other.String()) }, wantStatus: http.StatusForbidden},
		{name: "caller's household in another tenant by attribute", members: func(h ids) string { return attributeForm(h.foreign.String()) }, wantStatus: http.StatusForbidden},
		{name: "caller's household in another tenant by relationship", members: func(h ids) string { return relationshipForm(h.foreign.String()) }, wantStatus: http.StatusForbidden},
		{name: "nil household id", members: func(ids) string { return attributeForm(uuid.Nil.String()) }, wantStatus: http.StatusForbidden},
		{name: "theme with forbidden household by attribute", members: func(h ids) string {
			return `"attributes":{"theme":"dark","active_household_id":"` + h.other.String() + `"}`
		}, wantStatus: http.StatusForbidden},
		{
			name: "theme with forbidden household by relationship", members: func(h ids) string { return theme + "," + relationshipForm(h.other.String()) },
			wantStatus: http.StatusForbidden,
		},
		{name: "empty theme", members: func(ids) string { return `"attributes":{"theme":""}` }, wantStatus: http.StatusBadRequest},
		{name: "empty theme with own household by attribute", members: func(h ids) string {
			return `"attributes":{"theme":"","active_household_id":"` + h.mine.String() + `"}`
		}, wantStatus: http.StatusBadRequest},
		{name: "empty theme with own household by relationship", members: func(h ids) string {
			return `"attributes":{"theme":""},` + relationshipForm(h.mine.String())
		}, wantStatus: http.StatusBadRequest},
		{
			name: "empty theme on another user's row", members: func(ids) string { return `"attributes":{"theme":""}` },
			othersRow: true, wantStatus: http.StatusNotFound,
		},
		{name: "malformed relationship id", members: func(ids) string { return relationshipForm("nope") }, wantStatus: http.StatusBadRequest},
		{
			name: "null relationship only", members: func(ids) string { return `"relationships":{"activeHousehold":{"data":null}}` },
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, db, tenantID, userID := setupHandlerTest(t)
			h := ids{
				mine:      seedHousehold(t, db, tenantID, userID),
				other:     seedHousehold(t, db, tenantID, uuid.New()),
				foreign:   seedHousehold(t, db, uuid.New(), userID),
				elsewhere: seedHousehold(t, db, tenantID, userID),
			}
			owner := userID
			if tt.othersRow {
				owner = uuid.New()
			}
			id := seedPreference(t, db, tenantID, owner)

			w := patchPreference(router, tenantID, userID, id, tt.members(h))
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}

			var got preference.Entity
			if err := db.Where("id = ?", id).First(&got).Error; err != nil {
				t.Fatalf("read back: %v", err)
			}
			wantTheme := tt.wantTheme
			if wantTheme == "" {
				wantTheme = "light"
			}
			if got.Theme != wantTheme {
				t.Errorf("theme %q, want %q", got.Theme, wantTheme)
			}
			switch {
			case tt.wantActive == nil && got.ActiveHouseholdId != nil:
				t.Errorf("active household %s, want none", got.ActiveHouseholdId)
			case tt.wantActive != nil && (got.ActiveHouseholdId == nil || *got.ActiveHouseholdId != tt.wantActive(h)):
				t.Errorf("active household %v, want %s", got.ActiveHouseholdId, tt.wantActive(h))
			}
		})
	}
}
