package membership

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/services/account-service/internal/preference"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/model"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

var (
	ErrNotAuthorized     = errors.New("user does not have owner or admin role")
	ErrCannotModifySelf  = errors.New("user cannot modify their own role")
	ErrCannotModifyOwner = errors.New("admin cannot modify an owner's role")
	ErrCannotRemoveOwner = errors.New("admin cannot remove an owner")
	ErrLastOwner         = errors.New("cannot leave: you are the last owner of this household")

	ErrNotMember            = errors.New("user is not a member of this household")
	ErrOnlyOwnerGrantsOwner = errors.New("only an owner may grant the owner role")
	ErrInvalidRole          = errors.New("membership role must be owner, admin, editor, or viewer")
)

type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	db  *gorm.DB
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, db *gorm.DB) *Processor {
	return &Processor{l: l, ctx: ctx, db: db}
}

func (p *Processor) ByIDProvider(id uuid.UUID) model.Provider[Model] {
	return model.Map(Make)(getByID(id)(p.db.WithContext(p.ctx)))
}

func (p *Processor) ByUserProvider(userID uuid.UUID) model.Provider[[]Model] {
	return model.SliceMap(Make)(getByUser(userID)(p.db.WithContext(p.ctx)))
}

func (p *Processor) ByHouseholdAndUserProvider(householdID, userID uuid.UUID) model.Provider[Model] {
	return model.Map(Make)(getByHouseholdAndUser(householdID, userID)(p.db.WithContext(p.ctx)))
}

func (p *Processor) ByHouseholdProvider(householdID uuid.UUID) model.Provider[[]Model] {
	return model.SliceMap(Make)(getByHousehold(householdID)(p.db.WithContext(p.ctx)))
}

func (p *Processor) CountOwnersByHousehold(householdID uuid.UUID) (int64, error) {
	return countOwnersByHousehold(p.db.WithContext(p.ctx), householdID)
}

func (p *Processor) Create(tenantID, householdID, userID uuid.UUID, role string) (Model, error) {
	e, err := create(p.db.WithContext(p.ctx), tenantID, householdID, userID, role)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) UpdateRole(id uuid.UUID, role string) (Model, error) {
	e, err := updateRole(p.db.WithContext(p.ctx), id, role)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

// AccessTo reports the user's membership of the household in the tenant. A
// uuid.Nil tenantID matches any tenant. A uuid.Nil householdID is a denial:
// the checker would otherwise answer for the tenant alone.
func (p *Processor) AccessTo(userID, tenantID, householdID uuid.UUID) (sharedauth.Access, error) {
	if householdID == uuid.Nil {
		return sharedauth.Access{}, nil
	}
	return access.NewChecker(p.db).Check(p.ctx, userID, tenantID, householdID)
}

// ByHouseholdAuthorized lists a household's memberships for one of its members,
// within the active tenant.
func (p *Processor) ByHouseholdAuthorized(requesterID, householdID uuid.UUID) ([]Model, error) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return nil, ErrNotMember
	}
	requester, err := p.AccessTo(requesterID, t.Id(), householdID)
	if err != nil {
		return nil, err
	}
	if !requester.Allowed {
		return nil, ErrNotMember
	}
	return p.ByHouseholdProvider(householdID)()
}

// CreateAuthorized adds a member to a household:
// - Requester must be owner or admin in the household
// - Only an owner may grant owner
// The membership takes the household's tenant, which need not be the active one.
func (p *Processor) CreateAuthorized(requesterID, householdID, userID uuid.UUID, role string) (Model, error) {
	switch {
	case householdID == uuid.Nil:
		return Model{}, ErrHouseholdIDRequired
	case userID == uuid.Nil:
		return Model{}, ErrUserIDRequired
	case role == "":
		return Model{}, ErrRoleRequired
	}

	requester, err := p.AccessTo(requesterID, uuid.Nil, householdID)
	if err != nil {
		return Model{}, err
	}
	if !requester.Allowed || !access.IsPrivileged(requester.Role) {
		return Model{}, ErrNotAuthorized
	}
	if role == access.RoleOwner && requester.Role != access.RoleOwner {
		return Model{}, ErrOnlyOwnerGrantsOwner
	}
	if !validRoles[role] {
		return Model{}, ErrInvalidRole
	}

	ctx := tenantctx.WithContext(p.ctx, tenantctx.New(requester.TenantID, uuid.Nil, requesterID))
	return NewProcessor(p.l, ctx, p.db).Create(requester.TenantID, householdID, userID, role)
}

// UpdateRoleAuthorized updates a membership's role with authorization checks:
// - A requester outside the household gets gorm.ErrRecordNotFound
// - Requester must be owner or admin in the household
// - Admin cannot modify an owner's role
// - User cannot modify their own role
// - Only an owner may grant owner
func (p *Processor) UpdateRoleAuthorized(id uuid.UUID, role string, requesterID uuid.UUID) (Model, error) {
	target, err := p.ByIDProvider(id)()
	if err != nil {
		return Model{}, err
	}

	requester, err := p.AccessTo(requesterID, target.TenantID(), target.HouseholdID())
	if err != nil {
		return Model{}, err
	}
	if !requester.Allowed {
		return Model{}, gorm.ErrRecordNotFound
	}
	if !access.IsPrivileged(requester.Role) {
		return Model{}, ErrNotAuthorized
	}
	if target.UserID() == requesterID {
		return Model{}, ErrCannotModifySelf
	}
	if requester.Role != access.RoleOwner {
		if target.Role() == access.RoleOwner {
			return Model{}, ErrCannotModifyOwner
		}
		if role == access.RoleOwner {
			return Model{}, ErrOnlyOwnerGrantsOwner
		}
	}
	// UpdateRole saves before it validates.
	if role == "" {
		return Model{}, ErrRoleRequired
	}

	return p.UpdateRole(id, role)
}

// DeleteAuthorized deletes a membership with authorization checks:
// - Self-deletion (leave): allowed for any member, blocked if last owner
// - Admin/owner deletion: allowed, admin cannot remove owner
// - A requester outside the household gets gorm.ErrRecordNotFound
func (p *Processor) DeleteAuthorized(id uuid.UUID, requesterID uuid.UUID) error {
	target, err := p.ByIDProvider(id)()
	if err != nil {
		return err
	}

	isSelf := target.UserID() == requesterID

	if isSelf {
		// Last-owner guard
		if target.Role() == access.RoleOwner {
			count, err := p.CountOwnersByHousehold(target.HouseholdID())
			if err != nil {
				return err
			}
			if count <= 1 {
				return ErrLastOwner
			}
		}
	} else {
		// Not self — requires owner/admin
		requester, err := p.AccessTo(requesterID, target.TenantID(), target.HouseholdID())
		if err != nil {
			return err
		}
		if !requester.Allowed {
			return gorm.ErrRecordNotFound
		}
		if !access.IsPrivileged(requester.Role) {
			return ErrNotAuthorized
		}
		if requester.Role != access.RoleOwner && target.Role() == access.RoleOwner {
			return ErrCannotRemoveOwner
		}
	}

	return deleteByID(p.db.WithContext(p.ctx), id)
}

// DeleteAuthorizedWithCleanup performs authorized deletion and clears the user's active
// household preference if they are leaving their currently active household.
func (p *Processor) DeleteAuthorizedWithCleanup(id uuid.UUID, requesterID uuid.UUID) error {
	target, lookupErr := p.ByIDProvider(id)()

	if err := p.DeleteAuthorized(id, requesterID); err != nil {
		return err
	}

	if lookupErr == nil && target.UserID() == requesterID {
		prefProc := preference.NewProcessor(p.l, p.ctx, p.db)
		pref, err := prefProc.ByUserProvider(requesterID)()
		if err == nil && pref.ActiveHouseholdID() != nil && *pref.ActiveHouseholdID() == target.HouseholdID() {
			if _, err := prefProc.ClearActiveHousehold(pref.Id()); err != nil {
				p.l.WithError(err).Warn("Failed to clear active household after leave")
			}
		}
	}

	return nil
}

func (p *Processor) Delete(id uuid.UUID) error {
	return deleteByID(p.db.WithContext(p.ctx), id)
}
