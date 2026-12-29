package list

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/shopping-service/internal/categoryclient"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/item"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/recipeclient"
	database "github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)

	err = db.AutoMigrate(&Entity{}, &item.Entity{})
	require.NoError(t, err)
	return db
}

// testHouseholdID is the household of testContext; lists a test expects to see
// must be created in it.
var testHouseholdID = uuid.New()

func testContext(tenantID uuid.UUID) context.Context {
	t := tenantctx.New(tenantID, testHouseholdID, uuid.New())
	return tenantctx.WithContext(context.Background(), t)
}

func newTestProcessor(t *testing.T, db *gorm.DB, ctx context.Context) *Processor {
	t.Helper()
	l, _ := test.NewNullLogger()
	return NewProcessor(l, ctx, db, nil, nil)
}

func createTestList(t *testing.T, p *Processor, tenantID, householdID, userID uuid.UUID, name string) Model {
	t.Helper()
	m, err := p.Create(tenantID, householdID, userID, name)
	require.NoError(t, err)
	return m
}

func TestProcessor_Create(t *testing.T) {
	tenantID := uuid.New()
	householdID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name     string
		listName string
		wantErr  error
		validate func(t *testing.T, m Model)
	}{
		{
			name:     "creates active list",
			listName: "Weekly Groceries",
			validate: func(t *testing.T, m Model) {
				assert.Equal(t, "Weekly Groceries", m.Name())
				assert.Equal(t, "active", m.Status())
				assert.NotEqual(t, uuid.Nil, m.Id())
				assert.Equal(t, tenantID, m.TenantID())
				assert.Equal(t, householdID, m.HouseholdID())
				assert.Equal(t, userID, m.CreatedBy())
			},
		},
		{
			name:     "rejects empty name",
			listName: "",
			wantErr:  ErrNameRequired,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			ctx := testContext(tenantID)
			p := newTestProcessor(t, db, ctx)

			m, err := p.Create(tenantID, householdID, userID, tc.listName)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			tc.validate(t, m)
		})
	}
}

func TestProcessor_Get(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Groceries")

	tests := []struct {
		name    string
		id      uuid.UUID
		wantErr error
	}{
		{name: "existing list", id: created.Id()},
		{name: "non-existent list", id: uuid.New(), wantErr: ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.Get(tc.id)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "Groceries", m.Name())
		})
	}
}

func TestProcessor_List(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Active List")
	archived := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Archived List")
	_, _ = p.Archive(archived.Id())

	tests := []struct {
		name      string
		status    string
		wantCount int
	}{
		{name: "active lists", status: "active", wantCount: 1},
		{name: "archived lists", status: "archived", wantCount: 1},
		{name: "default returns active", status: "", wantCount: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			models, err := p.List(tc.status)
			require.NoError(t, err)
			assert.Len(t, models, tc.wantCount)
		})
	}
}

func TestProcessor_Update(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Original")
	archived := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "To Archive")
	_, _ = p.Archive(archived.Id())

	tests := []struct {
		name    string
		id      uuid.UUID
		newName string
		wantErr error
	}{
		{name: "updates name", id: created.Id(), newName: "Updated"},
		{name: "not found", id: uuid.New(), newName: "X", wantErr: ErrNotFound},
		{name: "archived list", id: archived.Id(), newName: "X", wantErr: ErrArchived},
		{name: "empty name", id: created.Id(), newName: "", wantErr: ErrNameRequired},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.Update(tc.id, tc.newName)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.newName, m.Name())
		})
	}
}

func TestProcessor_Delete(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "To Delete")

	tests := []struct {
		name    string
		id      uuid.UUID
		wantErr error
	}{
		{name: "deletes existing list", id: created.Id()},
		{name: "not found", id: uuid.New(), wantErr: ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.Delete(tc.id)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestProcessor_Archive(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "To Archive")

	t.Run("archives active list", func(t *testing.T) {
		m, err := p.Archive(created.Id())
		require.NoError(t, err)
		assert.Equal(t, "archived", m.Status())
		assert.NotNil(t, m.ArchivedAt())
	})

	t.Run("already archived", func(t *testing.T) {
		_, err := p.Archive(created.Id())
		assert.ErrorIs(t, err, ErrAlreadyArchived)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := p.Archive(uuid.New())
		assert.ErrorIs(t, err, ErrNotFound)
	})
}

func TestProcessor_Unarchive(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "To Unarchive")
	_, _ = p.Archive(created.Id())

	t.Run("unarchives archived list", func(t *testing.T) {
		m, err := p.Unarchive(created.Id())
		require.NoError(t, err)
		assert.Equal(t, "active", m.Status())
		assert.Nil(t, m.ArchivedAt())
	})

	t.Run("not archived", func(t *testing.T) {
		_, err := p.Unarchive(created.Id())
		assert.ErrorIs(t, err, ErrNotArchived)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := p.Unarchive(uuid.New())
		assert.ErrorIs(t, err, ErrNotFound)
	})
}

func TestProcessor_GetWithItems(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	created := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "With Items")
	_, _ = p.AddItem(created.Id(), item.AddInput{Name: "Milk"}, "")
	_, _ = p.AddItem(created.Id(), item.AddInput{Name: "Bread"}, "")

	t.Run("returns list with items", func(t *testing.T) {
		m, items, err := p.GetWithItems(created.Id())
		require.NoError(t, err)
		assert.Equal(t, "With Items", m.Name())
		assert.Len(t, items, 2)
	})

	t.Run("not found", func(t *testing.T) {
		_, _, err := p.GetWithItems(uuid.New())
		assert.ErrorIs(t, err, ErrNotFound)
	})
}

func TestProcessor_AddItem(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	active := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Active")
	archived := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Archived")
	_, _ = p.Archive(archived.Id())

	tests := []struct {
		name    string
		listID  uuid.UUID
		input   item.AddInput
		wantErr error
	}{
		{
			name:   "adds item to active list",
			listID: active.Id(),
			input:  item.AddInput{Name: "Milk"},
		},
		{
			name:    "rejects archived list",
			listID:  archived.Id(),
			input:   item.AddInput{Name: "Milk"},
			wantErr: ErrArchived,
		},
		{
			name:    "list not found",
			listID:  uuid.New(),
			input:   item.AddInput{Name: "Milk"},
			wantErr: ErrNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.AddItem(tc.listID, tc.input, "")
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "Milk", m.Name())
		})
	}
}

func TestProcessor_RemoveItem(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	active := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Active")
	added, _ := p.AddItem(active.Id(), item.AddInput{Name: "To Remove"}, "")

	tests := []struct {
		name    string
		listID  uuid.UUID
		itemID  uuid.UUID
		wantErr error
	}{
		{name: "removes item", listID: active.Id(), itemID: added.Id()},
		{name: "list not found", listID: uuid.New(), itemID: added.Id(), wantErr: ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.RemoveItem(tc.listID, tc.itemID)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestProcessor_UncheckAllItems(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	active := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Active")
	i1, _ := p.AddItem(active.Id(), item.AddInput{Name: "Item 1"}, "")
	i2, _ := p.AddItem(active.Id(), item.AddInput{Name: "Item 2"}, "")
	_, _ = p.CheckItem(active.Id(), i1.Id(), true)
	_, _ = p.CheckItem(active.Id(), i2.Id(), true)

	m, items, err := p.UncheckAllItems(active.Id())
	require.NoError(t, err)
	assert.Equal(t, "Active", m.Name())
	assert.Len(t, items, 2)
	for _, i := range items {
		assert.False(t, i.Checked(), "expected all items unchecked")
	}
}

func TestProcessor_BulkAddItems(t *testing.T) {
	tenantID := uuid.New()
	db := setupTestDB(t)
	ctx := testContext(tenantID)
	p := newTestProcessor(t, db, ctx)

	active := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "Import Target")

	names := []string{"Flour", "Sugar", "Butter"}
	for _, name := range names {
		_, err := p.AddItem(active.Id(), item.AddInput{Name: name}, "")
		require.NoError(t, err)
	}

	m, items, err := p.GetWithItems(active.Id())
	require.NoError(t, err)
	assert.Equal(t, "Import Target", m.Name())
	assert.Len(t, items, 3)
}

// isolationFixture is tenant T with households H1 and H2, and tenant U with
// household H3. H1 owns the lists "own" and "sibling", H2 and H3 one each.
// Every list holds one item.
type isolationFixture struct {
	db      *gorm.DB
	h1      *Processor
	own     seededList
	sibling seededList
	foreign map[string]seededList
}

type seededList struct {
	list uuid.UUID
	item uuid.UUID
}

func newIsolationFixture(t *testing.T) isolationFixture {
	t.Helper()
	db := setupTestDB(t)

	// A list outside H1 must be rejected before any downstream call.
	downstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected downstream call: %s %s", r.Method, r.URL.Path)
	}))
	t.Cleanup(downstream.Close)

	l, _ := test.NewNullLogger()
	processor := func(tenantID, householdID uuid.UUID) *Processor {
		ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, householdID, uuid.New()))
		return NewProcessor(l, ctx, db, categoryclient.New(downstream.URL), recipeclient.New(downstream.URL))
	}
	seed := func(tenantID, householdID uuid.UUID, name string) seededList {
		p := processor(tenantID, householdID)
		m := createTestList(t, p, tenantID, householdID, uuid.New(), name)
		it, err := item.NewProcessor(l, p.ctx, db).Add(item.AddInput{ListID: m.Id(), Name: name + " item"})
		require.NoError(t, err)
		require.NoError(t, db.Model(&item.Entity{}).Where("id = ?", it.Id()).Update("checked", true).Error)
		return seededList{list: m.Id(), item: it.Id()}
	}

	tenantT, tenantU, h1 := uuid.New(), uuid.New(), uuid.New()
	return isolationFixture{
		db:      db,
		h1:      processor(tenantT, h1),
		own:     seed(tenantT, h1, "Own"),
		sibling: seed(tenantT, h1, "Sibling"),
		foreign: map[string]seededList{
			"H2": seed(tenantT, uuid.New(), "Two"),
			"H3": seed(tenantU, uuid.New(), "Three"),
		},
	}
}

func (f isolationFixture) listRow(t *testing.T, id uuid.UUID) Entity {
	t.Helper()
	var e Entity
	require.NoError(t, f.db.Where("id = ?", id).First(&e).Error)
	return e
}

func (f isolationFixture) itemRows(t *testing.T, listID uuid.UUID) []item.Entity {
	t.Helper()
	var es []item.Entity
	require.NoError(t, f.db.Where("list_id = ?", listID).Order("id").Find(&es).Error)
	return es
}

func TestProcessor_HouseholdIsolation(t *testing.T) {
	for _, household := range []string{"H2", "H3"} {
		t.Run(household, func(t *testing.T) {
			f := newIsolationFixture(t)
			other := f.foreign[household]

			// Each operation runs against the list both active and archived, so
			// that a state conflict cannot stand in for the isolation check.
			for _, status := range []string{"active", "archived"} {
				require.NoError(t, f.db.Model(&Entity{}).Where("id = ?", other.list).Update("status", status).Error)
				before, items := f.listRow(t, other.list), f.itemRows(t, other.list)

				models, err := f.h1.List(status)
				require.NoError(t, err)
				for _, m := range models {
					assert.NotEqual(t, other.list, m.Id(), "List(%s)", status)
				}

				_, err = f.h1.Get(other.list)
				assert.ErrorIs(t, err, ErrNotFound, "Get")
				_, _, err = f.h1.GetWithItems(other.list)
				assert.ErrorIs(t, err, ErrNotFound, "GetWithItems")
				_, err = f.h1.Update(other.list, "Hijacked")
				assert.ErrorIs(t, err, ErrNotFound, "Update")
				_, err = f.h1.Archive(other.list)
				assert.ErrorIs(t, err, ErrNotFound, "Archive")
				_, err = f.h1.Unarchive(other.list)
				assert.ErrorIs(t, err, ErrNotFound, "Unarchive")
				_, _, _, err = f.h1.ImportFromMealPlan(other.list, uuid.New(), "tok")
				assert.ErrorIs(t, err, ErrNotFound, "ImportFromMealPlan")
				_, _, err = f.h1.UncheckAllItems(other.list)
				assert.ErrorIs(t, err, ErrNotFound, "UncheckAllItems")
				_, err = f.h1.AddItem(other.list, item.AddInput{Name: "x"}, "tok")
				assert.ErrorIs(t, err, ErrNotFound, "AddItem")
				_, err = f.h1.UpdateItem(other.list, other.item, item.UpdateInput{}, "tok")
				assert.ErrorIs(t, err, ErrNotFound, "UpdateItem")
				_, err = f.h1.CheckItem(other.list, other.item, false)
				assert.ErrorIs(t, err, ErrNotFound, "CheckItem")
				assert.ErrorIs(t, f.h1.RemoveItem(other.list, other.item), ErrNotFound, "RemoveItem")
				assert.ErrorIs(t, f.h1.Delete(other.list), ErrNotFound, "Delete")

				assert.Equal(t, before, f.listRow(t, other.list))
				assert.Equal(t, items, f.itemRows(t, other.list))
			}
		})
	}
}

func TestProcessor_ItemsScopedToList(t *testing.T) {
	for _, source := range []string{"H1", "H2", "H3"} {
		t.Run(source, func(t *testing.T) {
			f := newIsolationFixture(t)
			other, ok := f.foreign[source]
			if !ok {
				other = f.sibling
			}
			before := f.itemRows(t, other.list)

			name := "Hijacked"
			_, err := f.h1.UpdateItem(f.own.list, other.item, item.UpdateInput{Quantity: &name}, "tok")
			assert.ErrorIs(t, err, item.ErrNotFound, "UpdateItem")
			_, err = f.h1.CheckItem(f.own.list, other.item, false)
			assert.ErrorIs(t, err, item.ErrNotFound, "CheckItem")
			assert.ErrorIs(t, f.h1.RemoveItem(f.own.list, other.item), item.ErrNotFound, "RemoveItem")

			assert.Equal(t, before, f.itemRows(t, other.list))
		})
	}

	t.Run("right list", func(t *testing.T) {
		f := newIsolationFixture(t)
		qty := "2"
		updated, err := f.h1.UpdateItem(f.own.list, f.own.item, item.UpdateInput{Quantity: &qty}, "tok")
		require.NoError(t, err)
		require.NotNil(t, updated.Quantity())
		assert.Equal(t, "2", *updated.Quantity())
		checked, err := f.h1.CheckItem(f.own.list, f.own.item, false)
		require.NoError(t, err)
		assert.False(t, checked.Checked())
		require.NoError(t, f.h1.RemoveItem(f.own.list, f.own.item))
		assert.Empty(t, f.itemRows(t, f.own.list))
	})
}

func TestProcessor_DatabaseErrorIsNotNotFound(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db, testContext(uuid.New()))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	id := uuid.New()
	ops := map[string]func() error{
		"Get":       func() error { _, err := p.Get(id); return err },
		"Update":    func() error { _, err := p.Update(id, "x"); return err },
		"Delete":    func() error { return p.Delete(id) },
		"Archive":   func() error { _, err := p.Archive(id); return err },
		"Unarchive": func() error { _, err := p.Unarchive(id); return err },
		"AddItem":   func() error { _, err := p.AddItem(id, item.AddInput{Name: "x"}, ""); return err },
	}
	for name, op := range ops {
		err := op()
		require.Error(t, err, name)
		assert.NotErrorIs(t, err, ErrNotFound, name)
	}
}
