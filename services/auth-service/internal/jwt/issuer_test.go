package jwt

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtgo "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/jtumidanski/home-hub/shared/go/auth"
)

func generateTestKey(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
	return string(pem.EncodeToMemory(block))
}

func TestNewIssuer_ValidKey(t *testing.T) {
	pemKey := generateTestKey(t)
	issuer, err := NewIssuer(pemKey, "test-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if issuer.Kid() != "test-kid" {
		t.Errorf("expected kid test-kid, got %s", issuer.Kid())
	}
}

func TestNewIssuer_InvalidKey(t *testing.T) {
	_, err := NewIssuer("not-a-valid-pem", "test-kid")
	if err == nil {
		t.Error("expected error for invalid PEM")
	}
}

func TestIssue_ProducesValidJWT(t *testing.T) {
	pemKey := generateTestKey(t)
	issuer, err := NewIssuer(pemKey, "test-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	userID := uuid.New()
	tenantID := uuid.New()
	householdID := uuid.New()

	tokenStr, err := issuer.Issue(userID, "test@example.com", tenantID, householdID)
	if err != nil {
		t.Fatalf("unexpected error issuing: %v", err)
	}

	// Parse and validate
	claims := &Claims{}
	token, err := jwtgo.ParseWithClaims(tokenStr, claims, func(token *jwtgo.Token) (interface{}, error) {
		return issuer.PublicKey(), nil
	})
	if err != nil {
		t.Fatalf("failed to parse token: %v", err)
	}
	if !token.Valid {
		t.Error("token is not valid")
	}
	if claims.UserID != userID {
		t.Errorf("expected user ID %s, got %s", userID, claims.UserID)
	}
	if claims.Email != "test@example.com" {
		t.Errorf("expected email test@example.com, got %s", claims.Email)
	}
	if claims.TenantID != tenantID {
		t.Errorf("expected tenant ID %s, got %s", tenantID, claims.TenantID)
	}
	if claims.HouseholdID != householdID {
		t.Errorf("expected household ID %s, got %s", householdID, claims.HouseholdID)
	}
	if claims.Issuer != "home-hub-auth" {
		t.Errorf("expected issuer home-hub-auth, got %s", claims.Issuer)
	}
}

func TestIssue_IncludesKid(t *testing.T) {
	pemKey := generateTestKey(t)
	issuer, err := NewIssuer(pemKey, "my-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tokenStr, err := issuer.Issue(uuid.New(), "test@example.com", uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	parser := jwtgo.NewParser()
	token, _, err := parser.ParseUnverified(tokenStr, &Claims{})
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}
	kid, ok := token.Header["kid"].(string)
	if !ok || kid != "my-kid" {
		t.Errorf("expected kid my-kid, got %v", token.Header["kid"])
	}
}

func TestBuildJWKS(t *testing.T) {
	pemKey := generateTestKey(t)
	issuer, _ := NewIssuer(pemKey, "jwks-kid")

	jwks := BuildJWKS(issuer)
	if len(jwks.Keys) != 1 {
		t.Fatalf("expected 1 key, got %d", len(jwks.Keys))
	}
	key := jwks.Keys[0]
	if key.Kid != "jwks-kid" {
		t.Errorf("expected kid jwks-kid, got %s", key.Kid)
	}
	if key.Kty != "RSA" {
		t.Errorf("expected kty RSA, got %s", key.Kty)
	}
	if key.Alg != "RS256" {
		t.Errorf("expected alg RS256, got %s", key.Alg)
	}
	if key.Use != "sig" {
		t.Errorf("expected use sig, got %s", key.Use)
	}
	if key.N == "" {
		t.Error("expected non-empty N")
	}
	if key.E == "" {
		t.Error("expected non-empty E")
	}
}

func cookieRequest(t *testing.T, i *Issuer, c Claims) *http.Request {
	t.Helper()
	token, err := jwtgo.NewWithClaims(jwtgo.SigningMethodRS256, c).SignedString(i.privateKey)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	return r
}

func TestExtractClaimsFromCookie_AgentToken(t *testing.T) {
	issuer, err := NewIssuer(generateTestKey(t), "test-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	agent := Claims{
		UserID:      uuid.New(),
		TokenUse:    auth.TokenUseAgent,
		APIKeyID:    uuid.New(),
		AccessLevel: auth.AccessRead,
	}

	claims, err := ExtractClaimsFromCookie(cookieRequest(t, issuer, agent), issuer.PublicKey())
	if !errors.Is(err, ErrAgentToken) || claims != nil {
		t.Errorf("got claims %v, err %v; want nil, ErrAgentToken", claims, err)
	}

	// An expired agent token is just an invalid token.
	agent.ExpiresAt = jwtgo.NewNumericDate(time.Now().Add(-time.Minute))
	_, err = ExtractClaimsFromCookie(cookieRequest(t, issuer, agent), issuer.PublicKey())
	if err == nil || errors.Is(err, ErrAgentToken) {
		t.Errorf("expired agent token: err %v, want an error other than ErrAgentToken", err)
	}

	// So is one signed by another key.
	other, err := NewIssuer(generateTestKey(t), "test-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	agent.ExpiresAt = nil
	_, err = ExtractClaimsFromCookie(cookieRequest(t, other, agent), issuer.PublicKey())
	if err == nil || errors.Is(err, ErrAgentToken) {
		t.Errorf("foreign agent token: err %v, want an error other than ErrAgentToken", err)
	}
}

func TestExtractClaimsFromCookie_BrowserToken(t *testing.T) {
	issuer, err := NewIssuer(generateTestKey(t), "test-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	userID := uuid.New()
	token, err := issuer.Issue(userID, "test@example.com", uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("unexpected error issuing: %v", err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	claims, err := ExtractClaimsFromCookie(r, issuer.PublicKey())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if claims.UserID != userID || claims.TokenUse != "" {
		t.Errorf("unexpected claims: %+v", claims)
	}
}

func TestIssueAgent(t *testing.T) {
	issuer, err := NewIssuer(generateTestKey(t), "agent-kid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	userID, tenantID, householdID, keyID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	tokenStr, expiresAt, err := issuer.IssueAgent(userID, tenantID, householdID, keyID, auth.AccessRead)
	if err != nil {
		t.Fatalf("unexpected error issuing: %v", err)
	}

	claims := &Claims{}
	token, err := jwtgo.ParseWithClaims(tokenStr, claims, func(*jwtgo.Token) (interface{}, error) {
		return issuer.PublicKey(), nil
	})
	if err != nil {
		t.Fatalf("failed to parse token: %v", err)
	}
	if token.Header["kid"] != "agent-kid" {
		t.Errorf("kid %v", token.Header["kid"])
	}
	if claims.Issuer != "home-hub-auth" || claims.Subject != userID.String() {
		t.Errorf("iss %q sub %q", claims.Issuer, claims.Subject)
	}
	if _, err := uuid.Parse(claims.ID); err != nil {
		t.Errorf("jti %q", claims.ID)
	}
	if claims.UserID != userID || claims.TenantID != tenantID || claims.HouseholdID != householdID || claims.APIKeyID != keyID {
		t.Errorf("unexpected IDs: %+v", claims)
	}
	if claims.TokenUse != auth.TokenUseAgent || claims.AccessLevel != auth.AccessRead || claims.Email != "" {
		t.Errorf("token_use %q access_level %q email %q", claims.TokenUse, claims.AccessLevel, claims.Email)
	}
	if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != time.Minute {
		t.Errorf("lifetime %v, want 60s", got)
	}
	if !expiresAt.Equal(claims.ExpiresAt.Time) || expiresAt.Location() != time.UTC || expiresAt.Nanosecond() != 0 {
		t.Errorf("expiresAt %v, exp claim %v", expiresAt, claims.ExpiresAt.Time)
	}
}
