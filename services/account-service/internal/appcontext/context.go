package appcontext

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/invitation"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	"github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

// Resolved holds the fully resolved application context for a user.
type Resolved struct {
	Tenant                 tenant.Model
	ActiveHousehold        *household.Model
	Preference             preference.Model
	Memberships            []membership.Model
	ResolvedRole           string
	CanCreateHousehold     bool
	PendingInvitationCount int64
}

// Resolve builds the current application context for the given user.
// tenantHint is what the caller asked for and is unverified: it is used only if
// the user belongs to it, otherwise the first membership's tenant is used.
// userEmail is used to query pending invitation count (may be empty if unavailable).
func Resolve(l logrus.FieldLogger, ctx context.Context, db *gorm.DB, tenantHint, userID uuid.UUID, userEmail string) (*Resolved, error) {
	held, err := access.NewChecker(db).Memberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(held) == 0 {
		return nil, fmt.Errorf("no memberships found for user %s", userID)
	}
	tenantID := held[0].TenantID
	if slices.ContainsFunc(held, func(m access.Membership) bool { return m.TenantID == tenantHint }) {
		tenantID = tenantHint
	}
	inTenant := slices.DeleteFunc(slices.Clone(held), func(m access.Membership) bool { return m.TenantID != tenantID })

	// The response lists the user's memberships in every tenant.
	memberships, err := membership.NewProcessor(l, database.WithoutTenantFilter(ctx), db).ByUserProvider(userID)()
	if err != nil {
		return nil, err
	}

	// The tenant is verified from here on.
	ctx = tenantctx.WithContext(ctx, tenantctx.New(tenantID, uuid.Nil, userID))

	// Get tenant
	tenantProc := tenant.NewProcessor(l, ctx, db)
	t, err := tenantProc.ByIDProvider(tenantID)()
	if err != nil {
		return nil, err
	}

	// Get or create preference
	prefProc := preference.NewProcessor(l, ctx, db)
	pref, err := prefProc.FindOrCreate(tenantID, userID)
	if err != nil {
		return nil, err
	}

	resolved := &Resolved{
		Tenant:      t,
		Preference:  pref,
		Memberships: memberships,
	}

	// The saved household stands only while the user is still a member of it.
	activeID := inTenant[0].HouseholdID
	saved := pref.ActiveHouseholdID()
	keepSaved := saved != nil && slices.ContainsFunc(inTenant, func(m access.Membership) bool { return m.HouseholdID == *saved })
	if keepSaved {
		activeID = *saved
	}
	hh, err := household.NewProcessor(l, ctx, db).ByIDProvider(activeID)()
	if err != nil {
		return nil, err
	}
	resolved.ActiveHousehold = &hh
	if !keepSaved {
		if _, err := prefProc.SetActiveHousehold(pref.Id(), hh.Id()); err != nil {
			return nil, err
		}
	}

	// Resolve role based on active household membership
	resolved.ResolvedRole = resolveRole(memberships, resolved.ActiveHousehold)
	resolved.CanCreateHousehold = resolved.ResolvedRole == "owner"

	// Count pending invitations for this user's email (bypasses tenant filter)
	if userEmail != "" {
		invProc := invitation.NewProcessor(l, ctx, db)
		count, err := invProc.CountByEmailPending(userEmail)
		if err != nil {
			l.WithError(err).Warn("Failed to count pending invitations")
		} else {
			resolved.PendingInvitationCount = count
		}
	}

	return resolved, nil
}

func resolveRole(memberships []membership.Model, activeHousehold *household.Model) string {
	if activeHousehold == nil {
		return ""
	}
	for _, m := range memberships {
		if m.HouseholdID() == activeHousehold.Id() {
			return m.Role()
		}
	}
	return ""
}
