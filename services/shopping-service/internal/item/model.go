package item

import (
	"time"

	"github.com/google/uuid"
)

type Model struct {
	id                uuid.UUID
	listID            uuid.UUID
	name              string
	quantity          *string
	categoryID        *uuid.UUID
	categoryName      *string
	categorySortOrder *int
	checked           bool
	position          int
	createdAt         time.Time
	updatedAt         time.Time

	originalName              *string
	originalQuantity          *string
	originalCategoryID        *uuid.UUID
	originalCategoryName      *string
	originalCategorySortOrder *int
}

func (m Model) Id() uuid.UUID           { return m.id }
func (m Model) ListID() uuid.UUID       { return m.listID }
func (m Model) Name() string            { return m.name }
func (m Model) Quantity() *string       { return m.quantity }
func (m Model) CategoryID() *uuid.UUID  { return m.categoryID }
func (m Model) CategoryName() *string   { return m.categoryName }
func (m Model) CategorySortOrder() *int { return m.categorySortOrder }
func (m Model) Checked() bool           { return m.checked }
func (m Model) Position() int           { return m.position }
func (m Model) CreatedAt() time.Time    { return m.createdAt }
func (m Model) UpdatedAt() time.Time    { return m.updatedAt }

func (m Model) OriginalName() *string           { return m.originalName }
func (m Model) OriginalQuantity() *string       { return m.originalQuantity }
func (m Model) OriginalCategoryID() *uuid.UUID  { return m.originalCategoryID }
func (m Model) OriginalCategoryName() *string   { return m.originalCategoryName }
func (m Model) OriginalCategorySortOrder() *int { return m.originalCategorySortOrder }
func (m Model) IsSubstituted() bool             { return m.originalName != nil }
