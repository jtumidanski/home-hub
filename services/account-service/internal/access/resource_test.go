package access_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
)

const testToken = "internal-test-token"

func callCheck(t *testing.T, db *gorm.DB, configured, header string, q url.Values) *httptest.ResponseRecorder {
	t.Helper()
	l, _ := logtest.NewNullLogger()
	router := mux.NewRouter()
	access.InitializeInternalRoutes(db, configured)(l, router)

	req := httptest.NewRequest(http.MethodGet, sharedauth.MembershipCheckPath+"?"+q.Encode(), nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestCheckEndpoint_Token(t *testing.T) {
	f := newFixture(t)
	q := url.Values{"user_id": {f.user.String()}, "household_id": {f.household.String()}}

	tests := []struct {
		name, configured, header string
	}{
		{"missing", testToken, ""},
		{"wrong", testToken, "Bearer nope"},
		{"unconfigured, empty bearer", "", "Bearer "},
		{"unconfigured, any bearer", "", "Bearer " + testToken},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := callCheck(t, f.db, tc.configured, tc.header, q)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
		})
	}
}

func TestCheckEndpoint_BadRequest(t *testing.T) {
	f := newFixture(t)
	user, tenant, hh := f.user.String(), f.tenant.String(), f.household.String()

	tests := []struct {
		name string
		q    url.Values
	}{
		{"missing user_id", url.Values{"household_id": {hh}}},
		{"malformed user_id", url.Values{"user_id": {"nope"}, "household_id": {hh}}},
		{"neither id", url.Values{"user_id": {user}}},
		{"both ids empty", url.Values{"user_id": {user}, "tenant_id": {""}, "household_id": {""}}},
		{"malformed tenant_id", url.Values{"user_id": {user}, "tenant_id": {"nope"}, "household_id": {hh}}},
		{"malformed household_id", url.Values{"user_id": {user}, "tenant_id": {tenant}, "household_id": {"nope"}}},
		{"nil tenant_id", url.Values{"user_id": {user}, "tenant_id": {uuid.Nil.String()}, "household_id": {hh}}},
		{"nil household_id", url.Values{"user_id": {user}, "tenant_id": {tenant}, "household_id": {uuid.Nil.String()}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := callCheck(t, f.db, testToken, "Bearer "+testToken, tc.q)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestCheckEndpoint_Body(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name string
		q    url.Values
		want string
	}{
		{
			name: "allowed",
			q:    url.Values{"user_id": {f.user.String()}, "household_id": {f.household.String()}},
			want: `{"allowed":true,"tenant_id":"` + f.tenant.String() + `","household_id":"` + f.household.String() + `","role":"owner"}`,
		},
		{
			name: "tenant only",
			q:    url.Values{"user_id": {f.user.String()}, "tenant_id": {f.tenant.String()}},
			want: `{"allowed":true,"tenant_id":"` + f.tenant.String() + `","household_id":null,"role":""}`,
		},
		{
			name: "denied",
			q:    url.Values{"user_id": {f.user.String()}, "household_id": {f.otherHousehold.String()}},
			want: `{"allowed":false,"tenant_id":"` + uuid.Nil.String() + `","household_id":null,"role":""}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := callCheck(t, f.db, testToken, "Bearer "+testToken, tc.q)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			if body != tc.want+"\n" {
				t.Errorf("body = %s, want %s", body, tc.want)
			}
			dec := json.NewDecoder(strings.NewReader(body))
			dec.DisallowUnknownFields()
			var got sharedauth.CheckResponse
			if err := dec.Decode(&got); err != nil {
				t.Errorf("body does not decode as CheckResponse: %v", err)
			}
		})
	}
}

func TestCheckEndpoint_DatabaseError(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Migrator().DropTable(&household.Entity{}); err != nil {
		t.Fatalf("failed to drop table: %v", err)
	}
	q := url.Values{"user_id": {f.user.String()}, "household_id": {f.household.String()}}
	rec := callCheck(t, f.db, testToken, "Bearer "+testToken, q)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

// The shared HTTP client is the endpoint's consumer, so the two must agree.
func TestCheckEndpoint_HTTPChecker(t *testing.T) {
	f := newFixture(t)
	l, _ := logtest.NewNullLogger()
	router := mux.NewRouter()
	access.InitializeInternalRoutes(f.db, testToken)(l, router)
	srv := httptest.NewServer(router)
	defer srv.Close()

	got, err := sharedauth.NewHTTPChecker(srv.URL, testToken).Check(t.Context(), f.user, uuid.Nil, f.household)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := sharedauth.Access{Allowed: true, TenantID: f.tenant, HouseholdID: f.household, Role: "owner"}
	if got != want {
		t.Errorf("Check = %+v, want %+v", got, want)
	}
}
