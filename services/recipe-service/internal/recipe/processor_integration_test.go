package recipe

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/audit"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipeimage"
	database "github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)
	if err := db.AutoMigrate(&Entity{}, &TagEntity{}, &RestorationEntity{}, &audit.Entity{}, &recipeimage.Entity{}, &recipeimage.ObjectDeletionEntity{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestProcessorIntegration(t *testing.T) {
	tenantID := uuid.New()
	householdID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name string
		fn   func(t *testing.T, db *gorm.DB)
	}{
		{
			name: "create and get recipe",
			fn: func(t *testing.T, db *gorm.DB) {
				ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, householdID, userID))
				l, _ := test.NewNullLogger()
				p := NewProcessor(l, ctx, db)

				attrs := CreateAttrs{
					Title:  "Test Recipe",
					Source: "Boil water.",
				}

				created, _, err := p.Create(tenantID, householdID, attrs)
				if err != nil {
					t.Fatalf("unexpected error creating recipe: %v", err)
				}
				if created.Title() != "Test Recipe" {
					t.Fatalf("expected title %q, got %q", "Test Recipe", created.Title())
				}

				got, _, err := p.Get(created.Id())
				if err != nil {
					t.Fatalf("unexpected error getting recipe: %v", err)
				}
				if got.Title() != created.Title() {
					t.Fatalf("expected title %q, got %q", created.Title(), got.Title())
				}
			},
		},
		{
			name: "create with missing title returns error",
			fn: func(t *testing.T, db *gorm.DB) {
				ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, householdID, userID))
				l, _ := test.NewNullLogger()
				p := NewProcessor(l, ctx, db)

				attrs := CreateAttrs{
					Title:  "",
					Source: "Boil water.",
				}

				_, _, err := p.Create(tenantID, householdID, attrs)
				if err == nil {
					t.Fatal("expected error for missing title, got nil")
				}
				if !errors.Is(err, ErrTitleRequired) {
					t.Fatalf("expected ErrTitleRequired, got %v", err)
				}
			},
		},
		{
			name: "get nonexistent returns error",
			fn: func(t *testing.T, db *gorm.DB) {
				ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, householdID, userID))
				l, _ := test.NewNullLogger()
				p := NewProcessor(l, ctx, db)

				_, _, err := p.Get(uuid.New())
				if err == nil {
					t.Fatal("expected error for nonexistent recipe, got nil")
				}
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("expected ErrNotFound, got %v", err)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			tc.fn(t, db)
		})
	}
}

// isolationFixture is tenant T with households H1 and H2, and tenant U with
// household H3, each owning one recipe.
type isolationFixture struct {
	db      *gorm.DB
	h1      *Processor
	own     uuid.UUID
	foreign map[string]uuid.UUID
}

func newIsolationFixture(t *testing.T) isolationFixture {
	t.Helper()
	db := setupTestDB(t)
	migratePlanTables(t, db)
	l, _ := test.NewNullLogger()

	tenantT, tenantU := uuid.New(), uuid.New()
	seed := func(tenantID, householdID uuid.UUID, title string, tags ...string) (*Processor, uuid.UUID) {
		ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, householdID, uuid.New()))
		p := NewProcessor(l, ctx, db)
		m, _, err := p.Create(tenantID, householdID, CreateAttrs{Title: title, Source: "Boil water.", Tags: tags})
		if err != nil {
			t.Fatalf("seed %s: %v", title, err)
		}
		return p, m.Id()
	}

	h1, own := seed(tenantT, uuid.New(), "One", "shared", "mine")
	_, h2 := seed(tenantT, uuid.New(), "Two", "shared", "only-h2")
	_, h3 := seed(tenantU, uuid.New(), "Three", "shared", "only-h3")
	return isolationFixture{db: db, h1: h1, own: own, foreign: map[string]uuid.UUID{"H2": h2, "H3": h3}}
}

func (f isolationFixture) row(t *testing.T, id uuid.UUID) Entity {
	t.Helper()
	var e Entity
	if err := f.db.Where("id = ?", id).First(&e).Error; err != nil {
		t.Fatalf("read row: %v", err)
	}
	return e
}

func (f isolationFixture) auditCount(t *testing.T, id uuid.UUID, action string) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(&audit.Entity{}).Where("entity_id = ? AND action = ?", id, action).Count(&n).Error; err != nil {
		t.Fatalf("count audit: %v", err)
	}
	return n
}

func TestHouseholdIsolation(t *testing.T) {
	for _, household := range []string{"H2", "H3"} {
		t.Run(household, func(t *testing.T) {
			f := newIsolationFixture(t)
			id := f.foreign[household]
			before := f.row(t, id)

			if _, _, err := f.h1.Get(id); !errors.Is(err, ErrNotFound) {
				t.Errorf("Get: got %v, want ErrNotFound", err)
			}
			if got, err := f.h1.GetByIDs([]uuid.UUID{id}); err != nil || len(got) != 0 {
				t.Errorf("GetByIDs: got %d, %v, want none", len(got), err)
			}
			title := "Hijacked"
			if _, _, err := f.h1.Update(id, UpdateAttrs{Title: &title}); !errors.Is(err, ErrNotFound) {
				t.Errorf("Update: got %v, want ErrNotFound", err)
			}
			if err := f.h1.Delete(id); err != nil {
				t.Errorf("Delete: got %v, want nil", err)
			}
			after := f.row(t, id)
			if after.Title != before.Title || after.HouseholdId != before.HouseholdId || after.DeletedAt != nil {
				t.Errorf("row changed: %+v", after)
			}
			if n := f.auditCount(t, id, "recipe.deleted"); n != 0 {
				t.Errorf("%d delete audit events for an unchanged row", n)
			}

			if err := f.db.Model(&Entity{}).Where("id = ?", id).Update("deleted_at", time.Now().UTC()).Error; err != nil {
				t.Fatalf("soft delete: %v", err)
			}
			if _, _, err := f.h1.Restore(id); !errors.Is(err, ErrNotFound) {
				t.Errorf("Restore: got %v, want ErrNotFound", err)
			}
			if f.row(t, id).DeletedAt == nil {
				t.Error("foreign recipe was restored")
			}
		})
	}

	t.Run("own delete is audited", func(t *testing.T) {
		f := newIsolationFixture(t)
		if err := f.h1.Delete(f.own); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if f.row(t, f.own).DeletedAt == nil {
			t.Error("own recipe not deleted")
		}
		if n := f.auditCount(t, f.own, "recipe.deleted"); n != 1 {
			t.Errorf("%d delete audit events, want 1", n)
		}
	})

	notReady := false
	for name, filters := range map[string]ListFilters{
		"default":           {},
		"usage ascending":   {UsageSort: UsageSortAsc},
		"usage descending":  {UsageSort: UsageSortDesc},
		"not planner ready": {PlannerReady: &notReady},
		"tag":               {Tags: []string{"shared"}},
	} {
		t.Run("list "+name, func(t *testing.T) {
			f := newIsolationFixture(t)
			if err := f.db.Exec("CREATE TABLE recipe_planner_configs (recipe_id uuid, classification text)").Error; err != nil {
				t.Fatalf("create table: %v", err)
			}
			tc, _ := tenantctx.FromContext(f.h1.ctx)
			filters.TenantID, filters.HouseholdID = tc.Id(), tc.HouseholdId()
			models, _, total, err := f.h1.List(filters)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if total != 1 || len(models) != 1 || models[0].Id() != f.own {
				t.Errorf("got %d models (total %d), want only the H1 recipe", len(models), total)
			}
		})
	}
}

func TestListTags_Scoped(t *testing.T) {
	f := newIsolationFixture(t)
	tags, err := f.h1.ListTags()
	if err != nil {
		t.Fatalf("ListTags: %v", err)
	}
	got := map[string]int64{}
	for _, tag := range tags {
		got[tag.Tag] = tag.Count
	}
	want := map[string]int64{"shared": 1, "mine": 1}
	if !maps.Equal(got, want) {
		t.Errorf("tags = %v, want %v", got, want)
	}
}
