package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/shared/go/logging"
	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

const (
	headerTenantID    = "X-Tenant-ID"
	headerHouseholdID = "X-Household-ID"
)

// Requested is the tenant and household named by the request headers.
type Requested struct {
	TenantID    uuid.UUID
	HouseholdID uuid.UUID
}

// RequestedContext returns the IDs named by the X-Tenant-ID and X-Household-ID
// headers; an absent or malformed header yields uuid.Nil.
//
// The values are UNVERIFIED: they are whatever the caller sent. Never scope data
// access by them without a membership check.
func RequestedContext(r *http.Request) Requested {
	tenantID, _ := parseIDHeader(r, headerTenantID)
	householdID, _ := parseIDHeader(r, headerHouseholdID)
	return Requested{TenantID: tenantID, HouseholdID: householdID}
}

// parseIDHeader returns uuid.Nil for an absent header, and ok=false for a
// malformed one.
func parseIDHeader(r *http.Request, name string) (uuid.UUID, bool) {
	h := r.Header.Get(name)
	if h == "" {
		return uuid.Nil, true
	}
	parsed, err := uuid.Parse(h)
	if err != nil {
		return uuid.Nil, false
	}
	return parsed, true
}

// IdentityMiddleware authenticates a browser user without selecting a tenant or
// household, for routes that are about the user alone. Agent tokens are refused.
func IdentityMiddleware(l *logrus.Logger, v *Validator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := authenticate(l, v, w, r)
			if !ok {
				return
			}
			if claims.IsAgent() {
				deny(l, w, "agent token on identity route", claims.UserID, Requested{TenantID: claims.TenantID, HouseholdID: claims.HouseholdID})
				return
			}
			ctx := authContext(r.Context(), claims, uuid.Nil, uuid.Nil)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// authenticate validates the access_token cookie, writing the 401 itself.
func authenticate(l *logrus.Logger, v *Validator, w http.ResponseWriter, r *http.Request) (*Claims, bool) {
	cookie, err := r.Cookie("access_token")
	if err != nil {
		writeUnauthorized(w)
		return nil, false
	}
	claims, err := v.Validate(cookie.Value)
	if err != nil {
		l.WithField("reason", invalidTokenReason(err)).Warn("invalid JWT")
		writeUnauthorized(w)
		return nil, false
	}
	return claims, true
}

// authContext stores the tenant context, log fields and claims.
func authContext(ctx context.Context, claims *Claims, tenantID, householdID uuid.UUID) context.Context {
	ctx = tenant.WithContext(ctx, tenant.New(tenantID, householdID, claims.UserID))
	ctx = logging.WithField(ctx, "user_id", claims.UserID.String())
	ctx = logging.WithField(ctx, "tenant_id", tenantID.String())
	ctx = logging.WithField(ctx, "household_id", householdID.String())
	return context.WithValue(ctx, claimsKey, claims)
}
