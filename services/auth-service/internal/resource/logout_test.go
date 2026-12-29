package resource

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"

	jwtgo "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/auth-service/internal/config"
	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/services/auth-service/internal/refreshtoken"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

func TestLogout(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	issuer, err := authjwt.NewIssuer(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "test-kid")
	if err != nil {
		t.Fatalf("failed to create issuer: %v", err)
	}
	userID := uuid.New()
	browser, err := issuer.Issue(userID, "test@example.com", uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}
	agent, err := jwtgo.NewWithClaims(jwtgo.SigningMethodRS256, authjwt.Claims{
		UserID:      userID,
		TokenUse:    auth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: auth.AccessReadWrite,
	}).SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}

	for _, tc := range []struct {
		name        string
		token       string
		wantStatus  int
		wantCookies int
		wantRevoked bool
	}{
		{name: "browser token", token: browser, wantStatus: http.StatusNoContent, wantCookies: 2, wantRevoked: true},
		{name: "no cookie", wantStatus: http.StatusNoContent, wantCookies: 2},
		{name: "invalid cookie", token: "garbage", wantStatus: http.StatusNoContent, wantCookies: 2},
		{name: "agent token", token: agent, wantStatus: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatalf("failed to open test db: %v", err)
			}
			if err := refreshtoken.Migration(db); err != nil {
				t.Fatalf("migration failed: %v", err)
			}
			l, _ := test.NewNullLogger()
			refresh, err := refreshtoken.NewProcessor(l, t.Context(), db).Create(userID)
			if err != nil {
				t.Fatalf("failed to create refresh token: %v", err)
			}
			router := mux.NewRouter()
			InitializeRoutes(db, issuer, config.OIDCConfig{})(l, server.GetServerInformation(), router)

			req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: "access_token", Value: tc.token})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if n := len(w.Result().Cookies()); n != tc.wantCookies {
				t.Errorf("%d cookies set, want %d", n, tc.wantCookies)
			}
			_, err = refreshtoken.NewProcessor(l, t.Context(), db).Validate(refresh)
			if revoked := err != nil; revoked != tc.wantRevoked {
				t.Errorf("refresh token revoked %v, want %v", revoked, tc.wantRevoked)
			}
		})
	}
}
