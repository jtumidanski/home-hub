package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/sirupsen/logrus"
)

// RequireInternalToken guards service-to-service routes with a shared bearer
// token. An empty configured token rejects every request.
func RequireInternalToken(token string) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			got := sha256.Sum256([]byte(presented))
			if token == "" || !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				writeUnauthorized(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// MustHaveInternalToken stops the process when the internal token is unset.
func MustHaveInternalToken(l *logrus.Logger, token string) {
	if token == "" {
		l.Fatal("INTERNAL_SERVICE_TOKEN is required")
	}
}
