package auth

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// Option configures Middleware.
type Option func(*options)

type route struct{ method, pathTemplate string }

type options struct {
	readOnlyRoutes map[route]bool
}

// WithReadOnlyRoute lets read-only agent tokens call a route whose method would
// otherwise count as a write. pathTemplate is the full mux template, including
// any subrouter prefix.
func WithReadOnlyRoute(method, pathTemplate string) Option {
	return func(o *options) {
		o.readOnlyRoutes[route{method: method, pathTemplate: pathTemplate}] = true
	}
}

// Middleware returns HTTP middleware that validates the JWT cookie, checks on
// every request that the user belongs to the selected tenant and household, and
// injects the tenant context built from the checker's answer.
func Middleware(l *logrus.Logger, v *Validator, mc MembershipChecker, opts ...Option) func(http.Handler) http.Handler {
	o := &options{readOnlyRoutes: map[route]bool{}}
	for _, opt := range opts {
		opt(o)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := authenticate(l, v, w, r)
			if !ok {
				return
			}

			var requested Requested
			if claims.IsAgent() {
				// Agent tokens carry their whole context; headers are ignored.
				if !completeAgentClaims(claims) {
					l.WithFields(logrus.Fields{"reason": "incomplete agent token", "user_id": claims.UserID.String()}).Warn("invalid JWT")
					writeUnauthorized(w)
					return
				}
				requested = Requested{TenantID: claims.TenantID, HouseholdID: claims.HouseholdID}
				if claims.AccessLevel == AccessRead && !o.isReadOnly(r) {
					deny(l, w, "read-only token used for a write", claims.UserID, requested)
					return
				}
			} else {
				requested, ok = browserContext(claims, r)
				if !ok {
					deny(l, w, "malformed context header", claims.UserID, requested)
					return
				}
			}

			if requested.TenantID == uuid.Nil && requested.HouseholdID == uuid.Nil {
				deny(l, w, "no tenant or household", claims.UserID, requested)
				return
			}

			access, err := mc.Check(r.Context(), claims.UserID, requested.TenantID, requested.HouseholdID)
			if err != nil {
				l.WithError(err).WithFields(denialFields("membership check failed", claims.UserID, requested)).Error("request denied")
				writeError(w, http.StatusServiceUnavailable, codeMembershipUnavailable)
				return
			}
			if !access.Allowed {
				deny(l, w, "not a member", claims.UserID, requested)
				return
			}

			ctx := authContext(r.Context(), claims, access.TenantID, access.HouseholdID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func completeAgentClaims(c *Claims) bool {
	return c.TenantID != uuid.Nil &&
		c.HouseholdID != uuid.Nil &&
		c.APIKeyID != uuid.Nil &&
		(c.AccessLevel == AccessRead || c.AccessLevel == AccessReadWrite)
}

// browserContext takes each ID from the claims when set and from the header
// otherwise. ok is false when a header that had to be used is malformed.
func browserContext(c *Claims, r *http.Request) (Requested, bool) {
	requested := Requested{TenantID: c.TenantID, HouseholdID: c.HouseholdID}
	ok := true
	if requested.TenantID == uuid.Nil {
		id, valid := parseIDHeader(r, headerTenantID)
		requested.TenantID, ok = id, ok && valid
	}
	if requested.HouseholdID == uuid.Nil {
		id, valid := parseIDHeader(r, headerHouseholdID)
		requested.HouseholdID, ok = id, ok && valid
	}
	return requested, ok
}

func (o *options) isReadOnly(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	current := mux.CurrentRoute(r)
	if current == nil {
		return false
	}
	template, err := current.GetPathTemplate()
	if err != nil {
		return false
	}
	return o.readOnlyRoutes[route{method: r.Method, pathTemplate: template}]
}

func denialFields(reason string, userID uuid.UUID, requested Requested) logrus.Fields {
	return logrus.Fields{
		"reason":                 reason,
		"user_id":                userID.String(),
		"requested_tenant_id":    requested.TenantID.String(),
		"requested_household_id": requested.HouseholdID.String(),
	}
}

// deny logs the reason and writes the one 403 body every denial shares.
func deny(l *logrus.Logger, w http.ResponseWriter, reason string, userID uuid.UUID, requested Requested) {
	l.WithFields(denialFields(reason, userID, requested)).Warn("request denied")
	writeError(w, http.StatusForbidden, codeContextForbidden)
}
