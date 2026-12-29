package auth_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

var (
	userID   = uuid.New()
	tenantID = uuid.New()
	houseID  = uuid.New()
	foreign  = uuid.New()
)

type harness struct {
	env     *authtest.Env
	checker *authtest.FakeChecker
	router  *mux.Router
	hook    *logtest.Hook
	ran     int
}

type echo struct {
	TenantID    uuid.UUID `json:"tenantId"`
	HouseholdID uuid.UUID `json:"householdId"`
	UserID      uuid.UUID `json:"userId"`
}

func newHarness(t *testing.T, opts ...auth.Option) *harness {
	t.Helper()
	l, hook := logtest.NewNullLogger()
	l.SetLevel(logrus.DebugLevel)
	h := &harness{
		env:     authtest.NewEnv(t),
		checker: authtest.NewFakeChecker(authtest.Call{UserID: userID, TenantID: tenantID, HouseholdID: houseID}),
		router:  mux.NewRouter(),
		hook:    hook,
	}
	api := h.router.PathPrefix("/api/v1").Subrouter()
	api.Use(auth.Middleware(l, h.env.Validator, h.checker, opts...))
	handler := func(w http.ResponseWriter, r *http.Request) {
		h.ran++
		tc := tenant.MustFromContext(r.Context())
		if _, ok := auth.ClaimsFromContext(r.Context()); !ok {
			t.Error("claims missing from context")
		}
		_ = json.NewEncoder(w).Encode(echo{TenantID: tc.Id(), HouseholdID: tc.HouseholdId(), UserID: tc.UserId()})
	}
	api.HandleFunc("/things", handler).Methods(http.MethodGet, http.MethodHead, http.MethodPost)
	api.HandleFunc("/parse", handler).Methods(http.MethodPost)
	return h
}

func (h *harness) do(method, path, token string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func agentClaims(access string) auth.Claims {
	return auth.Claims{
		UserID:      userID,
		TenantID:    tenantID,
		HouseholdID: houseID,
		TokenUse:    auth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: access,
	}
}

func TestMiddleware(t *testing.T) {
	both := map[string]string{"X-Tenant-ID": tenantID.String(), "X-Household-ID": houseID.String()}
	browser := func(t *testing.T, e *authtest.Env) string { return e.BrowserToken(t, userID) }
	agent := func(access string, mutate ...func(*auth.Claims)) func(*testing.T, *authtest.Env) string {
		return func(t *testing.T, e *authtest.Env) string {
			c := agentClaims(access)
			for _, m := range mutate {
				m(&c)
			}
			return e.AgentToken(t, c)
		}
	}
	granted := &authtest.Call{UserID: userID, TenantID: tenantID, HouseholdID: houseID}

	tests := []struct {
		name    string
		method  string
		path    string
		token   func(*testing.T, *authtest.Env) string
		headers map[string]string
		opts    []auth.Option
		failure error
		status  int
		code    string
		want    *echo          // non-nil when the handler must run
		calls   *authtest.Call // nil when the checker must not be called
	}{
		{name: "no cookie", headers: both, status: 401},
		{name: "garbage cookie", token: func(*testing.T, *authtest.Env) string { return "garbage" }, headers: both, status: 401},
		{
			name: "browser both headers", token: browser, headers: both, status: 200,
			want: &echo{tenantID, houseID, userID}, calls: granted,
		},
		{
			name: "browser household only", token: browser, headers: map[string]string{"X-Household-ID": houseID.String()}, status: 200,
			want: &echo{tenantID, houseID, userID}, calls: &authtest.Call{UserID: userID, HouseholdID: houseID},
		},
		{
			name: "browser tenant only", token: browser, headers: map[string]string{"X-Tenant-ID": tenantID.String()}, status: 200,
			want: &echo{tenantID, uuid.Nil, userID}, calls: &authtest.Call{UserID: userID, TenantID: tenantID},
		},
		{name: "browser no headers", token: browser, status: 403, code: "context_forbidden"},
		{
			name: "browser malformed tenant", token: browser, status: 403, code: "context_forbidden",
			headers: map[string]string{"X-Tenant-ID": "not-a-uuid", "X-Household-ID": houseID.String()},
		},
		{
			name: "browser foreign tenant", token: browser, headers: map[string]string{"X-Tenant-ID": foreign.String()},
			status: 403, code: "context_forbidden", calls: &authtest.Call{UserID: userID, TenantID: foreign},
		},
		{
			name: "checker error", token: browser, headers: both, failure: errors.New("boom"),
			status: 503, code: "membership_unavailable", calls: granted,
		},
		{
			name: "agent ignores headers", token: agent(auth.AccessRead),
			headers: map[string]string{"X-Tenant-ID": foreign.String(), "X-Household-ID": foreign.String()},
			status:  200, want: &echo{tenantID, houseID, userID}, calls: granted,
		},
		{name: "agent missing tenant", token: agent(auth.AccessRead, func(c *auth.Claims) { c.TenantID = uuid.Nil }), headers: both, status: 401},
		{name: "agent missing household", token: agent(auth.AccessRead, func(c *auth.Claims) { c.HouseholdID = uuid.Nil }), headers: both, status: 401},
		{name: "agent missing key ID", token: agent(auth.AccessRead, func(c *auth.Claims) { c.APIKeyID = uuid.Nil }), status: 401},
		{name: "agent unknown access level", token: agent("admin"), status: 401},
		{name: "agent read GET", token: agent(auth.AccessRead), status: 200, want: &echo{tenantID, houseID, userID}, calls: granted},
		{
			name: "agent read HEAD", method: http.MethodHead, token: agent(auth.AccessRead), status: 200,
			want: &echo{tenantID, houseID, userID}, calls: granted,
		},
		{name: "agent read POST", method: http.MethodPost, token: agent(auth.AccessRead), status: 403, code: "context_forbidden"},
		{
			name: "agent read POST read-only route", method: http.MethodPost, path: "/api/v1/parse", token: agent(auth.AccessRead),
			opts:   []auth.Option{auth.WithReadOnlyRoute(http.MethodPost, "/api/v1/parse")},
			status: 200, want: &echo{tenantID, houseID, userID}, calls: granted,
		},
		{
			name: "agent read POST outside read-only route", method: http.MethodPost, token: agent(auth.AccessRead),
			opts:   []auth.Option{auth.WithReadOnlyRoute(http.MethodPost, "/api/v1/parse")},
			status: 403, code: "context_forbidden",
		},
		{
			name: "agent read_write POST", method: http.MethodPost, token: agent(auth.AccessReadWrite), status: 200,
			want: &echo{tenantID, houseID, userID}, calls: granted,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.opts...)
			if tc.failure != nil {
				h.checker.FailWith(tc.failure)
			}
			method, path, token := tc.method, tc.path, ""
			if method == "" {
				method = http.MethodGet
			}
			if path == "" {
				path = "/api/v1/things"
			}
			if tc.token != nil {
				token = tc.token(t, h.env)
			}

			rec := h.do(method, path, token, tc.headers)

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tc.status, rec.Body.String())
			}
			if tc.code != "" {
				title := http.StatusText(tc.status)
				want := `{"errors":[{"status":"` + map[int]string{403: "403", 503: "503"}[tc.status] +
					`","code":"` + tc.code + `","title":"` + title + `"}]}`
				if got := strings.TrimSpace(rec.Body.String()); got != want {
					t.Errorf("body = %s, want %s", got, want)
				}
				if got := rec.Header().Get("Content-Type"); got != "application/vnd.api+json" {
					t.Errorf("content type = %q", got)
				}
			}
			if tc.want == nil {
				if h.ran != 0 {
					t.Error("handler ran")
				}
			} else {
				if h.ran != 1 {
					t.Fatalf("handler ran %d times, want 1", h.ran)
				}
				if method != http.MethodHead {
					var got echo
					if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
						t.Fatal(err)
					}
					if got != *tc.want {
						t.Errorf("context = %+v, want %+v", got, *tc.want)
					}
				}
			}
			calls := h.checker.Calls()
			switch {
			case tc.calls == nil && len(calls) != 0:
				t.Errorf("checker called: %+v", calls)
			case tc.calls != nil && (len(calls) != 1 || calls[0] != *tc.calls):
				t.Errorf("calls = %+v, want one %+v", calls, *tc.calls)
			}
		})
	}
}

func TestMiddleware_DenialBodiesAreIdentical(t *testing.T) {
	h := newHarness(t)
	token := h.env.BrowserToken(t, uuid.New()) // a member of nothing

	unknown := h.do(http.MethodGet, "/api/v1/things", token, map[string]string{"X-Tenant-ID": uuid.NewString()})
	existing := h.do(http.MethodGet, "/api/v1/things", token, map[string]string{"X-Tenant-ID": tenantID.String()})

	if unknown.Code != http.StatusForbidden || existing.Code != http.StatusForbidden {
		t.Fatalf("statuses = %d, %d, want 403", unknown.Code, existing.Code)
	}
	if unknown.Body.String() != existing.Body.String() {
		t.Errorf("bodies differ: %q vs %q", unknown.Body.String(), existing.Body.String())
	}
}

func TestMiddleware_NeverLogsToken(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	h := newHarness(t)
	valid := h.env.BrowserToken(t, userID)
	parts := strings.Split(valid, ".")

	// Several of these make the jwt library quote decoded token content.
	cookies := map[string]string{
		"garbage":        "s3cretgarbage",
		"bad header":     enc("s3cret") + ".e30.sig",
		"bad claim uuid": parts[0] + "." + enc(`{"user_id":"urn:s3cr:-------------------------------------"}`) + "." + parts[2],
		"bad claim json": parts[0] + "." + enc("s3cret") + "." + parts[2],
		"bad signature":  parts[0] + "." + parts[1] + "." + enc("s3cret"),
		"denied":         valid,
	}

	for name, cookie := range cookies {
		t.Run(name, func(t *testing.T) {
			h.hook.Reset()
			h.do(http.MethodGet, "/api/v1/things", cookie, map[string]string{"X-Tenant-ID": foreign.String()})

			entries := h.hook.AllEntries()
			if len(entries) == 0 {
				t.Fatal("nothing logged")
			}
			for _, e := range entries {
				line, err := e.String()
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range append(strings.Split(cookie, "."), cookie, "s3cr") {
					if len(secret) > 3 && strings.Contains(line, secret) {
						t.Errorf("log entry contains token material %q: %s", secret, line)
					}
				}
			}
		})
	}
}
