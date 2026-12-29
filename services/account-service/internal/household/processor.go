package household

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	"github.com/jtumidanski/home-hub/services/account-service/internal/tenant"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/model"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

// ErrNotAuthorized is returned when the user may not create a household in the
// tenant.
var ErrNotAuthorized = errors.New("user may not create a household in this tenant")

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

func (p *Processor) AllProvider() model.Provider[[]Model] {
	return model.SliceMap(Make)(getAll()(p.db.WithContext(p.ctx)))
}

// ByUserProvider lists the households userID is a member of, within the active
// tenant.
func (p *Processor) ByUserProvider(userID uuid.UUID) model.Provider[[]Model] {
	return model.SliceMap(Make)(getByUser(userID)(p.db.WithContext(p.ctx)))
}

// AuthorizeMember returns userID's membership of the household in the active
// tenant. Anyone else gets gorm.ErrRecordNotFound, as for an unknown household.
func (p *Processor) AuthorizeMember(userID, householdID uuid.UUID) (sharedauth.Access, error) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return sharedauth.Access{}, gorm.ErrRecordNotFound
	}
	a, err := membership.NewProcessor(p.l, p.ctx, p.db).AccessTo(userID, t.Id(), householdID)
	if err != nil {
		return sharedauth.Access{}, err
	}
	if !a.Allowed {
		return sharedauth.Access{}, gorm.ErrRecordNotFound
	}
	return a, nil
}

// ByIDAuthorized returns a household to one of its members.
func (p *Processor) ByIDAuthorized(userID, id uuid.UUID) (Model, error) {
	if _, err := p.AuthorizeMember(userID, id); err != nil {
		return Model{}, err
	}
	return p.ByIDProvider(id)()
}

// MembersByHouseholdAuthorized lists a household's members to one of them.
func (p *Processor) MembersByHouseholdAuthorized(userID, householdID uuid.UUID) ([]MemberView, error) {
	if _, err := p.AuthorizeMember(userID, householdID); err != nil {
		return nil, err
	}
	return p.MembersByHousehold(householdID)
}

// UpdateAuthorized updates a household for one of its owners or admins.
func (p *Processor) UpdateAuthorized(userID, id uuid.UUID, name, timezone, units string, latitude, longitude *float64, locationName *string) (Model, error) {
	a, err := p.AuthorizeMember(userID, id)
	if err != nil {
		return Model{}, err
	}
	if !access.IsPrivileged(a.Role) {
		return Model{}, membership.ErrNotAuthorized
	}
	return p.Update(id, name, timezone, units, latitude, longitude, locationName)
}

func (p *Processor) Create(tenantID uuid.UUID, name, timezone, units string) (Model, error) {
	e, err := create(p.db.WithContext(p.ctx), tenantID, name, timezone, units)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

// CreateAuthorized creates a household owned by userID. The user must own a
// household in the tenant, or be the creator of a tenant that has none yet. The
// tenant row is locked so that concurrent calls decide one after another, and
// the household and its owner membership are written together.
func (p *Processor) CreateAuthorized(tenantID, userID uuid.UUID, name, timezone, units string) (Model, error) {
	if tenantID == uuid.Nil {
		return Model{}, ErrNotAuthorized
	}
	ctx := tenantctx.WithContext(p.ctx, tenantctx.New(tenantID, uuid.Nil, userID))

	var created Model
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ten, err := tenant.NewProcessor(p.l, ctx, tx).LockByID(tenantID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotAuthorized
		}
		if err != nil {
			return err
		}

		txProc := NewProcessor(p.l, ctx, tx)
		if err := txProc.authorizeCreate(ten, userID); err != nil {
			return err
		}
		if created, err = txProc.Create(tenantID, name, timezone, units); err != nil {
			return err
		}
		_, err = membership.NewProcessor(p.l, ctx, tx).Create(tenantID, created.Id(), userID, access.RoleOwner)
		return err
	})
	if err != nil {
		return Model{}, err
	}
	return created, nil
}

func (p *Processor) authorizeCreate(ten tenant.Model, userID uuid.UUID) error {
	memberships, err := access.NewChecker(p.db).Memberships(p.ctx, userID)
	if err != nil {
		return err
	}
	for _, m := range memberships {
		if m.TenantID == ten.Id() && m.Role == access.RoleOwner {
			return nil
		}
	}
	if !ten.CreatedByUser(userID) {
		return ErrNotAuthorized
	}
	households, err := p.AllProvider()()
	if err != nil {
		return err
	}
	if len(households) > 0 {
		return ErrNotAuthorized
	}
	return nil
}

func (p *Processor) MembersByHousehold(householdID uuid.UUID) ([]MemberView, error) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return getMembersByHousehold(p.db.WithContext(p.ctx), t.Id(), householdID)
}

func (p *Processor) Update(id uuid.UUID, name, timezone, units string, latitude, longitude *float64, locationName *string) (Model, error) {
	e, err := update(p.db.WithContext(p.ctx), id, name, timezone, units, latitude, longitude, locationName)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}
