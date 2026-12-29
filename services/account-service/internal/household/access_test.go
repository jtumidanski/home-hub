package household

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func seedHousehold(t *testing.T, db *gorm.DB, tenantID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	hh, err := NewProcessor(l, context.Background(), db).Create(tenantID, name, "UTC", "metric")
	if err != nil {
		t.Fatalf("create household: %v", err)
	}
	return hh.Id()
}

func seedMembership(t *testing.T, db *gorm.DB, tenantID, householdID, userID uuid.UUID, role string) {
	t.Helper()
	l, _ := test.NewNullLogger()
	if _, err := membership.NewProcessor(l, context.Background(), db).Create(tenantID, householdID, userID, role); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

// The caller holds role in H1 of tenant T and owns a household in tenant U. H2
// is in T and H3 in U, both owned by others.
type accessFixture struct {
	t, u, caller   uuid.UUID
	h1, h2, h3, h4 uuid.UUID
}

func newAccessFixture(t *testing.T, db *gorm.DB, tenantID uuid.UUID, role string) accessFixture {
	t.Helper()
	f := accessFixture{t: tenantID, u: uuid.New(), caller: uuid.New()}
	f.h1 = seedHousehold(t, db, f.t, "H1")
	f.h2 = seedHousehold(t, db, f.t, "H2")
	f.h3 = seedHousehold(t, db, f.u, "H3")
	f.h4 = seedHousehold(t, db, f.u, "H4")
	seedMembership(t, db, f.t, f.h1, f.caller, role)
	seedMembership(t, db, f.t, f.h2, uuid.New(), "owner")
	seedMembership(t, db, f.u, f.h3, uuid.New(), "owner")
	seedMembership(t, db, f.u, f.h4, f.caller, "owner")
	return f
}

func TestHouseholdAccess(t *testing.T) {
	ids := map[string]func(f accessFixture) uuid.UUID{
		"H1":      func(f accessFixture) uuid.UUID { return f.h1 },
		"H2":      func(f accessFixture) uuid.UUID { return f.h2 },
		"H3":      func(f accessFixture) uuid.UUID { return f.h3 },
		"H4":      func(f accessFixture) uuid.UUID { return f.h4 },
		"unknown": func(accessFixture) uuid.UUID { return uuid.New() },
		"nil":     func(accessFixture) uuid.UUID { return uuid.Nil },
	}
	tests := []struct {
		name, role, method, id, suffix string
		wantStatus                     int
	}{
		{"member reads", "viewer", http.MethodGet, "H1", "", http.StatusOK},
		{"read H2", "owner", http.MethodGet, "H2", "", http.StatusNotFound},
		{"read H3", "owner", http.MethodGet, "H3", "", http.StatusNotFound},
		{"read household of the inactive tenant", "owner", http.MethodGet, "H4", "", http.StatusNotFound},
		{"read unknown", "owner", http.MethodGet, "unknown", "", http.StatusNotFound},
		{"read nil", "owner", http.MethodGet, "nil", "", http.StatusNotFound},
		{"members of H2", "owner", http.MethodGet, "H2", "/members", http.StatusNotFound},
		{"members of H3", "owner", http.MethodGet, "H3", "/members", http.StatusNotFound},
		{"members of unknown", "owner", http.MethodGet, "unknown", "/members", http.StatusNotFound},
		{"members of nil", "owner", http.MethodGet, "nil", "/members", http.StatusNotFound},
		{"owner updates", "owner", http.MethodPatch, "H1", "", http.StatusOK},
		{"admin updates", "admin", http.MethodPatch, "H1", "", http.StatusOK},
		{"viewer updates", "viewer", http.MethodPatch, "H1", "", http.StatusForbidden},
		{"non-member updates H2", "owner", http.MethodPatch, "H2", "", http.StatusNotFound},
		{"non-member updates H3", "owner", http.MethodPatch, "H3", "", http.StatusNotFound},
		{"update unknown", "owner", http.MethodPatch, "unknown", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, db, tenantID, _ := setupHandlerTest(t)
			f := newAccessFixture(t, db, tenantID, tt.role)
			id := ids[tt.id](f).String()
			body := ""
			if tt.method == http.MethodPatch {
				body = `{"data":{"type":"households","id":"` + id + `","attributes":{"name":"Renamed","timezone":"UTC","units":"metric"}}}`
			}
			req := httptest.NewRequest(tt.method, "/households/"+id+tt.suffix, bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/vnd.api+json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, withTenant(req, f.t, f.caller))

			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			var renamed int64
			if err := db.Table("households").Where("name = 'Renamed'").Count(&renamed).Error; err != nil {
				t.Fatalf("count: %v", err)
			}
			want := int64(0)
			if tt.method == http.MethodPatch && tt.wantStatus == http.StatusOK {
				want = 1
			}
			if renamed != want {
				t.Errorf("renamed %d households, want %d", renamed, want)
			}
		})
	}
}

func TestListHouseholdsReturnsOnlyTheCallers(t *testing.T) {
	router, db, tenantID, _ := setupHandlerTest(t)
	f := newAccessFixture(t, db, tenantID, "viewer")
	also := seedHousehold(t, db, f.t, "Also mine")
	seedMembership(t, db, f.t, also, f.caller, "editor")

	req := httptest.NewRequest(http.MethodGet, "/households", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, withTenant(req, f.t, f.caller))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data []struct {
			Id string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse: %v", err)
	}
	var got []string
	for _, d := range resp.Data {
		got = append(got, d.Id)
	}
	want := []string{f.h1.String(), also.String()}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("households %v, want %v", got, want)
	}
}

// The members query is Postgres-only, so a member's access to it is checked at
// the authorization layer.
func TestAuthorizeMember(t *testing.T) {
	db := setupTestDB(t)
	f := newAccessFixture(t, db, uuid.New(), "viewer")
	l, _ := test.NewNullLogger()
	ctx := tenantctx.WithContext(context.Background(), tenantctx.New(f.t, uuid.Nil, f.caller))

	a, err := NewProcessor(l, ctx, db).AuthorizeMember(f.caller, f.h1)
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if !a.Allowed || a.HouseholdID != f.h1 || a.Role != "viewer" {
		t.Errorf("unexpected access %+v", a)
	}

	_, err = NewProcessor(l, context.Background(), db).AuthorizeMember(f.caller, f.h1)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("without a tenant: %v, want not found", err)
	}
}
