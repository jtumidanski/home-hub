package auth

import (
	"context"

	"github.com/google/uuid"
)

// Access is a MembershipChecker's answer for one request.
type Access struct {
	Allowed     bool
	TenantID    uuid.UUID
	HouseholdID uuid.UUID
	Role        string
}

// MembershipChecker decides whether a user may act in a tenant and household.
type MembershipChecker interface {
	// Check is called with either tenantID or householdID possibly uuid.Nil,
	// but not both.
	Check(ctx context.Context, userID, tenantID, householdID uuid.UUID) (Access, error)
}
