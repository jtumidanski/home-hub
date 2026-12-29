// Package access answers whether a user belongs to a tenant and household. It
// imports no other domain package, so any of them can depend on it.
package access

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
)

// RoleOwner is the role of a household's owner.
const RoleOwner = "owner"

const roleAdmin = "admin"

// IsPrivileged reports whether role may administer a household.
func IsPrivileged(role string) bool { return role == RoleOwner || role == roleAdmin }

// Membership is one household a user belongs to.
type Membership struct {
	TenantID    uuid.UUID
	HouseholdID uuid.UUID
	Role        string
}

// Checker is the database-backed auth.MembershipChecker. It caches nothing.
type Checker struct {
	db *gorm.DB
}

var _ sharedauth.MembershipChecker = (*Checker)(nil)

// NewChecker returns a Checker reading from db.
func NewChecker(db *gorm.DB) *Checker { return &Checker{db: db} }

// Check implements auth.MembershipChecker. A denial is a zero Access, not an
// error. A uuid.Nil tenantID or householdID is not matched against, and both
// being uuid.Nil is a denial. A tenant-only answer carries no household or role.
func (c *Checker) Check(ctx context.Context, userID, tenantID, householdID uuid.UUID) (sharedauth.Access, error) {
	if tenantID == uuid.Nil && householdID == uuid.Nil {
		return sharedauth.Access{}, nil
	}

	q := c.memberships(ctx, userID)
	if tenantID != uuid.Nil {
		q = q.Where("memberships.tenant_id = ?", tenantID)
	}
	if householdID != uuid.Nil {
		q = q.Where("memberships.household_id = ?", householdID)
	}
	var found []Membership
	if err := q.Limit(1).Find(&found).Error; err != nil {
		return sharedauth.Access{}, err
	}

	switch {
	case len(found) == 0:
		return sharedauth.Access{}, nil
	case householdID == uuid.Nil:
		return sharedauth.Access{Allowed: true, TenantID: found[0].TenantID}, nil
	default:
		return sharedauth.Access{
			Allowed:     true,
			TenantID:    found[0].TenantID,
			HouseholdID: found[0].HouseholdID,
			Role:        found[0].Role,
		}, nil
	}
}

// Memberships lists the user's memberships, oldest first.
func (c *Checker) Memberships(ctx context.Context, userID uuid.UUID) ([]Membership, error) {
	var found []Membership
	err := c.memberships(ctx, userID).
		Order("memberships.created_at, memberships.id").
		Find(&found).Error
	if err != nil {
		return nil, err
	}
	return found, nil
}

// memberships selects the user's memberships whose tenant agrees with their
// household's. The check is what establishes the tenant, so the ambient tenant
// filter is skipped.
func (c *Checker) memberships(ctx context.Context, userID uuid.UUID) *gorm.DB {
	return c.db.WithContext(database.WithoutTenantFilter(ctx)).
		Table("memberships").
		Select("memberships.tenant_id AS tenant_id, memberships.household_id AS household_id, memberships.role AS role").
		Joins("JOIN households ON households.id = memberships.household_id AND households.tenant_id = memberships.tenant_id").
		Where("memberships.user_id = ?", userID)
}
