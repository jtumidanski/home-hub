package apikey

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	jwtgo "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
)

const (
	internalToken = "internal-secret"
	exchangeURL   = "/internal/api-keys/exchange"
)

// switchableChecker lets a test change the memberships behind a mounted route.
type switchableChecker struct{ auth.MembershipChecker }

type exchangeAPI struct {
	*fixture
	issuer  *authjwt.Issuer
	members *switchableChecker
	router  *mux.Router
	gormLog *bytes.Buffer
}

func newExchangeAPI(t *testing.T) *exchangeAPI {
	t.Helper()
	f := newFixture(t)
	// The default GORM logger prints statements with their values.
	gormLog := &bytes.Buffer{}
	f.db.Logger = logger.New(log.New(gormLog, "", 0), logger.Config{LogLevel: logger.Warn})
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	issuer, err := authjwt.NewIssuer(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "test-kid")
	if err != nil {
		t.Fatalf("failed to create issuer: %v", err)
	}
	l, hook := test.NewNullLogger()
	l.SetLevel(logrus.TraceLevel)
	f.hook = hook
	members := &switchableChecker{f.checker}
	router := mux.NewRouter()
	InitializeInternalRoutes(f.db, issuer, members, internalToken)(l, router)
	return &exchangeAPI{fixture: f, issuer: issuer, members: members, router: router, gormLog: gormLog}
}

func (a *exchangeAPI) post(authorization, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, exchangeURL, strings.NewReader(body))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	return w
}

func (a *exchangeAPI) exchange(raw string) *httptest.ResponseRecorder {
	return a.post("Bearer "+internalToken, `{"key":"`+raw+`"}`)
}

func (a *exchangeAPI) ok(t *testing.T, raw string) ExchangeResponse {
	t.Helper()
	w := a.exchange(raw)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var res ExchangeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return res
}

func (a *exchangeAPI) set(t *testing.T, id uuid.UUID, column string, value any) {
	t.Helper()
	if err := a.db.Model(&Entity{}).Where("id = ?", id).UpdateColumn(column, value).Error; err != nil {
		t.Fatalf("set %s: %v", column, err)
	}
}

func (a *exchangeAPI) row(t *testing.T, id uuid.UUID) Entity {
	t.Helper()
	var e Entity
	if err := a.db.Where("id = ?", id).First(&e).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	return e
}

// assertNoSecrets checks every log line for the submitted key, its hash and its
// display prefix.
func (a *exchangeAPI) assertNoSecrets(t *testing.T, raw string) {
	t.Helper()
	out := a.gormLog.String()
	for _, e := range a.hook.AllEntries() {
		out += e.Message + fmt.Sprint(e.Data)
	}
	for _, secret := range []string{raw, hashKey(raw), raw[:min(len(raw), displayPrefixLen)]} {
		if strings.Contains(out, secret) {
			t.Errorf("log holds %q: %s", secret, out)
		}
	}
}

func TestExchange_Success(t *testing.T) {
	a := newExchangeAPI(t)
	m, raw := a.create(t)

	w := a.exchange(raw)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type %q", got)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q", got)
	}
	var fields map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := []string{"access_level", "household_id", "key_expires_at", "key_id", "tenant_id", "token", "token_expires_at", "user_id"}
	if got := slices.Sorted(maps.Keys(fields)); !slices.Equal(got, want) {
		t.Errorf("fields %v, want %v", got, want)
	}
	var res ExchangeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res.KeyID != m.Id() || res.UserID != a.grant.UserID || res.TenantID != a.grant.TenantID ||
		res.HouseholdID != a.grant.HouseholdID || res.AccessLevel != auth.AccessReadWrite {
		t.Errorf("unexpected response: %+v", res)
	}
	if res.KeyExpiresAt == nil || !res.KeyExpiresAt.Equal(*m.ExpiresAt()) {
		t.Errorf("key_expires_at %v, want %v", res.KeyExpiresAt, m.ExpiresAt())
	}

	claims := &authjwt.Claims{}
	if _, err := jwtgo.ParseWithClaims(res.Token, claims, func(*jwtgo.Token) (interface{}, error) {
		return a.issuer.PublicKey(), nil
	}); err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims.TokenUse != auth.TokenUseAgent || claims.APIKeyID != m.Id() || claims.AccessLevel != auth.AccessReadWrite ||
		claims.UserID != a.grant.UserID || claims.TenantID != a.grant.TenantID || claims.HouseholdID != a.grant.HouseholdID || claims.Email != "" {
		t.Errorf("unexpected claims: %+v", claims)
	}
	if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != time.Minute {
		t.Errorf("lifetime %v, want 60s", got)
	}
	if !res.TokenExpiresAt.Equal(claims.ExpiresAt.Time) {
		t.Errorf("token_expires_at %v, exp %v", res.TokenExpiresAt, claims.ExpiresAt.Time)
	}

	calls := a.checker.Calls()
	if got := calls[len(calls)-1]; got != a.grant {
		t.Errorf("checked %+v, want %+v", got, a.grant)
	}
	a.assertNoSecrets(t, raw)
}

func TestExchange_KeyWithoutExpiry(t *testing.T) {
	a := newExchangeAPI(t)
	m, raw := a.create(t)
	a.set(t, m.Id(), "expires_at", nil)

	w := a.exchange(raw)

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"key_expires_at":null`) {
		t.Errorf("status %d: %s", w.Code, w.Body.String())
	}
}

func TestExchange_Rejections(t *testing.T) {
	past := time.Now().UTC().Add(-time.Hour)
	unknown := keyPrefix + strings.Repeat("a", 64)
	body := func(raw string) string { return `{"key":"` + raw + `"}` }
	padded := func(raw string, n int) string { return body(raw) + strings.Repeat(" ", n-len(body(raw))) }

	var first *httptest.ResponseRecorder
	reasons := map[string]string{}
	for _, tc := range []struct {
		name   string
		reason string
		known  bool // the log names the key and its user
		body   func(t *testing.T, a *exchangeAPI, m Model, raw string) string
	}{
		{name: "malformed", reason: "malformed_key", body: func(_ *testing.T, _ *exchangeAPI, _ Model, raw string) string {
			return body(strings.ToUpper(raw))
		}},
		{name: "unknown", reason: "unknown_key", body: func(*testing.T, *exchangeAPI, Model, string) string {
			return body(unknown)
		}},
		{name: "revoked", reason: "revoked", known: true, body: func(t *testing.T, a *exchangeAPI, m Model, raw string) string {
			if err := a.p.Revoke(m.Id(), a.grant.UserID); err != nil {
				t.Fatalf("revoke: %v", err)
			}
			return body(raw)
		}},
		{name: "revoked and expired", reason: "revoked", known: true, body: func(t *testing.T, a *exchangeAPI, m Model, raw string) string {
			a.set(t, m.Id(), "revoked_at", past)
			a.set(t, m.Id(), "expires_at", past)
			return body(raw)
		}},
		{name: "expired", reason: "expired", known: true, body: func(t *testing.T, a *exchangeAPI, m Model, raw string) string {
			a.set(t, m.Id(), "expires_at", past)
			return body(raw)
		}},
		{name: "removed member", reason: "not_member", known: true, body: func(_ *testing.T, a *exchangeAPI, _ Model, raw string) string {
			a.members.MembershipChecker = authtest.NewFakeChecker()
			return body(raw)
		}},
		{name: "not JSON", reason: "invalid_body", body: func(_ *testing.T, _ *exchangeAPI, _ Model, raw string) string {
			return raw
		}},
		{name: "trailing data", reason: "invalid_body", body: func(_ *testing.T, _ *exchangeAPI, _ Model, raw string) string {
			return body(raw) + "x"
		}},
		{name: "over 1 KiB", reason: "body_too_large", body: func(_ *testing.T, _ *exchangeAPI, _ Model, raw string) string {
			return padded(raw, 1025)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newExchangeAPI(t)
			m, raw := a.create(t)
			sent := tc.body(t, a, m, raw)
			a.hook.Reset()

			w := a.post("Bearer "+internalToken, sent)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if first == nil {
				first = w
			}
			if w.Body.String() != first.Body.String() || !reflect.DeepEqual(w.Header(), first.Header()) {
				t.Errorf("response differs: %v %q, want %v %q", w.Header(), w.Body.String(), first.Header(), first.Body.String())
			}
			entries := a.hook.AllEntries()
			if len(entries) != 1 {
				t.Fatalf("%d log entries, want 1", len(entries))
			}
			fields := entries[0].Data
			if fields["reason"] != tc.reason {
				t.Errorf("reason %v, want %q", fields["reason"], tc.reason)
			}
			reasons[tc.reason] = tc.name
			want := []string{"reason"}
			if tc.known {
				want = []string{"key_id", "reason", "user_id"}
				if fields["key_id"] != m.Id().String() || fields["user_id"] != a.grant.UserID.String() {
					t.Errorf("fields %v", fields)
				}
			}
			if got := slices.Sorted(maps.Keys(fields)); !slices.Equal(got, want) {
				t.Errorf("log fields %v, want %v", got, want)
			}
			if a.row(t, m.Id()).LastUsedAt != nil {
				t.Error("a rejected exchange set last_used_at")
			}
			a.assertNoSecrets(t, raw)
			a.assertNoSecrets(t, strings.ToUpper(raw))
			a.assertNoSecrets(t, unknown)
		})
	}
	if len(reasons) != 7 {
		t.Errorf("reasons %v, want 7 distinct", reasons)
	}

	t.Run("exactly 1 KiB is accepted", func(t *testing.T) {
		a := newExchangeAPI(t)
		_, raw := a.create(t)
		if w := a.post("Bearer "+internalToken, padded(raw, 1024)); w.Code != http.StatusOK {
			t.Errorf("status %d: %s", w.Code, w.Body.String())
		}
	})
}

func TestExchange_MembershipUnavailable(t *testing.T) {
	a := newExchangeAPI(t)
	m, raw := a.create(t)
	a.checker.FailWith(errors.New("boom"))

	w := a.exchange(raw)

	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"code":"membership_unavailable"`) || strings.Contains(w.Body.String(), "boom") {
		t.Errorf("status %d: %s", w.Code, w.Body.String())
	}
	if a.row(t, m.Id()).LastUsedAt != nil {
		t.Error("last_used_at was set")
	}
	a.assertNoSecrets(t, raw)
}

func TestExchange_LookupError(t *testing.T) {
	a := newExchangeAPI(t)
	_, raw := a.create(t)
	if err := a.db.Callback().Query().Before("gorm:query").Register("test:fail", func(tx *gorm.DB) {
		_ = tx.AddError(errors.New("boom"))
	}); err != nil {
		t.Fatalf("register: %v", err)
	}

	w := a.exchange(raw)

	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "boom") {
		t.Errorf("status %d: %s", w.Code, w.Body.String())
	}
	a.assertNoSecrets(t, raw)
}

func TestExchange_InternalToken(t *testing.T) {
	a := newExchangeAPI(t)
	_, raw := a.create(t)
	body := `{"key":"` + raw + `"}`
	for name, authorization := range map[string]string{"missing": "", "wrong": "Bearer nope", "no scheme": internalToken} {
		if w := a.post(authorization, body); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}

	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	InitializeInternalRoutes(a.db, a.issuer, a.checker, "")(l, router)
	a.router = router
	for name, authorization := range map[string]string{"unconfigured, missing": "", "unconfigured, empty": "Bearer "} {
		if w := a.post(authorization, body); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
}

func TestExchange_LastUsedAt(t *testing.T) {
	a := newExchangeAPI(t)
	m, raw := a.create(t)
	updatedAt := a.row(t, m.Id()).UpdatedAt

	a.ok(t, raw)
	first := a.row(t, m.Id())
	if first.LastUsedAt == nil || time.Since(*first.LastUsedAt) > 10*time.Second {
		t.Fatalf("last_used_at %v, want now", first.LastUsedAt)
	}
	if !first.UpdatedAt.Equal(updatedAt) {
		t.Errorf("updated_at changed: %v -> %v", updatedAt, first.UpdatedAt)
	}

	recent := time.Now().UTC().Add(-30 * time.Second)
	a.set(t, m.Id(), "last_used_at", recent)
	a.ok(t, raw)
	if got := a.row(t, m.Id()).LastUsedAt; !got.Equal(recent) {
		t.Errorf("last_used_at %v after 30s, want unchanged %v", got, recent)
	}

	old := time.Now().UTC().Add(-61 * time.Second)
	a.set(t, m.Id(), "last_used_at", old)
	a.ok(t, raw)
	if got := a.row(t, m.Id()).LastUsedAt; time.Since(*got) > 10*time.Second {
		t.Errorf("last_used_at %v after 61s, want now", got)
	}
}

func TestExchange_LastUsedAtFailureDoesNotBlock(t *testing.T) {
	a := newExchangeAPI(t)
	m, raw := a.create(t)
	if err := a.db.Callback().Update().Before("gorm:update").Register("test:fail", func(tx *gorm.DB) {
		_ = tx.AddError(errors.New("boom"))
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	a.hook.Reset()

	a.ok(t, raw)

	e := a.hook.LastEntry()
	if e == nil || e.Level != logrus.WarnLevel || e.Data["key_id"] != m.Id().String() {
		t.Errorf("want a warning naming the key, got %+v", e)
	}
	if a.row(t, m.Id()).LastUsedAt != nil {
		t.Error("the update was not failed")
	}
	a.assertNoSecrets(t, raw)
}

func TestExchange_RejoinedMemberUsesSameKey(t *testing.T) {
	a := newExchangeAPI(t)
	_, raw := a.create(t)
	a.ok(t, raw)

	a.members.MembershipChecker = authtest.NewFakeChecker()
	if w := a.exchange(raw); w.Code != http.StatusUnauthorized {
		t.Fatalf("after leaving: status %d", w.Code)
	}

	a.members.MembershipChecker = a.checker
	a.ok(t, raw)
}

// The auth service's claims and the shared middleware's claims are separate
// structs; this proves they agree.
func TestAgentTokenAcceptedBySharedMiddleware(t *testing.T) {
	a := newExchangeAPI(t)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(authjwt.BuildJWKS(a.issuer))
	}))
	t.Cleanup(jwks.Close)
	l, _ := test.NewNullLogger()
	var seen *auth.Claims
	router := mux.NewRouter()
	router.Use(auth.Middleware(l, auth.NewValidator(l, jwks.URL), authtest.NewFakeChecker(a.grant)))
	router.HandleFunc("/things", func(_ http.ResponseWriter, r *http.Request) {
		seen, _ = auth.ClaimsFromContext(r.Context())
	}).Methods(http.MethodGet, http.MethodPost)

	m, raw, err := a.p.Create(a.grant.UserID, CreateAttrs{Name: "reader", HouseholdID: a.grant.HouseholdID, AccessLevel: auth.AccessRead})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	token := a.ok(t, raw).Token
	do := func(method string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, "/things", nil)
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	if w := do(http.MethodGet); w.Code != http.StatusOK {
		t.Fatalf("GET status %d: %s", w.Code, w.Body.String())
	}
	if seen == nil || !seen.IsAgent() || seen.UserID != a.grant.UserID || seen.TenantID != a.grant.TenantID ||
		seen.HouseholdID != a.grant.HouseholdID || seen.APIKeyID != m.Id() || seen.AccessLevel != auth.AccessRead {
		t.Errorf("claims %+v", seen)
	}

	seen = nil
	w := do(http.MethodPost)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":"context_forbidden"`) || seen != nil {
		t.Errorf("POST with a read token: status %d: %s", w.Code, w.Body.String())
	}
}
