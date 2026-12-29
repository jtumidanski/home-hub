package tenant

import (
	"context"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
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

// ByIDForUser returns the tenant only to a member or its creator. Anyone else
// gets gorm.ErrRecordNotFound, as for an unknown ID.
func (p *Processor) ByIDForUser(id, userID uuid.UUID) (Model, error) {
	m, err := p.ByIDProvider(id)()
	if err != nil {
		return Model{}, err
	}
	if m.CreatedByUser(userID) {
		return m, nil
	}
	allowed, err := access.NewChecker(p.db).Check(p.ctx, userID, id, uuid.Nil)
	if err != nil {
		return Model{}, err
	}
	if !allowed.Allowed {
		return Model{}, gorm.ErrRecordNotFound
	}
	return m, nil
}

// LockByID reads the tenant and holds its row lock until the surrounding
// transaction ends.
func (p *Processor) LockByID(id uuid.UUID) (Model, error) {
	var e Entity
	if err := lockByID(p.db.WithContext(p.ctx), id).First(&e).Error; err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) Create(name string, createdBy uuid.UUID) (Model, error) {
	e, err := create(p.db.WithContext(p.ctx), name, createdBy)
	if err != nil {
		return Model{}, err
	}
	return Make(e)
}
