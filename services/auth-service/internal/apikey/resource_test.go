package apikey

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	jwtgo "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"

	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

type api struct {
	*fixture
	router  *mux.Router
	browser string
	agent   string
}

func newAPI(t *testing.T) *api {
	t.Helper()
	f := newFixture(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	issuer, err := authjwt.NewIssuer(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "test-kid")
	if err != nil {
		t.Fatalf("failed to create issuer: %v", err)
	}
	browser, err := issuer.Issue(f.grant.UserID, "test@example.com", uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}
	agent, err := jwtgo.NewWithClaims(jwtgo.SigningMethodRS256, authjwt.Claims{
		UserID:      f.grant.UserID,
		TokenUse:    auth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: auth.AccessReadWrite,
	}).SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	InitializeRoutes(f.db, issuer, f.checker)(l, server.GetServerInformation(), router)
	return &api{fixture: f, router: router, browser: browser, agent: agent}
}

func (a *api) do(method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	return w
}

// createBody builds a create request; extra is appended to the attributes.
func createBody(household uuid.UUID, extra string) string {
	return `{"data":{"type":"api-keys","attributes":{"name":" Claude Code ","household_id":"` +
		household.String() + `","access_level":"read_write"` + extra + `}}}`
}

type document struct {
	Type       string         `json:"type"`
	ID         string         `json:"id"`
	Attributes map[string]any `json:"attributes"`
}

var listAttributes = []string{"access_level", "created_at", "expires_at", "household_id", "key_prefix", "last_used_at", "name", "revoked_at", "status"}

func assertAttributes(t *testing.T, d document, want []string) {
	t.Helper()
	got := slices.Sorted(maps.Keys(d.Attributes))
	want = slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("attributes %v, want %v", got, want)
	}
}

func TestHTTP_CreateListRevoke(t *testing.T) {
	a := newAPI(t)

	w := a.do(http.MethodPost, "/auth/api-keys", a.browser, createBody(a.grant.HouseholdID, ""))
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q", got)
	}
	var created struct {
		Data document `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	d := created.Data
	assertAttributes(t, d, append([]string{"key"}, listAttributes...))
	raw, _ := d.Attributes["key"].(string)
	if !validFormat(raw) {
		t.Fatal("key has the wrong format")
	}
	if _, err := uuid.Parse(d.ID); err != nil || d.Type != "api-keys" {
		t.Errorf("type %q id %q", d.Type, d.ID)
	}
	for k, want := range map[string]any{
		"name": "Claude Code", "household_id": a.grant.HouseholdID.String(), "access_level": "read_write",
		"key_prefix": raw[:11], "status": "active", "last_used_at": nil, "revoked_at": nil,
	} {
		if d.Attributes[k] != want {
			t.Errorf("%s = %v, want %v", k, d.Attributes[k], want)
		}
	}
	// expires_in_days was omitted.
	createdAt, err := time.Parse(time.RFC3339, d.Attributes["created_at"].(string))
	if err != nil {
		t.Fatalf("created_at: %v", err)
	}
	expiresAt, err := time.Parse(time.RFC3339, d.Attributes["expires_at"].(string))
	if err != nil {
		t.Fatalf("expires_at: %v", err)
	}
	if got := expiresAt.Sub(createdAt); got != 90*24*time.Hour {
		t.Errorf("lifetime %v, want 90 days", got)
	}

	list := func() document {
		t.Helper()
		w := a.do(http.MethodGet, "/auth/api-keys", a.browser, "")
		if w.Code != http.StatusOK {
			t.Fatalf("list status %d: %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), raw[3:]) {
			t.Error("list holds the raw key")
		}
		var doc struct {
			Data []document `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || len(doc.Data) != 1 {
			t.Fatalf("list body %s (%v)", w.Body.String(), err)
		}
		return doc.Data[0]
	}
	listed := list()
	assertAttributes(t, listed, listAttributes)
	if listed.ID != d.ID || listed.Type != "api-keys" {
		t.Errorf("listed %q %q", listed.Type, listed.ID)
	}

	if w := a.do(http.MethodDelete, "/auth/api-keys/"+d.ID, a.browser, ""); w.Code != http.StatusNoContent {
		t.Fatalf("revoke status %d: %s", w.Code, w.Body.String())
	}
	revoked := list()
	if revoked.Attributes["status"] != "revoked" || revoked.Attributes["revoked_at"] == nil {
		t.Errorf("after revoke: %v", revoked.Attributes)
	}
	if w := a.do(http.MethodDelete, "/auth/api-keys/"+d.ID, a.browser, ""); w.Code != http.StatusNoContent {
		t.Errorf("second revoke status %d", w.Code)
	}
	if again := list(); again.Attributes["revoked_at"] != revoked.Attributes["revoked_at"] {
		t.Errorf("revoked_at changed: %v -> %v", revoked.Attributes["revoked_at"], again.Attributes["revoked_at"])
	}
}

func TestHTTP_CreateStatuses(t *testing.T) {
	for name, tc := range map[string]struct {
		extra     string
		body      func(a *api) string
		fail      bool
		seed      int
		want      int
		neverDies bool
	}{
		"never":             {extra: `,"expires_in_days":null`, want: http.StatusCreated, neverDies: true},
		"thirty":            {extra: `,"expires_in_days":30`, want: http.StatusCreated},
		"bad expiry":        {extra: `,"expires_in_days":7`, want: http.StatusBadRequest},
		"string expiry":     {extra: `,"expires_in_days":"30"`, want: http.StatusBadRequest},
		"fractional expiry": {extra: `,"expires_in_days":1.5`, want: http.StatusBadRequest},
		"bad household id": {body: func(*api) string {
			return `{"data":{"type":"api-keys","attributes":{"name":"n","household_id":"x","access_level":"read"}}}`
		}, want: http.StatusBadRequest},
		"blank name": {body: func(a *api) string {
			return strings.Replace(createBody(a.grant.HouseholdID, ""), " Claude Code ", "  ", 1)
		}, want: http.StatusBadRequest},
		"bad access level": {body: func(a *api) string {
			return strings.Replace(createBody(a.grant.HouseholdID, ""), "read_write", "admin", 1)
		}, want: http.StatusBadRequest},
		"not a member":       {body: func(*api) string { return createBody(uuid.New(), "") }, want: http.StatusForbidden},
		"checker error":      {fail: true, want: http.StatusServiceUnavailable},
		"twenty active keys": {seed: 20, want: http.StatusConflict},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			if tc.fail {
				a.checker.FailWith(errors.New("boom"))
			}
			for range tc.seed {
				a.seed(t, a.grant.UserID, time.Now().UTC(), nil, nil)
			}
			body := createBody(a.grant.HouseholdID, tc.extra)
			if tc.body != nil {
				body = tc.body(a)
			}

			w := a.do(http.MethodPost, "/auth/api-keys", a.browser, body)

			if w.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
			if tc.neverDies && !strings.Contains(w.Body.String(), `"expires_at":null`) {
				t.Errorf("want a null expires_at: %s", w.Body.String())
			}
			switch tc.want {
			case http.StatusForbidden:
				if !strings.Contains(w.Body.String(), `"code":"context_forbidden"`) {
					t.Errorf("body %s", w.Body.String())
				}
			case http.StatusServiceUnavailable:
				if !strings.Contains(w.Body.String(), `"code":"membership_unavailable"`) || strings.Contains(w.Body.String(), "boom") {
					t.Errorf("body %s", w.Body.String())
				}
			}
		})
	}
}

func TestHTTP_Authentication(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, a.grant.UserID, time.Now().UTC(), nil, nil)
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/auth/api-keys", ""},
		{http.MethodPost, "/auth/api-keys", createBody(a.grant.HouseholdID, "")},
		{http.MethodDelete, "/auth/api-keys/" + id.String(), ""},
	} {
		for name, tc := range map[string]struct {
			token string
			want  int
		}{
			"no cookie":      {"", http.StatusUnauthorized},
			"invalid cookie": {"garbage", http.StatusUnauthorized},
			"agent token":    {a.agent, http.StatusForbidden},
		} {
			if w := a.do(route.method, route.path, tc.token, route.body); w.Code != tc.want {
				t.Errorf("%s %s with %s: status %d, want %d", route.method, route.path, name, w.Code, tc.want)
			}
		}
	}
	keys, err := a.p.ListByUser(a.grant.UserID)
	if err != nil || len(keys) != 1 || keys[0].RevokedAt() != nil {
		t.Errorf("rejected requests changed the keys: %d keys, err %v", len(keys), err)
	}
}

func TestHTTP_RevokeNotFound(t *testing.T) {
	a := newAPI(t)
	foreign := a.seed(t, createUser(t, a.db), time.Now().UTC(), nil, nil)
	for path, want := range map[string]int{
		"/auth/api-keys/" + foreign.String(): http.StatusNotFound,
		"/auth/api-keys/" + uuid.NewString(): http.StatusNotFound,
		"/auth/api-keys/not-a-uuid":          http.StatusBadRequest,
	} {
		if w := a.do(http.MethodDelete, path, a.browser, ""); w.Code != want {
			t.Errorf("DELETE %s: status %d, want %d", path, w.Code, want)
		}
	}
}
