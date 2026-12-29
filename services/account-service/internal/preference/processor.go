package preference

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/shared/go/model"
)

// ErrHouseholdForbidden means the user does not belong to the requested
// household in the active tenant.
var ErrHouseholdForbidden = errors.New("preference: household not accessible")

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

func (p *Processor) ByUserProvider(userID uuid.UUID) model.Provider[Model] {
	return model.Map(Make)(getByUser(userID)(p.db.WithContext(p.ctx)))
}

func (p *Processor) FindOrCreate(tenantID, userID uuid.UUID) (Model, error) {
	m, err := model.Map(Make)(getByTenantAndUser(tenantID, userID)(p.db.WithContext(p.ctx)))()
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return Model{}, err
	}

	e, err := create(p.db.WithContext(p.ctx), tenantID, userID)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

// Update applies a user's change to their own preference; nil fields are left
// alone. It returns gorm.ErrRecordNotFound when the row is not the user's,
// ErrThemeRequired when the theme is empty, and ErrHouseholdForbidden when the
// household is not the user's. A refused update writes nothing.
func (p *Processor) Update(tenantID, userID, id uuid.UUID, theme *string, householdID *uuid.UUID) (Model, error) {
	db := p.db.WithContext(p.ctx)
	if _, err := getOwn(id, tenantID, userID)(db)(); err != nil {
		return Model{}, err
	}

	// An empty theme cannot be made into a Model, so a stored one breaks every
	// later read.
	if theme != nil && *theme == "" {
		return Model{}, ErrThemeRequired
	}

	if householdID != nil {
		// Check treats a nil household as a tenant-only question, so refuse it here.
		if *householdID == uuid.Nil {
			return Model{}, ErrHouseholdForbidden
		}
		a, err := access.NewChecker(p.db).Check(p.ctx, userID, tenantID, *householdID)
		if err != nil {
			return Model{}, err
		}
		if !a.Allowed {
			return Model{}, ErrHouseholdForbidden
		}
	}

	if err := updateOwn(db, id, userID, theme, householdID); err != nil {
		return Model{}, err
	}
	return model.Map(Make)(getOwn(id, tenantID, userID)(db))()
}

func (p *Processor) UpdateTheme(id uuid.UUID, theme string) (Model, error) {
	e, err := updateTheme(p.db.WithContext(p.ctx), id, theme)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) SetActiveHousehold(id uuid.UUID, householdID uuid.UUID) (Model, error) {
	e, err := setActiveHousehold(p.db.WithContext(p.ctx), id, householdID)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) ClearActiveHousehold(id uuid.UUID) (Model, error) {
	e, err := clearActiveHousehold(p.db.WithContext(p.ctx), id)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}
