// Package auth provides JWT validation, JWKS-based key resolution,
// and authentication middleware for downstream services.
package auth

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// Claims represents the JWT claims used by Home Hub.
type Claims struct {
	jwt.RegisteredClaims
	UserID      uuid.UUID `json:"user_id"`
	Email       string    `json:"email"`
	TenantID    uuid.UUID `json:"tenant_id"`
	HouseholdID uuid.UUID `json:"household_id"`
	TokenUse    string    `json:"token_use,omitempty"` // "agent" or absent
	APIKeyID    uuid.UUID `json:"api_key_id"`          // uuid.Nil on browser tokens
	AccessLevel string    `json:"access_level,omitempty"`
}

// Values of the agent-token claims.
const (
	TokenUseAgent   = "agent"
	AccessRead      = "read"
	AccessReadWrite = "read_write"
)

// IsAgent reports whether the claims belong to an agent token.
func (c *Claims) IsAgent() bool {
	return c.TokenUse == TokenUseAgent
}

// Validator validates JWTs against a JWKS endpoint.
type Validator struct {
	jwksURL string
	keySet  *cachedKeySet
	logger  *logrus.Logger
}

type cachedKeySet struct {
	mu      sync.RWMutex
	keys    map[string]interface{}
	fetched time.Time
	ttl     time.Duration
}

// NewValidator creates a JWT validator that fetches keys from the given JWKS URL.
func NewValidator(l *logrus.Logger, jwksURL string) *Validator {
	return &Validator{
		jwksURL: jwksURL,
		logger:  l,
		keySet: &cachedKeySet{
			keys: make(map[string]interface{}),
			ttl:  5 * time.Minute,
		},
	}
}

// Validate parses and validates a JWT string, returning the claims.
func (v *Validator) Validate(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, v.keyFunc)
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func (v *Validator) keyFunc(token *jwt.Token) (interface{}, error) {
	if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
		return nil, errors.New("unexpected signing method")
	}

	kid, ok := token.Header["kid"].(string)
	if !ok {
		return nil, errors.New("missing kid in token header")
	}

	key, err := v.getKey(kid)
	if err != nil {
		return nil, &keyResolutionError{err: err}
	}
	return key, nil
}

func (v *Validator) getKey(kid string) (interface{}, error) {
	v.keySet.mu.RLock()
	if key, ok := v.keySet.keys[kid]; ok && time.Since(v.keySet.fetched) < v.keySet.ttl {
		v.keySet.mu.RUnlock()
		return key, nil
	}
	v.keySet.mu.RUnlock()

	if err := v.refreshKeys(); err != nil {
		return nil, err
	}

	v.keySet.mu.RLock()
	defer v.keySet.mu.RUnlock()
	key, ok := v.keySet.keys[kid]
	if !ok {
		return nil, errors.New("key not found in JWKS")
	}
	return key, nil
}

func (v *Validator) refreshKeys() error {
	return FetchJWKS(v.jwksURL, v.keySet)
}

type ctxKey string

const claimsKey ctxKey = "claims"

// ClaimsFromContext retrieves JWT claims from the request context.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey).(*Claims)
	return c, ok
}
