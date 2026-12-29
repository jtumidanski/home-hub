package item

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

var ErrNotFound = errors.New("shopping item not found")

type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	db  *gorm.DB
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, db *gorm.DB) *Processor {
	return &Processor{l: l, ctx: ctx, db: db}
}

// findItem loads an item of the given list. Items carry no tenant or household,
// so the caller's check on the list is the only boundary and the item must be
// looked up through it.
func (p *Processor) findItem(listID, id uuid.UUID) (Entity, error) {
	e, err := GetByIDInList(listID, id)(p.db.WithContext(p.ctx))()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Entity{}, ErrNotFound
	}
	return e, err
}

func (p *Processor) GetByListID(listID uuid.UUID) ([]Model, error) {
	entities, err := GetByListID(listID)(p.db.WithContext(p.ctx))()
	if err != nil {
		return nil, err
	}
	models := make([]Model, len(entities))
	for i, e := range entities {
		m, err := Make(e)
		if err != nil {
			return nil, err
		}
		models[i] = m
	}
	return models, nil
}

type AddInput struct {
	ListID            uuid.UUID
	Name              string
	Quantity          *string
	CategoryID        *uuid.UUID
	CategoryName      *string
	CategorySortOrder *int
	Position          *int
}

func (p *Processor) Add(input AddInput) (Model, error) {
	name := strings.TrimSpace(input.Name)
	if _, err := NewBuilder().SetName(name).Build(); err != nil {
		return Model{}, err
	}

	pos := 0
	if input.Position != nil {
		pos = *input.Position
	} else {
		maxPos, err := getMaxPosition(p.db.WithContext(p.ctx), input.ListID)
		if err == nil {
			pos = maxPos + 1
		}
	}

	e := Entity{
		ListId:            input.ListID,
		Name:              name,
		Quantity:          input.Quantity,
		CategoryId:        input.CategoryID,
		CategoryName:      input.CategoryName,
		CategorySortOrder: input.CategorySortOrder,
		Checked:           false,
		Position:          pos,
	}
	if err := createItem(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, err
	}
	return Make(e)
}

type UpdateInput struct {
	Name              *string
	Quantity          *string
	CategoryID        *uuid.UUID
	CategoryName      *string
	CategorySortOrder *int
	Position          *int
	ClearCategory     bool
}

func (p *Processor) Update(listID, id uuid.UUID, input UpdateInput) (Model, error) {
	e, err := p.findItem(listID, id)
	if err != nil {
		return Model{}, err
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return Model{}, ErrNameRequired
		}
		if len(name) > 255 {
			return Model{}, ErrNameTooLong
		}
		e.Name = name
	}
	if input.Quantity != nil {
		e.Quantity = input.Quantity
	}
	if input.ClearCategory {
		e.CategoryId = nil
		e.CategoryName = nil
		e.CategorySortOrder = nil
	} else if input.CategoryID != nil {
		e.CategoryId = input.CategoryID
		e.CategoryName = input.CategoryName
		e.CategorySortOrder = input.CategorySortOrder
	}
	if input.Position != nil {
		e.Position = *input.Position
	}

	if err := updateItem(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) Delete(listID, id uuid.UUID) error {
	if _, err := p.findItem(listID, id); err != nil {
		return err
	}
	return deleteItem(p.db.WithContext(p.ctx), listID, id)
}

func (p *Processor) Check(listID, id uuid.UUID, checked bool) (Model, error) {
	e, err := p.findItem(listID, id)
	if err != nil {
		return Model{}, err
	}
	e.Checked = checked
	if err := updateItem(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, err
	}
	return Make(e)
}

func (p *Processor) UncheckAll(listID uuid.UUID) error {
	return uncheckAll(p.db.WithContext(p.ctx), listID)
}

type SubstituteInput struct {
	Name     string
	Category *CategoryRef // nil keeps the current category
}

func (p *Processor) Substitute(listID, id uuid.UUID, input SubstituteInput) (Model, error) {
	return p.transform(listID, id, func(m Model) (Model, error) {
		return m.Substitute(input.Name, input.Category)
	})
}

func (p *Processor) RemoveSubstitution(listID, id uuid.UUID) (Model, error) {
	return p.transform(listID, id, func(m Model) (Model, error) {
		return m.RemoveSubstitution()
	})
}

func (p *Processor) transform(listID, id uuid.UUID, fn func(Model) (Model, error)) (Model, error) {
	e, err := p.findItem(listID, id)
	if err != nil {
		return Model{}, err
	}
	m, err := Make(e)
	if err != nil {
		return Model{}, err
	}
	next, err := fn(m)
	if err != nil {
		return Model{}, err
	}
	ne := next.ToEntity()
	if err := updateItem(p.db.WithContext(p.ctx), &ne); err != nil {
		return Model{}, err
	}
	return Make(ne)
}
