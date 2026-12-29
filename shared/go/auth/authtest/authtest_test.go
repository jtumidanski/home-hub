package authtest_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
)

// recorder captures failures. testing.TB has an unexported method, so it embeds
// a real one.
type recorder struct {
	testing.TB
	failures []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func noop(http.ResponseWriter, *http.Request) {}

func guardedRouter(e *authtest.Env, fc *authtest.FakeChecker) *mux.Router {
	l, _ := logtest.NewNullLogger()
	router := mux.NewRouter()
	router.HandleFunc("/health", noop).Methods(http.MethodGet)
	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(auth.Middleware(l, e.Validator, fc))
	api.HandleFunc("/things", noop).Methods(http.MethodGet, http.MethodPost)
	api.HandleFunc("/things/{id:[0-9a-f-]{36}}/parts/{partId}", noop).Methods(http.MethodDelete)
	return router
}

func run(t *testing.T, router *mux.Router, e *authtest.Env, fc *authtest.FakeChecker, exempt ...string) []string {
	rec := &recorder{TB: t}
	authtest.AssertRoutesGuarded(rec, router, e, fc, exempt...)
	return rec.failures
}

func TestAssertRoutesGuarded_PassesGuardedRouter(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
	authtest.AssertRoutesGuarded(t, guardedRouter(e, fc), e, fc)
	// Two foreign-context requests for each of the three method routes.
	if n := len(fc.Calls()); n != 6 {
		t.Errorf("checks = %d, want 6", n)
	}
}

func TestAssertRoutesGuarded_DetectsUnguardedRoute(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
	router := guardedRouter(e, fc)
	router.HandleFunc("/api/v1/open", noop).Methods(http.MethodGet)

	failures := run(t, router, e, fc)
	if len(failures) == 0 {
		t.Fatal("unguarded route not detected")
	}
	for _, f := range failures {
		if !strings.Contains(f, "GET /api/v1/open") {
			t.Errorf("unexpected failure: %s", f)
		}
	}
	if exempted := run(t, router, e, fc, "GET /api/v1/open"); len(exempted) != 0 {
		t.Errorf("exempt route still reported: %v", exempted)
	}
}

func TestAssertRoutesGuarded_DetectsShadowedRoutes(t *testing.T) {
	cases := []struct {
		name     string
		register func(api, router *mux.Router)
		want     string
	}{
		{
			name: "regex variable beside a plain variable",
			register: func(api, router *mux.Router) {
				api.HandleFunc("/items/{id}", noop).Methods(http.MethodGet)
				router.HandleFunc("/api/v1/items/{n:[0-9]+}", noop).Methods(http.MethodGet)
			},
			want: "GET /api/v1/items/{n:[0-9]+}",
		},
		{
			name: "prefix handler beside an exact path",
			register: func(api, router *mux.Router) {
				api.HandleFunc("/files", noop).Methods(http.MethodGet)
				router.PathPrefix("/api/v1/files").HandlerFunc(noop).Methods(http.MethodGet)
			},
			want: "GET /api/v1/files",
		},
		{
			name: "query matcher beside an unrestricted route",
			register: func(api, router *mux.Router) {
				api.HandleFunc("/q", noop).Methods(http.MethodGet)
				router.HandleFunc("/api/v1/q", noop).Methods(http.MethodGet).Queries("public", "1")
			},
			want: "GET /api/v1/q",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
			router := guardedRouter(e, fc)
			l, _ := logtest.NewNullLogger()
			api := router.PathPrefix("/api/v1").Subrouter()
			api.Use(auth.Middleware(l, e.Validator, fc))
			tc.register(api, router)

			failures := run(t, router, e, fc)
			if len(failures) == 0 {
				t.Fatal("unguarded route not detected")
			}
			for _, f := range failures {
				if !strings.Contains(f, tc.want) {
					t.Errorf("failure does not name %q: %s", tc.want, f)
				}
			}
		})
	}
}

func TestAssertRoutesGuarded_ProbesPrefixSubpaths(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
	l, _ := logtest.NewNullLogger()
	router := mux.NewRouter()
	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(auth.Middleware(l, e.Validator, fc))
	api.PathPrefix("/files").HandlerFunc(noop).Methods(http.MethodGet)

	if failures := run(t, router, e, fc); len(failures) != 0 {
		t.Errorf("guarded prefix route reported: %v", failures)
	}
	// Two foreign-context requests for the prefix and two for a subpath.
	if n := len(fc.Calls()); n != 4 {
		t.Errorf("checks = %d, want 4", n)
	}
}

func TestAssertRoutesGuarded_PassesMethodsSplitBetweenSubrouters(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
	l, _ := logtest.NewNullLogger()
	router := mux.NewRouter()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		api := router.PathPrefix("/api/v1").Subrouter()
		api.Use(auth.Middleware(l, e.Validator, fc))
		api.HandleFunc("/things/{id}", noop).Methods(method)
	}

	if failures := run(t, router, e, fc); len(failures) != 0 {
		t.Errorf("failures = %v", failures)
	}
}

func TestAssertRoutesGuarded_ReportsPanickingHandler(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()
	router := mux.NewRouter()
	router.HandleFunc("/api/v1/boom", func(http.ResponseWriter, *http.Request) { panic("nil dependency") })

	failures := run(t, router, e, fc)
	if !slices.ContainsFunc(failures, func(f string) bool { return strings.Contains(f, "handler panicked") }) {
		t.Errorf("failures = %v", failures)
	}
}

func TestAssertRoutesGuarded_FailsOnVacuousRuns(t *testing.T) {
	e, fc := authtest.NewEnv(t), authtest.NewFakeChecker()

	if failures := run(t, mux.NewRouter(), e, fc); len(failures) != 1 {
		t.Errorf("empty router: failures = %v", failures)
	}
	if failures := run(t, guardedRouter(e, fc), e, fc, "GET /api/v1/gone"); len(failures) != 1 {
		t.Errorf("stale exempt entry: failures = %v", failures)
	}
}

func TestFakeChecker(t *testing.T) {
	grant := authtest.Call{UserID: uuid.New(), TenantID: uuid.New(), HouseholdID: uuid.New()}
	fc := authtest.NewFakeChecker(grant)

	access, err := fc.Check(t.Context(), grant.UserID, uuid.Nil, grant.HouseholdID)
	if err != nil || !access.Allowed || access.TenantID != grant.TenantID || access.HouseholdID != grant.HouseholdID {
		t.Errorf("granted = %+v, %v", access, err)
	}
	for _, denied := range []authtest.Call{
		{UserID: uuid.New(), TenantID: grant.TenantID},
		{UserID: grant.UserID, TenantID: grant.TenantID, HouseholdID: uuid.New()},
		{UserID: grant.UserID, TenantID: uuid.New(), HouseholdID: grant.HouseholdID},
		{UserID: grant.UserID},
	} {
		if access, err := fc.Check(t.Context(), denied.UserID, denied.TenantID, denied.HouseholdID); err != nil || access.Allowed {
			t.Errorf("%+v = %+v, %v, want denied", denied, access, err)
		}
	}
}
