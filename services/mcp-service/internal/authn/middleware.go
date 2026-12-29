package authn

import (
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/shared/go/logging"
)

// Each status has one constant body, so a refusal never says why.
const (
	unauthorizedBody = `{"error":"unauthorized"}`
	forbiddenBody    = `{"error":"forbidden"}`
	unavailableBody  = `{"error":"service_unavailable"}`
)

var keyPattern = regexp.MustCompile(`^hh_[0-9a-f]{64}$`)

// Middleware admits a request that carries a usable API key in its
// Authorization header and stores the key's principal in the context. A request
// with an Origin header must name one of allowedOrigins exactly.
//
// The key is exchanged on every request, so revocation takes effect at once.
// The request passed on has no Authorization header.
// Rejections are logged with a reason and never with a header value.
func Middleware(l *logrus.Logger, ex Exchanger, allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log := logging.WithContext(l, r.Context())

			for _, origin := range r.Header.Values("Origin") {
				if !slices.Contains(allowedOrigins, origin) {
					log.WithField("reason", "origin_not_allowed").Warn("MCP request rejected")
					writeError(w, http.StatusForbidden, forbiddenBody)
					return
				}
			}

			key, reason := bearerKey(r.Header)
			if reason != "" {
				log.WithField("reason", reason).Warn("MCP request rejected")
				writeUnauthorized(w)
				return
			}

			principal, err := ex.Exchange(r.Context(), key)
			if errors.Is(err, ErrUnauthorized) {
				log.WithField("reason", "key_refused").Warn("MCP request rejected")
				writeUnauthorized(w)
				return
			}
			if err != nil {
				log.WithError(err).WithField("reason", "exchange_unavailable").Error("MCP request rejected")
				writeError(w, http.StatusServiceUnavailable, unavailableBody)
				return
			}

			// The SDK hands request headers to tool handlers, so the key stops
			// here. Clone leaves the caller's header map untouched.
			authenticated := r.Clone(WithPrincipal(r.Context(), principal))
			authenticated.Header.Del("Authorization")
			next.ServeHTTP(w, authenticated)
		})
	}
}

// bearerKey returns the API key in the Authorization header, or the reason
// there is none.
func bearerKey(h http.Header) (key, reason string) {
	values := h.Values("Authorization")
	switch {
	case len(values) == 0:
		return "", "missing_authorization"
	case len(values) > 1:
		return "", "multiple_authorization"
	}
	scheme, key, _ := strings.Cut(values[0], " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", "not_bearer"
	}
	if !keyPattern.MatchString(key) {
		return "", "malformed_key"
	}
	return key, ""
}

// writeUnauthorized is the one 401 every refused request shares.
func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, unauthorizedBody)
}

func writeError(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
