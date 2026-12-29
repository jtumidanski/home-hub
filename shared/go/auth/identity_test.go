package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

func TestIdentityMiddleware(t *testing.T) {
	env := authtest.NewEnv(t)
	l, _ := logtest.NewNullLogger()

	tests := []struct {
		name   string
		token  string
		status int
	}{
		{name: "browser", token: env.BrowserToken(t, userID), status: http.StatusOK},
		{name: "agent", token: env.AgentToken(t, agentClaims(auth.AccessReadWrite)), status: http.StatusForbidden},
		{name: "no cookie", status: http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			h := auth.IdentityMiddleware(l, env.Validator)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				ran = true
				got := tenant.MustFromContext(r.Context())
				if got.Id() != uuid.Nil || got.HouseholdId() != uuid.Nil || got.UserId() != userID {
					t.Errorf("context = %v/%v/%v", got.Id(), got.HouseholdId(), got.UserId())
				}
				if claims, ok := auth.ClaimsFromContext(r.Context()); !ok || claims.UserID != userID {
					t.Error("claims missing from context")
				}
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: "access_token", Value: tc.token})
			}
			req.Header.Set("X-Tenant-ID", tenantID.String())
			req.Header.Set("X-Household-ID", houseID.String())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
			if ran != (tc.status == http.StatusOK) {
				t.Errorf("handler ran = %v", ran)
			}
		})
	}
}

func TestRequestedContext(t *testing.T) {
	tests := []struct {
		name      string
		tenant    string
		household string
		want      auth.Requested
	}{
		{name: "valid", tenant: tenantID.String(), household: houseID.String(), want: auth.Requested{TenantID: tenantID, HouseholdID: houseID}},
		{name: "absent"},
		{name: "malformed tenant", tenant: "nope", household: houseID.String(), want: auth.Requested{HouseholdID: houseID}},
		{name: "malformed household", tenant: tenantID.String(), household: "nope", want: auth.Requested{TenantID: tenantID}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.tenant != "" {
				req.Header.Set("X-Tenant-ID", tc.tenant)
			}
			if tc.household != "" {
				req.Header.Set("X-Household-ID", tc.household)
			}
			if got := auth.RequestedContext(req); got != tc.want {
				t.Errorf("RequestedContext = %+v, want %+v", got, tc.want)
			}
		})
	}
}
