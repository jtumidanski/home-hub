package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/golang-jwt/jwt/v5"
)

const (
	codeContextForbidden      = "context_forbidden"
	codeMembershipUnavailable = "membership_unavailable"
)

type errorDocument struct {
	Errors []errorObject `json:"errors"`
}

type errorObject struct {
	Status string `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
}

// writeError writes a JSON:API error document. The body depends only on the
// status and code, so unknown and forbidden IDs are indistinguishable.
func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	// The status line is already written; a failed body write is unrecoverable.
	_ = json.NewEncoder(w).Encode(errorDocument{Errors: []errorObject{{
		Status: strconv.Itoa(status),
		Code:   code,
		Title:  http.StatusText(status),
	}}})
}

func writeUnauthorized(w http.ResponseWriter) {
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// keyResolutionError marks a failure to obtain the signing key. Its cause comes
// from the JWKS fetch, never from the token, so it is safe to log.
type keyResolutionError struct{ err error }

func (e *keyResolutionError) Error() string { return e.err.Error() }
func (e *keyResolutionError) Unwrap() error { return e.err }

// invalidTokenReason describes a validation failure without quoting the error:
// the jwt library's error text can contain fragments of the token.
func invalidTokenReason(err error) string {
	var keyErr *keyResolutionError
	switch {
	case errors.As(err, &keyErr):
		return "signing key unavailable: " + keyErr.Error()
	case errors.Is(err, jwt.ErrTokenExpired):
		return "token expired"
	case errors.Is(err, jwt.ErrTokenNotValidYet):
		return "token not valid yet"
	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		return "signature invalid"
	case errors.Is(err, jwt.ErrTokenMalformed):
		return "token malformed"
	default:
		return "token unverifiable"
	}
}
