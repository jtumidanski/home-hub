package user

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jwtgo "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func setupResourceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatalf("migration failed: %v", err)
	}
	return db
}

func testResourceIssuer(t *testing.T) *authjwt.Issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
	pemKey := string(pem.EncodeToMemory(block))

	issuer, err := authjwt.NewIssuer(pemKey, "test-kid")
	if err != nil {
		t.Fatalf("failed to create issuer: %v", err)
	}
	return issuer
}

func setupRouter(t *testing.T, db *gorm.DB, issuer *authjwt.Issuer) *mux.Router {
	t.Helper()
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	si := server.GetServerInformation()
	InitializeRoutes(db, issuer)(l, si, router)
	return router
}

func createUser(t *testing.T, db *gorm.DB, email, name string) Model {
	t.Helper()
	l, _ := test.NewNullLogger()
	proc := NewProcessor(l, context.Background(), db)
	m, err := proc.FindOrCreate(email, name, "Given", "Family", "")
	if err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	return m
}

func addAuthCookie(t *testing.T, r *http.Request, issuer *authjwt.Issuer, userID uuid.UUID, email string) *http.Request {
	t.Helper()
	token, err := issuer.Issue(userID, email, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}
	r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	return r
}

func TestPatchMeHandler(t *testing.T) {
	t.Run("sets dicebear avatar", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "patch@example.com", "Patch User")
		body := `{"data":{"type":"users","attributes":{"avatarUrl":"dicebear:adventurer:seed123"}}}`
		req := httptest.NewRequest(http.MethodPatch, "/users/me", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "dicebear:adventurer:seed123") {
			t.Error("expected dicebear avatar in response")
		}
	})

	t.Run("clears avatar with empty string", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "clear@example.com", "Clear User")
		body := `{"data":{"type":"users","attributes":{"avatarUrl":""}}}`
		req := httptest.NewRequest(http.MethodPatch, "/users/me", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("invalid format returns 422", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "invalid@example.com", "Invalid User")
		body := `{"data":{"type":"users","attributes":{"avatarUrl":"https://evil.com/hack.png"}}}`
		req := httptest.NewRequest(http.MethodPatch, "/users/me", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("expected 422, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		body := `{"data":{"type":"users","attributes":{"avatarUrl":"dicebear:adventurer:seed"}}}`
		req := httptest.NewRequest(http.MethodPatch, "/users/me", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/vnd.api+json")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", w.Code)
		}
	})
}

func TestListUsersHandler(t *testing.T) {
	t.Run("returns users by IDs", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u1 := createUser(t, db, "user1@example.com", "User One")
		u2 := createUser(t, db, "user2@example.com", "User Two")

		ids := u1.Id().String() + "," + u2.Id().String()
		req := httptest.NewRequest(http.MethodGet, "/users?filter[ids]="+ids, nil)
		req = addAuthCookie(t, req, issuer, u1.Id(), u1.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		body := w.Body.String()
		if !strings.Contains(body, "user1@example.com") || !strings.Contains(body, "user2@example.com") {
			t.Error("expected both users in response")
		}
	})

	t.Run("missing filter returns 400", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "caller@example.com", "Caller")
		req := httptest.NewRequest(http.MethodGet, "/users", nil)
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d", w.Code)
		}
	})

	t.Run("too many IDs returns 400", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "caller2@example.com", "Caller")
		ids := make([]string, 51)
		for i := range ids {
			ids[i] = uuid.New().String()
		}
		req := httptest.NewRequest(http.MethodGet, "/users?filter[ids]="+strings.Join(ids, ","), nil)
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "caller3@example.com", "Caller")
		req := httptest.NewRequest(http.MethodGet, "/users?filter[ids]=not-a-uuid", nil)
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d", w.Code)
		}
	})

	t.Run("unknown IDs returns empty list", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		u := createUser(t, db, "caller5@example.com", "Caller")
		ids := uuid.New().String()
		req := httptest.NewRequest(http.MethodGet, "/users?filter[ids]="+ids, nil)
		req = addAuthCookie(t, req, issuer, u.Id(), u.Email())
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		db := setupResourceTestDB(t)
		issuer := testResourceIssuer(t)
		router := setupRouter(t, db, issuer)

		req := httptest.NewRequest(http.MethodGet, "/users?filter[ids]="+uuid.New().String(), nil)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", w.Code)
		}
	})
}

// agentRouter returns a router together with a signed agent token for u.
func agentRouter(t *testing.T) (*mux.Router, Model, string) {
	t.Helper()
	db := setupResourceTestDB(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	issuer, err := authjwt.NewIssuer(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "test-kid")
	if err != nil {
		t.Fatalf("failed to create issuer: %v", err)
	}
	u := createUser(t, db, "agent@example.com", "Agent User")
	token, err := jwtgo.NewWithClaims(jwtgo.SigningMethodRS256, authjwt.Claims{
		UserID:      u.Id(),
		TokenUse:    auth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: auth.AccessReadWrite,
	}).SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}
	return setupRouter(t, db, issuer), u, token
}

func TestAgentTokenRejected(t *testing.T) {
	router, u, token := agentRouter(t)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/users/me", ""},
		{http.MethodPatch, "/users/me", `{"data":{"type":"users","attributes":{"avatarUrl":""}}}`},
		{http.MethodGet, "/users?filter[ids]=" + u.Id().String(), ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want 401", tc.method, tc.path, w.Code)
		}
	}
}
