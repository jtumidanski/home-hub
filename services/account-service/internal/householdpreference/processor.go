package householdpreference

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
	return model.Map(Make)(getByIDProvider(id)(p.db.WithContext(p.ctx)))
}

func (p *Processor) ByTenantUserHouseholdProvider(tenantID, userID, householdID uuid.UUID) model.Provider[Model] {
	return model.Map(Make)(byTenantUserHouseholdProvider(tenantID, userID, householdID)(p.db.WithContext(p.ctx)))
}

// FindOrCreate returns the row for (tenant, user, household) or inserts a new
// one with DefaultDashboardID = nil if none exists.
func (p *Processor) FindOrCreate(tenantID, userID, householdID uuid.UUID) (Model, error) {
	m, err := p.ByTenantUserHouseholdProvider(tenantID, userID, householdID)()
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return Model{}, err
	}
	e, err := insert(p.db.WithContext(p.ctx), tenantID, userID, householdID)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

// SetDefaultDashboard writes the default dashboard pointer on the user's row; a
// nil argument clears the field (writes NULL). It returns gorm.ErrRecordNotFound
// when the row is not the user's.
func (p *Processor) SetDefaultDashboard(id, userID uuid.UUID, defaultDashboardID *uuid.UUID) (Model, error) {
	e, err := updateFields(p.db.WithContext(p.ctx), id, userID, defaultDashboardID)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}

// MarkKioskSeeded sets kiosk_dashboard_seeded = TRUE on the user's row.
// Idempotent; the flag is write-once-true. It returns gorm.ErrRecordNotFound
// when the row is not the user's.
func (p *Processor) MarkKioskSeeded(id, userID uuid.UUID) (Model, error) {
	e, err := markKioskSeeded(p.db.WithContext(p.ctx), id, userID)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}
