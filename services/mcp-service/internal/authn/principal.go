// Package authn turns the API key on a request into the principal it acts for.
package authn

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Access levels an API key can carry.
const (
	accessRead      = "read"
	accessReadWrite = "read_write"
)

// Principal is who a request acts for. Token is the short-lived agent JWT that
// downstream calls present; it is never printed or serialized.
type Principal struct {
	Token        string `json:"-"`
	KeyID        uuid.UUID
	UserID       uuid.UUID
	TenantID     uuid.UUID
	HouseholdID  uuid.UUID
	AccessLevel  string
	KeyExpiresAt *time.Time
}

// CanWrite reports whether the key may change data.
func (p Principal) CanWrite() bool { return p.AccessLevel == accessReadWrite }

// String omits Token.
func (p Principal) String() string {
	return fmt.Sprintf("Principal{KeyID:%s UserID:%s TenantID:%s HouseholdID:%s AccessLevel:%s}",
		p.KeyID, p.UserID, p.TenantID, p.HouseholdID, p.AccessLevel)
}

// GoString keeps %#v from printing Token.
func (p Principal) GoString() string { return p.String() }

type principalKey struct{}

// WithPrincipal returns a context carrying p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// FromContext returns the principal WithPrincipal stored.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
