package item

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	database "github.com/jtumidanski/home-hub/shared/go/database"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)

	err = db.AutoMigrate(&Entity{})
	require.NoError(t, err)
	return db
}

func newTestProcessor(t *testing.T, db *gorm.DB) *Processor {
	t.Helper()
	l, _ := test.NewNullLogger()
	return NewProcessor(l, context.Background(), db)
}

func TestProcessor_Add(t *testing.T) {
	tests := []struct {
		name     string
		input    AddInput
		wantErr  error
		validate func(t *testing.T, m Model)
	}{
		{
			name:  "creates item with auto position",
			input: AddInput{ListID: uuid.New(), Name: "Milk"},
			validate: func(t *testing.T, m Model) {
				assert.Equal(t, "Milk", m.Name())
				assert.Equal(t, 1, m.Position())
				assert.False(t, m.Checked())
				assert.NotEqual(t, uuid.Nil, m.Id())
			},
		},
		{
			name: "creates item with explicit position",
			input: func() AddInput {
				pos := 5
				return AddInput{ListID: uuid.New(), Name: "Bread", Position: &pos}
			}(),
			validate: func(t *testing.T, m Model) {
				assert.Equal(t, "Bread", m.Name())
				assert.Equal(t, 5, m.Position())
			},
		},
		{
			name: "creates item with optional fields",
			input: func() AddInput {
				qty := "2 lb"
				catID := uuid.New()
				catName := "Produce"
				sortOrder := 1
				return AddInput{
					ListID: uuid.New(), Name: "Chicken",
					Quantity: &qty, CategoryID: &catID,
					CategoryName: &catName, CategorySortOrder: &sortOrder,
				}
			}(),
			validate: func(t *testing.T, m Model) {
				assert.Equal(t, "Chicken", m.Name())
				assert.NotNil(t, m.Quantity())
				assert.NotNil(t, m.CategoryID())
				assert.NotNil(t, m.CategoryName())
				assert.NotNil(t, m.CategorySortOrder())
			},
		},
		{
			name:    "rejects empty name",
			input:   AddInput{ListID: uuid.New(), Name: ""},
			wantErr: ErrNameRequired,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			p := newTestProcessor(t, db)

			m, err := p.Add(tc.input)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			tc.validate(t, m)
		})
	}
}

func TestProcessor_Add_AutoIncrementsPosition(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)
	listID := uuid.New()

	m1, err := p.Add(AddInput{ListID: listID, Name: "First"})
	require.NoError(t, err)
	assert.Equal(t, 1, m1.Position())

	m2, err := p.Add(AddInput{ListID: listID, Name: "Second"})
	require.NoError(t, err)
	assert.Equal(t, 2, m2.Position())
}

func TestProcessor_GetByListID(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)
	listID := uuid.New()

	tests := []struct {
		name      string
		setup     func()
		wantCount int
	}{
		{
			name:      "returns empty for no items",
			setup:     func() {},
			wantCount: 0,
		},
		{
			name: "returns items for list",
			setup: func() {
				_, _ = p.Add(AddInput{ListID: listID, Name: "Item A"})
				_, _ = p.Add(AddInput{ListID: listID, Name: "Item B"})
			},
			wantCount: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			models, err := p.GetByListID(listID)
			require.NoError(t, err)
			assert.Len(t, models, tc.wantCount)
		})
	}
}

func TestProcessor_Update(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	listID := uuid.New()
	created, err := p.Add(AddInput{ListID: listID, Name: "Original"})
	require.NoError(t, err)

	newName := "Updated"
	tests := []struct {
		name     string
		id       uuid.UUID
		input    UpdateInput
		wantErr  error
		validate func(t *testing.T, m Model)
	}{
		{
			name:  "updates name",
			id:    created.Id(),
			input: UpdateInput{Name: &newName},
			validate: func(t *testing.T, m Model) {
				assert.Equal(t, "Updated", m.Name())
			},
		},
		{
			name:    "not found",
			id:      uuid.New(),
			input:   UpdateInput{Name: &newName},
			wantErr: ErrNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.Update(listID, tc.id, tc.input)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			tc.validate(t, m)
		})
	}
}

func TestProcessor_Delete(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	listID := uuid.New()
	created, err := p.Add(AddInput{ListID: listID, Name: "To Delete"})
	require.NoError(t, err)

	tests := []struct {
		name    string
		id      uuid.UUID
		wantErr error
	}{
		{name: "deletes existing item", id: created.Id()},
		{name: "not found", id: uuid.New(), wantErr: ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.Delete(listID, tc.id)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestProcessor_Check(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	listID := uuid.New()
	created, err := p.Add(AddInput{ListID: listID, Name: "Checkable"})
	require.NoError(t, err)
	assert.False(t, created.Checked())

	tests := []struct {
		name    string
		checked bool
		want    bool
	}{
		{name: "check item", checked: true, want: true},
		{name: "uncheck item", checked: false, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.Check(listID, created.Id(), tc.checked)
			require.NoError(t, err)
			assert.Equal(t, tc.want, m.Checked())
		})
	}
}

func TestProcessor_UncheckAll(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)
	listID := uuid.New()

	m1, _ := p.Add(AddInput{ListID: listID, Name: "Item 1"})
	m2, _ := p.Add(AddInput{ListID: listID, Name: "Item 2"})
	_, _ = p.Check(listID, m1.Id(), true)
	_, _ = p.Check(listID, m2.Id(), true)

	err := p.UncheckAll(listID)
	require.NoError(t, err)

	items, err := p.GetByListID(listID)
	require.NoError(t, err)
	for _, item := range items {
		assert.False(t, item.Checked(), "expected all items unchecked")
	}
}

func addSubTestItem(t *testing.T, p *Processor, listID uuid.UUID, name, qty string, catName *string, catID *uuid.UUID, sort *int) Model {
	t.Helper()
	m, err := p.Add(AddInput{ListID: listID, Name: name, Quantity: &qty, CategoryID: catID, CategoryName: catName, CategorySortOrder: sort})
	require.NoError(t, err)
	return m
}

func reloadItem(t *testing.T, p *Processor, listID, id uuid.UUID) Model {
	t.Helper()
	ms, err := p.GetByListID(listID)
	require.NoError(t, err)
	for _, m := range ms {
		if m.Id() == id {
			return m
		}
	}
	t.Fatal("item not found on reload")
	return Model{}
}

func TestProcessor_Substitute_Persists(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", nil, nil, nil)

	_, err := p.Substitute(listID, orig.Id(), SubstituteInput{Name: "shallots"})
	require.NoError(t, err)

	got := reloadItem(t, p, listID, orig.Id())
	assert.Equal(t, "shallots", got.Name())
	require.NotNil(t, got.OriginalName())
	assert.Equal(t, "red onion", *got.OriginalName())
	assert.True(t, got.UpdatedAt().After(orig.UpdatedAt()))
}

func TestProcessor_Substitute_ForeignList(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listA, listB := uuid.New(), uuid.New()
	orig := addSubTestItem(t, p, listA, "red onion", "1 cup", nil, nil, nil)

	_, err := p.Substitute(listB, orig.Id(), SubstituteInput{Name: "shallots"})
	assert.ErrorIs(t, err, ErrNotFound)

	got := reloadItem(t, p, listA, orig.Id())
	assert.Equal(t, "red onion", got.Name())
	assert.False(t, got.IsSubstituted())
}

func TestProcessor_Substitute_UnknownItem(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	_, err := p.Substitute(uuid.New(), uuid.New(), SubstituteInput{Name: "x"})
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestProcessor_Substitute_ValidationError(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", nil, nil, nil)

	_, err := p.Substitute(listID, orig.Id(), SubstituteInput{Name: "RED ONION"})
	assert.ErrorIs(t, err, ErrSubstituteSameAsOriginal)

	got := reloadItem(t, p, listID, orig.Id())
	assert.Equal(t, "red onion", got.Name())
	assert.False(t, got.IsSubstituted())
}

func TestProcessor_RemoveSubstitution_Persists(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	catID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", ptr("Produce"), &catID, ptr(1))

	_, err := p.Substitute(listID, orig.Id(), SubstituteInput{Name: "shallots"})
	require.NoError(t, err)
	_, err = p.RemoveSubstitution(listID, orig.Id())
	require.NoError(t, err)

	got := reloadItem(t, p, listID, orig.Id())
	assert.Equal(t, "red onion", got.Name())
	assert.Equal(t, "1 cup", *got.Quantity())
	assert.Equal(t, "Produce", *got.CategoryName())
	assert.Nil(t, got.OriginalName())
	assert.Nil(t, got.OriginalQuantity())
	assert.Nil(t, got.OriginalCategoryID())
	assert.Nil(t, got.OriginalCategoryName())
	assert.Nil(t, got.OriginalCategorySortOrder())
}

func TestProcessor_RemoveSubstitution_NotSubstituted(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", nil, nil, nil)
	_, err := p.RemoveSubstitution(listID, orig.Id())
	assert.ErrorIs(t, err, ErrNotSubstituted)
}

func TestProcessor_RemoveSubstitution_ForeignList(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listA := uuid.New()
	orig := addSubTestItem(t, p, listA, "red onion", "1 cup", nil, nil, nil)
	_, err := p.Substitute(listA, orig.Id(), SubstituteInput{Name: "shallots"})
	require.NoError(t, err)

	_, err = p.RemoveSubstitution(uuid.New(), orig.Id())
	assert.ErrorIs(t, err, ErrNotFound)
	assert.True(t, reloadItem(t, p, listA, orig.Id()).IsSubstituted())
}

func TestProcessor_Update_PreservesOriginals(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	catID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", ptr("Produce"), &catID, ptr(1))
	_, err := p.Substitute(listID, orig.Id(), SubstituteInput{Name: "shallots"})
	require.NoError(t, err)

	_, err = p.Update(listID, orig.Id(), UpdateInput{Name: ptr("leeks"), Quantity: ptr("2 cups"), ClearCategory: true})
	require.NoError(t, err)

	got := reloadItem(t, p, listID, orig.Id())
	assert.True(t, got.IsSubstituted())
	assert.Equal(t, "red onion", *got.OriginalName())
	assert.Equal(t, "1 cup", *got.OriginalQuantity())
	require.NotNil(t, got.OriginalCategoryID())
	assert.Equal(t, catID, *got.OriginalCategoryID())
	assert.Equal(t, "Produce", *got.OriginalCategoryName())
}

func TestProcessor_RemoveSubstitution_AfterPatch(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listID := uuid.New()
	catID := uuid.New()
	orig := addSubTestItem(t, p, listID, "red onion", "1 cup", ptr("Produce"), &catID, ptr(1))
	_, err := p.Substitute(listID, orig.Id(), SubstituteInput{Name: "shallots"})
	require.NoError(t, err)
	_, err = p.Update(listID, orig.Id(), UpdateInput{Name: ptr("leeks"), Quantity: ptr("2 cups"), ClearCategory: true})
	require.NoError(t, err)

	_, err = p.RemoveSubstitution(listID, orig.Id())
	require.NoError(t, err)

	got := reloadItem(t, p, listID, orig.Id())
	assert.Equal(t, "red onion", got.Name())
	assert.Equal(t, "1 cup", *got.Quantity())
	require.NotNil(t, got.CategoryName())
	assert.Equal(t, "Produce", *got.CategoryName())
	assert.False(t, got.IsSubstituted())
}

func TestProcessor_ForeignList(t *testing.T) {
	p := newTestProcessor(t, setupTestDB(t))
	listA, listB := uuid.New(), uuid.New()
	orig := addSubTestItem(t, p, listA, "red onion", "1 cup", nil, nil, nil)

	name := "Hijacked"
	_, err := p.Update(listB, orig.Id(), UpdateInput{Name: &name})
	assert.ErrorIs(t, err, ErrNotFound, "Update")
	_, err = p.Check(listB, orig.Id(), true)
	assert.ErrorIs(t, err, ErrNotFound, "Check")
	assert.ErrorIs(t, p.Delete(listB, orig.Id()), ErrNotFound, "Delete")

	got := reloadItem(t, p, listA, orig.Id())
	assert.Equal(t, "red onion", got.Name())
	assert.False(t, got.Checked())
}

func TestProcessor_DatabaseErrorIsNotNotFound(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	listID, id := uuid.New(), uuid.New()
	ops := map[string]func() error{
		"Update":     func() error { _, err := p.Update(listID, id, UpdateInput{}); return err },
		"Check":      func() error { _, err := p.Check(listID, id, true); return err },
		"Delete":     func() error { return p.Delete(listID, id) },
		"Substitute": func() error { _, err := p.Substitute(listID, id, SubstituteInput{Name: "x"}); return err },
	}
	for name, op := range ops {
		err := op()
		require.Error(t, err, name)
		assert.NotErrorIs(t, err, ErrNotFound, name)
	}
}
