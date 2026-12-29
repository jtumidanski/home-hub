package membership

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
	"gorm.io/gorm"
)

// householdRow stands in for household.Entity, which cannot be imported here
// because household imports this package.
type householdRow struct {
	Id       uuid.UUID `gorm:"type:uuid;primaryKey"`
	TenantId uuid.UUID `gorm:"type:uuid;not null"`
}

func (householdRow) TableName() string { return "households" }

func seedHousehold(t *testing.T, db *gorm.DB, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	row := householdRow{Id: uuid.New(), TenantId: tenantID}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("create household: %v", err)
	}
	return row.Id
}

func seedMembership(t *testing.T, db *gorm.DB, tenantID, householdID, userID uuid.UUID, role string) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	m, err := NewProcessor(l, context.Background(), db).Create(tenantID, householdID, userID, role)
	if err != nil {
		t.Fatalf("create membership: %v", err)
	}
	return m.Id()
}

// fixture is tenant T with households H1 and H2, and tenant U with H3. The
// owner, admin and viewer belong to H1. The outsider owns H2.
type fixture struct {
	router                         *mux.Router
	db                             *gorm.DB
	t, u                           uuid.UUID
	h1, h2, h3                     uuid.UUID
	owner, admin, viewer, outsider uuid.UUID
	ownerM, adminM, viewerM        uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	router, db, tenantID, _ := setupHandlerTest(t)
	f := fixture{
		router: router, db: db, t: tenantID, u: uuid.New(),
		owner: uuid.New(), admin: uuid.New(), viewer: uuid.New(), outsider: uuid.New(),
	}
	f.h1 = seedHousehold(t, db, f.t)
	f.h2 = seedHousehold(t, db, f.t)
	f.h3 = seedHousehold(t, db, f.u)
	f.ownerM = seedMembership(t, db, f.t, f.h1, f.owner, "owner")
	f.adminM = seedMembership(t, db, f.t, f.h1, f.admin, "admin")
	f.viewerM = seedMembership(t, db, f.t, f.h1, f.viewer, "viewer")
	seedMembership(t, db, f.t, f.h2, f.outsider, "owner")
	return f
}

func (f fixture) serve(method, path, body string, tenantID, userID uuid.UUID) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, withTenant(req, tenantID, userID))
	return w
}

func createBody(householdID, userID uuid.UUID, role string) string {
	return `{"data":{"type":"memberships","attributes":{"household_id":"` + householdID.String() +
		`","user_id":"` + userID.String() + `","role":"` + role + `"}}}`
}

func patchBody(id uuid.UUID, role string) string {
	return `{"data":{"type":"memberships","id":"` + id.String() + `","attributes":{"role":"` + role + `"}}}`
}

func TestCreateMembershipAuthorization(t *testing.T) {
	newUser := uuid.New()
	tests := []struct {
		name       string
		caller     func(f fixture) uuid.UUID
		household  func(f fixture) uuid.UUID
		user       func(f fixture) uuid.UUID
		role       string
		wantStatus int
	}{
		{"owner grants owner", ownerOf, h1, nil, "owner", http.StatusCreated},
		{"owner grants admin", ownerOf, h1, nil, "admin", http.StatusCreated},
		{"owner grants editor", ownerOf, h1, nil, "editor", http.StatusCreated},
		{"owner grants viewer", ownerOf, h1, nil, "viewer", http.StatusCreated},
		{"admin grants admin", adminOf, h1, nil, "admin", http.StatusCreated},
		{"admin grants viewer", adminOf, h1, nil, "viewer", http.StatusCreated},
		{"admin grants owner", adminOf, h1, nil, "owner", http.StatusForbidden},
		{"viewer grants viewer", viewerOf, h1, nil, "viewer", http.StatusForbidden},
		{"self grant into H2", ownerOf, func(f fixture) uuid.UUID { return f.h2 }, ownerOf, "owner", http.StatusForbidden},
		{"self grant into H3", ownerOf, func(f fixture) uuid.UUID { return f.h3 }, ownerOf, "owner", http.StatusForbidden},
		{"unknown household", ownerOf, func(fixture) uuid.UUID { return uuid.New() }, ownerOf, "owner", http.StatusForbidden},
		{"missing household", ownerOf, func(fixture) uuid.UUID { return uuid.Nil }, nil, "viewer", http.StatusBadRequest},
		{"missing user", ownerOf, h1, func(fixture) uuid.UUID { return uuid.Nil }, "viewer", http.StatusBadRequest},
		{"missing role", ownerOf, h1, nil, "", http.StatusBadRequest},
		{"unknown role", ownerOf, h1, nil, "superuser", http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			user := newUser
			if tt.user != nil {
				user = tt.user(f)
			}
			household := tt.household(f)
			w := f.serve(http.MethodPost, "/memberships", createBody(household, user, tt.role), f.t, tt.caller(f))
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			var n int64
			if err := f.db.Table("memberships").Count(&n).Error; err != nil {
				t.Fatalf("count: %v", err)
			}
			want := int64(4)
			if tt.wantStatus == http.StatusCreated {
				want++
			}
			if n != want {
				t.Errorf("memberships %d, want %d", n, want)
			}
		})
	}
}

func ownerOf(f fixture) uuid.UUID  { return f.owner }
func adminOf(f fixture) uuid.UUID  { return f.admin }
func viewerOf(f fixture) uuid.UUID { return f.viewer }
func h1(f fixture) uuid.UUID       { return f.h1 }

func TestCreateMembershipStoresHouseholdTenant(t *testing.T) {
	f := newFixture(t)
	newUser := uuid.New()
	w := f.serve(http.MethodPost, "/memberships", createBody(f.h1, newUser, "viewer"), f.u, f.owner)
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var stored Entity
	if err := f.db.Where("user_id = ?", newUser).First(&stored).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	if stored.TenantId != f.t {
		t.Errorf("tenant %s, want %s", stored.TenantId, f.t)
	}
}

func TestUpdateAndDeleteMembershipAuthorization(t *testing.T) {
	viewerM := func(f fixture) uuid.UUID { return f.viewerM }
	outsiderOf := func(f fixture) uuid.UUID { return f.outsider }
	tests := []struct {
		name       string
		method     string
		caller     func(f fixture) uuid.UUID
		target     func(f fixture) uuid.UUID
		role       string
		otherT     bool
		wantStatus int
	}{
		{"owner promotes to owner", http.MethodPatch, ownerOf, viewerM, "owner", false, http.StatusOK},
		{"admin promotes to owner", http.MethodPatch, adminOf, viewerM, "owner", false, http.StatusForbidden},
		{"admin modifies owner", http.MethodPatch, adminOf, func(f fixture) uuid.UUID { return f.ownerM }, "viewer", false, http.StatusForbidden},
		{"viewer updates", http.MethodPatch, viewerOf, func(f fixture) uuid.UUID { return f.adminM }, "viewer", false, http.StatusForbidden},
		{"non-member updates", http.MethodPatch, outsiderOf, viewerM, "owner", false, http.StatusNotFound},
		{"update from another tenant", http.MethodPatch, ownerOf, viewerM, "admin", true, http.StatusNotFound},
		{"update without role", http.MethodPatch, ownerOf, viewerM, "", false, http.StatusBadRequest},
		{"admin removes viewer", http.MethodDelete, adminOf, viewerM, "", false, http.StatusNoContent},
		{"admin removes owner", http.MethodDelete, adminOf, func(f fixture) uuid.UUID { return f.ownerM }, "", false, http.StatusForbidden},
		{"viewer removes admin", http.MethodDelete, viewerOf, func(f fixture) uuid.UUID { return f.adminM }, "", false, http.StatusForbidden},
		{"non-member removes", http.MethodDelete, outsiderOf, viewerM, "", false, http.StatusNotFound},
		{"delete from another tenant", http.MethodDelete, ownerOf, viewerM, "", true, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			target, active := tt.target(f), f.t
			if tt.otherT {
				active = f.u
			}
			body := ""
			if tt.method == http.MethodPatch {
				body = patchBody(target, tt.role)
			}
			w := f.serve(tt.method, "/memberships/"+target.String(), body, active, tt.caller(f))
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			if tt.name == "update without role" {
				var stored Entity
				if err := f.db.Where("id = ?", target).First(&stored).Error; err != nil {
					t.Fatalf("load: %v", err)
				}
				if stored.Role != "viewer" {
					t.Errorf("role %q, want viewer", stored.Role)
				}
			}
		})
	}
}

// A lookup failure is a server error, not a denial.
func TestMembershipCheckerFailureIs500(t *testing.T) {
	tests := []struct {
		name, method string
	}{
		{"create", http.MethodPost},
		{"update", http.MethodPatch},
		{"delete", http.MethodDelete},
		{"list", http.MethodGet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if err := f.db.Migrator().DropTable(&householdRow{}); err != nil {
				t.Fatalf("drop: %v", err)
			}
			path, body := "/memberships/"+f.viewerM.String(), ""
			switch tt.method {
			case http.MethodPost:
				path, body = "/memberships", createBody(f.h1, uuid.New(), "viewer")
			case http.MethodPatch:
				body = patchBody(f.viewerM, "admin")
			case http.MethodGet:
				path = "/memberships?filter[householdId]=" + f.h1.String()
			}
			w := f.serve(tt.method, path, body, f.t, f.owner)
			if w.Code != http.StatusInternalServerError {
				t.Errorf("status %d, want 500: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestListMembershipsAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		filter     func(f fixture) string
		wantStatus int
		wantCount  int
	}{
		{"member", func(f fixture) string { return f.h1.String() }, http.StatusOK, 3},
		{"H2", func(f fixture) string { return f.h2.String() }, http.StatusForbidden, 0},
		{"H3", func(f fixture) string { return f.h3.String() }, http.StatusForbidden, 0},
		{"nil ID", func(fixture) string { return uuid.Nil.String() }, http.StatusForbidden, 0},
		{"malformed ID", func(fixture) string { return "nope" }, http.StatusBadRequest, 0},
		{"no filter", func(fixture) string { return "" }, http.StatusOK, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			path := "/memberships"
			if v := tt.filter(f); v != "" {
				path += "?filter[householdId]=" + v
			}
			w := f.serve(http.MethodGet, path, "", f.t, f.viewer)
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var resp struct {
				Data []struct {
					Id string `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("parse: %v", err)
			}
			if len(resp.Data) != tt.wantCount {
				t.Errorf("got %d memberships, want %d", len(resp.Data), tt.wantCount)
			}
		})
	}
}
