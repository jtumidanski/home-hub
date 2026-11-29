package item

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrSubstituteSameAsOriginal = errors.New("substitute name must differ from the original name")
	ErrNotSubstituted           = errors.New("shopping item is not substituted")
)

// CategoryRef carries the category fields that replace an item's category on
// substitution.
type CategoryRef struct {
	ID        *uuid.UUID
	Name      *string
	SortOrder *int
}

// Substitute returns a new Model with the name replaced by name. A nil
// category keeps the current category. The first substitution snapshots the
// current name, quantity and category into the original_* fields; later
// substitutions leave them untouched.
func (m Model) Substitute(name string, category *CategoryRef) (Model, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Model{}, ErrNameRequired
	}
	if len(name) > 255 {
		return Model{}, ErrNameTooLong
	}

	ref := m.name
	if m.IsSubstituted() {
		ref = *m.originalName
	}
	if strings.EqualFold(name, strings.TrimSpace(ref)) {
		return Model{}, ErrSubstituteSameAsOriginal
	}

	b := CloneModel(m).SetName(name)
	if !m.IsSubstituted() {
		orig := m.name
		b.SetOriginalName(&orig).
			SetOriginalQuantity(m.quantity).
			SetOriginalCategoryID(m.categoryID).
			SetOriginalCategoryName(m.categoryName).
			SetOriginalCategorySortOrder(m.categorySortOrder)
	}
	if category != nil {
		b.SetCategoryID(category.ID).
			SetCategoryName(category.Name).
			SetCategorySortOrder(category.SortOrder)
	}
	return b.Build()
}

// RemoveSubstitution restores name, quantity and category from the original_*
// fields and clears them.
func (m Model) RemoveSubstitution() (Model, error) {
	if !m.IsSubstituted() {
		return Model{}, ErrNotSubstituted
	}
	return CloneModel(m).
		SetName(*m.originalName).
		SetQuantity(m.originalQuantity).
		SetCategoryID(m.originalCategoryID).
		SetCategoryName(m.originalCategoryName).
		SetCategorySortOrder(m.originalCategorySortOrder).
		SetOriginalName(nil).
		SetOriginalQuantity(nil).
		SetOriginalCategoryID(nil).
		SetOriginalCategoryName(nil).
		SetOriginalCategorySortOrder(nil).
		Build()
}
