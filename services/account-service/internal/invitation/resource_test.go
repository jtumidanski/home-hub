package invitation

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"

	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

// The identity routes run with a nil tenant, and take nothing from the headers.
func TestIdentityHandlersIgnoreTenantHeaders(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	env := authtest.NewEnv(t)
	router := mux.NewRouter()
	router.Use(sharedauth.IdentityMiddleware(l, env.Validator))
	InitializeIdentityRoutes(db)(l, server.GetServerInformation(), router)

	tenantID, ownerID := uuid.New(), uuid.New()
	hh := createTestHousehold(t, db, tenantID, "Test Home")
	createTestMembership(t, db, tenantID, hh.Id(), ownerID, "owner")
	proc := NewProcessor(l, withTenantCtx(tenantID, ownerID), db)

	invite := func(email string) Model {
		inv, err := proc.Create(tenantID, hh.Id(), email, "editor", ownerID)
		if err != nil {
			t.Fatalf("create invitation: %v", err)
		}
		return inv
	}

	serve := func(method, path, email string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: "access_token", Value: env.AgentToken(t, sharedauth.Claims{UserID: uuid.New(), Email: email})})
		req.Header.Set("X-Tenant-ID", uuid.NewString())
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	accepted := invite("accept@example.com")
	declined := invite("decline@example.com")

	tests := []struct {
		name, method, path, email, wantBody string
	}{
		{"mine", http.MethodGet, "/invitations/mine", "accept@example.com", accepted.Id().String()},
		{"accept", http.MethodPost, "/invitations/" + accepted.Id().String() + "/accept", "accept@example.com", `"accepted"`},
		{"decline", http.MethodPost, "/invitations/" + declined.Id().String() + "/decline", "decline@example.com", `"declined"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(tt.method, tt.path, tt.email)
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body %s, want %s", w.Body.String(), tt.wantBody)
			}
		})
	}
}
