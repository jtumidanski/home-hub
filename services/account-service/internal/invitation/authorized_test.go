package invitation

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

// fixture is tenant T with households H1 and H2, and tenant U with H3. The
// owner, admin and viewer belong to H1. The outsider owns H2.
type fixture struct {
	router                         *mux.Router
	db                             *gorm.DB
	t                              uuid.UUID
	h1, h2, h3                     uuid.UUID
	owner, admin, viewer, outsider uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	InitializeRoutes(db)(l, server.GetServerInformation(), router)

	f := fixture{
		router: router, db: db, t: uuid.New(),
		owner: uuid.New(), admin: uuid.New(), viewer: uuid.New(), outsider: uuid.New(),
	}
	u := uuid.New()
	f.h1 = createTestHousehold(t, db, f.t, "H1").Id()
	f.h2 = createTestHousehold(t, db, f.t, "H2").Id()
	f.h3 = createTestHousehold(t, db, u, "H3").Id()
	createTestMembership(t, db, f.t, f.h1, f.owner, "owner")
	createTestMembership(t, db, f.t, f.h1, f.admin, "admin")
	createTestMembership(t, db, f.t, f.h1, f.viewer, "viewer")
	createTestMembership(t, db, f.t, f.h2, f.outsider, "owner")
	return f
}

func (f fixture) serve(method, path, body string, userID uuid.UUID) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req.WithContext(withTenantCtx(f.t, userID)))
	return w
}

func (f fixture) invitations(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.db.Table("invitations").Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func (f fixture) invite(t *testing.T) Model {
	t.Helper()
	l, _ := test.NewNullLogger()
	inv, err := NewProcessor(l, withTenantCtx(f.t, f.owner), f.db).Create(f.t, f.h1, "pending@example.com", "viewer", f.owner)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	return inv
}

func ownerOf(f fixture) uuid.UUID    { return f.owner }
func adminOf(f fixture) uuid.UUID    { return f.admin }
func viewerOf(f fixture) uuid.UUID   { return f.viewer }
func outsiderOf(f fixture) uuid.UUID { return f.outsider }

func TestCreateInvitationAuthorization(t *testing.T) {
	h1 := func(f fixture) uuid.UUID { return f.h1 }
	tests := []struct {
		name       string
		caller     func(f fixture) uuid.UUID
		household  func(f fixture) uuid.UUID
		role       string
		wantStatus int
	}{
		{"owner invites owner", ownerOf, h1, "owner", http.StatusCreated},
		{"owner invites admin", ownerOf, h1, "admin", http.StatusCreated},
		{"admin invites admin", adminOf, h1, "admin", http.StatusCreated},
		{"admin invites owner", adminOf, h1, "owner", http.StatusForbidden},
		{"viewer invites", viewerOf, h1, "viewer", http.StatusForbidden},
		{"into H2", ownerOf, func(f fixture) uuid.UUID { return f.h2 }, "viewer", http.StatusForbidden},
		{"into H3", ownerOf, func(f fixture) uuid.UUID { return f.h3 }, "viewer", http.StatusForbidden},
		{"nil household", ownerOf, func(fixture) uuid.UUID { return uuid.Nil }, "viewer", http.StatusForbidden},
		{"unknown role", ownerOf, h1, "superuser", http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			body := `{"data":{"type":"invitations","attributes":{"email":"new@example.com","role":"` + tt.role +
				`"},"relationships":{"household":{"data":{"type":"households","id":"` + tt.household(f).String() + `"}}}}}`
			w := f.serve(http.MethodPost, "/invitations", body, tt.caller(f))
			if w.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
			want := int64(0)
			if tt.wantStatus == http.StatusCreated {
				want = 1
			}
			if n := f.invitations(t); n != want {
				t.Errorf("invitations %d, want %d", n, want)
			}
		})
	}
}

func TestRevokeInvitationAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		caller     func(f fixture) uuid.UUID
		revoked    bool
		wantStatus int
	}{
		{"owner", ownerOf, false, http.StatusNoContent},
		{"admin", adminOf, false, http.StatusNoContent},
		{"viewer", viewerOf, false, http.StatusForbidden},
		{"non-member", outsiderOf, false, http.StatusNotFound},
		{"non-member of a revoked invitation", outsiderOf, true, http.StatusNotFound},
		{"viewer of a revoked invitation", viewerOf, true, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			inv := f.invite(t)
			if tt.revoked {
				if err := updateStatus(f.db, inv.Id(), "revoked"); err != nil {
					t.Fatalf("revoke: %v", err)
				}
			}
			w := f.serve(http.MethodDelete, "/invitations/"+inv.Id().String(), "", tt.caller(f))
			if w.Code != tt.wantStatus {
				t.Errorf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
		})
	}
}

func TestListInvitationsAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		filter     func(f fixture) string
		wantStatus int
	}{
		{"member", func(f fixture) string { return f.h1.String() }, http.StatusOK},
		{"H2", func(f fixture) string { return f.h2.String() }, http.StatusForbidden},
		{"H3", func(f fixture) string { return f.h3.String() }, http.StatusForbidden},
		{"nil ID", func(fixture) string { return uuid.Nil.String() }, http.StatusForbidden},
		{"malformed ID", func(fixture) string { return "nope" }, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			w := f.serve(http.MethodGet, "/invitations?filter[householdId]="+tt.filter(f), "", f.viewer)
			if w.Code != tt.wantStatus {
				t.Errorf("status %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
			}
		})
	}
}

// A lookup failure is a server error, not a denial.
func TestInvitationCheckerFailureIs500(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			f := newFixture(t)
			inv := f.invite(t)
			if err := f.db.Migrator().DropTable(&household.Entity{}); err != nil {
				t.Fatalf("drop: %v", err)
			}
			path, body := "/invitations/"+inv.Id().String(), ""
			switch method {
			case http.MethodGet:
				path = "/invitations?filter[householdId]=" + f.h1.String()
			case http.MethodPost:
				path = "/invitations"
				body = `{"data":{"type":"invitations","attributes":{"email":"new@example.com","role":"viewer"},` +
					`"relationships":{"household":{"data":{"type":"households","id":"` + f.h1.String() + `"}}}}}`
			}
			w := f.serve(method, path, body, f.owner)
			if w.Code != http.StatusInternalServerError {
				t.Errorf("status %d, want 500: %s", w.Code, w.Body.String())
			}
		})
	}
}
