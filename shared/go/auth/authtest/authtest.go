// Package authtest provides token signing, a fake membership checker and a
// route guard assertion for testing services that use shared/go/auth.
package authtest

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/shared/go/auth"
)

const keyID = "authtest-key"

// Env is a signing key together with a Validator that trusts it.
type Env struct {
	Validator *auth.Validator
	key       *rsa.PrivateKey
}

// NewEnv generates an RSA key and serves it from a JWKS test server.
func NewEnv(t testing.TB) *Env {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	jwks, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"kid": keyID,
		"use": "sig",
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}})
	if err != nil {
		t.Fatalf("marshal JWKS: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(jwks)
	}))
	t.Cleanup(srv.Close)

	l := logrus.New()
	l.SetOutput(t.Output())
	return &Env{Validator: auth.NewValidator(l, srv.URL), key: key}
}

// BrowserToken signs a token for userID with no tenant or household claims.
func (e *Env) BrowserToken(t testing.TB, userID uuid.UUID) string {
	t.Helper()
	return e.sign(t, auth.Claims{UserID: userID})
}

// AgentToken signs c as given, filling any unset registered claims. The caller
// sets TokenUse and the other agent claims.
func (e *Env) AgentToken(t testing.TB, c auth.Claims) string {
	t.Helper()
	return e.sign(t, c)
}

func (e *Env) sign(t testing.TB, c auth.Claims) string {
	t.Helper()

	now := time.Now()
	if c.Subject == "" {
		c.Subject = c.UserID.String()
	}
	if c.IssuedAt == nil {
		c.IssuedAt = jwt.NewNumericDate(now)
	}
	if c.ExpiresAt == nil {
		c.ExpiresAt = jwt.NewNumericDate(now.Add(time.Minute))
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	token.Header["kid"] = keyID
	signed, err := token.SignedString(e.key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

// Call identifies a user, tenant and household: a grant, or a recorded check.
type Call struct {
	UserID      uuid.UUID
	TenantID    uuid.UUID
	HouseholdID uuid.UUID
}

// FakeChecker is an in-memory auth.MembershipChecker.
type FakeChecker struct {
	mu     sync.Mutex
	grants []Call
	calls  []Call
	err    error
}

// NewFakeChecker allows exactly the given grants and denies everything else.
func NewFakeChecker(grants ...Call) *FakeChecker {
	return &FakeChecker{grants: slices.Clone(grants)}
}

// FailWith makes every later Check return err.
func (f *FakeChecker) FailWith(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// Calls returns the checks made so far, with the IDs as they were requested.
func (f *FakeChecker) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Check records the call and matches it against the grants. A requested
// uuid.Nil matches any granted ID; a missing tenant is answered from the grant.
func (f *FakeChecker) Check(_ context.Context, userID, tenantID, householdID uuid.UUID) (auth.Access, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{UserID: userID, TenantID: tenantID, HouseholdID: householdID})
	if f.err != nil {
		return auth.Access{}, f.err
	}
	if tenantID == uuid.Nil && householdID == uuid.Nil {
		return auth.Access{}, nil
	}
	for _, g := range f.grants {
		if g.UserID != userID ||
			(tenantID != uuid.Nil && tenantID != g.TenantID) ||
			(householdID != uuid.Nil && householdID != g.HouseholdID) {
			continue
		}
		return auth.Access{Allowed: true, TenantID: g.TenantID, HouseholdID: householdID}, nil
	}
	return auth.Access{}, nil
}

// AssertRoutesGuarded checks that every route under /api/v1 rejects a request
// without a token (401) and one whose tenant or household the user does not
// belong to (403 context_forbidden, after exactly one membership check). The
// router's middleware must use e.Validator and fc. Entries in exempt are
// "METHOD template"; each must match a route.
//
// A route is only counted as guarded when the probe request dispatches to it.
// A route that the probe cannot reach, because another route shadows it or
// because it needs a particular variable value, query or header, is reported
// and needs an exempt entry. A prefix route is probed at its prefix and at a
// subpath.
func AssertRoutesGuarded(t testing.TB, router *mux.Router, e *Env, fc *FakeChecker, exempt ...string) {
	t.Helper()

	used := make(map[string]bool, len(exempt))
	walked := 0
	err := router.Walk(func(r *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		template, err := r.GetPathTemplate()
		if err != nil || !strings.HasPrefix(template, "/api/v1") || r.GetHandler() == nil {
			return nil
		}
		methods, err := r.GetMethods()
		if err != nil {
			// The route is not restricted by method, so it serves all of them.
			methods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
		}
		for _, method := range methods {
			walked++
			entry := method + " " + template
			if slices.Contains(exempt, entry) {
				used[entry] = true
				continue
			}
			paths := []string{fillPath(template)}
			if isPrefix(r) {
				paths = append(paths, strings.TrimSuffix(paths[0], "/")+"/"+uuid.NewString())
			}
			for _, path := range paths {
				assertGuarded(t, router, r, e, fc, method, template, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk routes: %v", err)
	}
	if walked == 0 {
		t.Errorf("no routes under /api/v1 were walked")
	}
	for _, entry := range exempt {
		if !used[entry] {
			t.Errorf("exempt entry %q matched no route", entry)
		}
	}
}

// isPrefix reports whether the route serves every path below its template: only
// the regexp of a full path match is anchored at the end.
func isPrefix(r *mux.Route) bool {
	pattern, err := r.GetPathRegexp()
	return err == nil && !strings.HasSuffix(pattern, "$")
}

func assertGuarded(t testing.TB, router *mux.Router, walked *mux.Route, e *Env, fc *FakeChecker, method, template, path string) {
	t.Helper()

	// Without this, the assertions below could pass against another route.
	var match mux.RouteMatch
	if !router.Match(httptest.NewRequest(method, path, nil), &match) || match.Route != walked {
		t.Errorf("%s %s: probe %s does not dispatch to this route, so it cannot be checked", method, template, path)
		return
	}

	anonymous := httptest.NewRequest(method, path, nil)
	if rec, ok := serve(t, router, anonymous, method, template); ok && rec.Code != http.StatusUnauthorized {
		t.Errorf("%s %s without a cookie: status %d, want 401", method, template, rec.Code)
	}

	token := e.BrowserToken(t, uuid.New())
	foreign := httptest.NewRequest(method, path, nil)
	foreign.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	foreign.Header.Set("X-Tenant-ID", uuid.NewString())
	assertForbidden(t, router, fc, foreign, method, template, "foreign tenant")

	foreign = foreign.Clone(context.Background())
	foreign.Header.Set("X-Household-ID", uuid.NewString())
	assertForbidden(t, router, fc, foreign, method, template, "foreign tenant and household")
}

func assertForbidden(t testing.TB, router *mux.Router, fc *FakeChecker, req *http.Request, method, template, name string) {
	t.Helper()
	before := len(fc.Calls())
	rec, ok := serve(t, router, req, method, template)
	if !ok {
		return
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("%s %s with %s: status %d, want 403", method, template, name, rec.Code)
		return
	}
	if !strings.Contains(rec.Body.String(), `"code":"context_forbidden"`) {
		t.Errorf("%s %s with %s: body %q, want code context_forbidden", method, template, name, rec.Body.String())
	}
	if n := len(fc.Calls()) - before; n != 1 {
		t.Errorf("%s %s with %s: %d membership checks, want 1", method, template, name, n)
	}
}

// serve runs the request, reporting a panic against the route: a handler that
// is reached with nil dependencies panics.
func serve(t testing.TB, router *mux.Router, req *http.Request, method, template string) (rec *httptest.ResponseRecorder, ok bool) {
	t.Helper()
	rec = httptest.NewRecorder()
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("%s %s: handler panicked: %v", method, template, p)
			ok = false
		}
	}()
	router.ServeHTTP(rec, req)
	return rec, true
}

// fillPath replaces each {variable} in a mux template with a random UUID.
// Braces may nest inside a variable's pattern.
func fillPath(template string) string {
	var b strings.Builder
	depth := 0
	for _, c := range template {
		switch {
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				b.WriteString(uuid.NewString())
			}
		case depth == 0:
			b.WriteRune(c)
		}
	}
	return b.String()
}
