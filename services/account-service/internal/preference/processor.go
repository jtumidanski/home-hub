package preference

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/model"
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
