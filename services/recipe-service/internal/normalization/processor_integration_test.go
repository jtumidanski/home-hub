package normalization

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/audit"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/ingredient"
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
	if err := db.AutoMigrate(&Entity{}, &ingredient.Entity{}, &ingredient.AliasEntity{}, &audit.Entity{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestProcessorIntegration(t *testing.T) {
	tests := []struct {
		name        string
		ingredients []ParsedIngredient
		wantCount   int
	}{
		{
			name:        "normalize empty list",
			ingredients: []ParsedIngredient{},
			wantCount:   0,
		},
		{
			name: "normalize single ingredient",
			ingredients: []ParsedIngredient{
				{Name: "flour", Quantity: "2", Unit: "cups"},
			},
			wantCount: 1,
		},
		{
			name: "normalize multiple ingredients",
			ingredients: []ParsedIngredient{
				{Name: "flour", Quantity: "2", Unit: "cups"},
				{Name: "sugar", Quantity: "1", Unit: "cup"},
				{Name: "salt", Quantity: "1", Unit: "tsp"},
			},
			wantCount: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()
			proc := NewProcessor(l, context.Background(), db)

			tenantID := uuid.New()
			householdID := uuid.New()
			recipeID := uuid.New()

			models, err := proc.NormalizeIngredients(tenantID, householdID, recipeID, tt.ingredients)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(models) != tt.wantCount {
				t.Errorf("got %d models, want %d", len(models), tt.wantCount)
			}

			// Verify GetByRecipeID returns the same count
			retrieved, err := proc.GetByRecipeID(recipeID)
			if err != nil {
				t.Fatalf("GetByRecipeID error: %v", err)
			}
			if len(retrieved) != tt.wantCount {
				t.Errorf("GetByRecipeID returned %d, want %d", len(retrieved), tt.wantCount)
			}
		})
	}
}

// resolveFixture is a recipe ingredient row of tenant T's household H1, with
// canonical ingredients in T and in another tenant.
type resolveFixture struct {
	db                 *gorm.DB
	ctx                context.Context
	tenantID, h1       uuid.UUID
	recipeID, rowID    uuid.UUID
	canonical, foreign uuid.UUID
}

func newResolveFixture(t *testing.T) resolveFixture {
	t.Helper()
	db := setupTestDB(t)
	f := resolveFixture{db: db, tenantID: uuid.New(), h1: uuid.New(), recipeID: uuid.New()}
	f.ctx = tenantctx.WithContext(context.Background(), tenantctx.New(f.tenantID, f.h1, uuid.New()))
	f.canonical = f.ingredient(t, f.tenantID, "plain flour")
	f.foreign = f.ingredient(t, uuid.New(), "foreign flour")
	f.rowID = f.row(t, f.h1, f.recipeID)
	return f
}

func (f resolveFixture) ingredient(t *testing.T, tenantID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	now := time.Now().UTC()
	e := ingredient.Entity{Id: uuid.New(), TenantId: tenantID, Name: name, CreatedAt: now, UpdatedAt: now}
	if err := f.db.Create(&e).Error; err != nil {
		t.Fatalf("seed ingredient: %v", err)
	}
	return e.Id
}

func (f resolveFixture) row(t *testing.T, householdID, recipeID uuid.UUID) uuid.UUID {
	t.Helper()
	now := time.Now().UTC()
	e := Entity{
		Id: uuid.New(), TenantId: f.tenantID, HouseholdId: householdID, RecipeId: recipeID,
		RawName: "flour", NormalizationStatus: string(StatusUnresolved), CreatedAt: now, UpdatedAt: now,
	}
	if err := f.db.Create(&e).Error; err != nil {
		t.Fatalf("seed row: %v", err)
	}
	return e.Id
}

func (f resolveFixture) processor() *Processor {
	l, _ := test.NewNullLogger()
	return NewProcessor(l, f.ctx, f.db)
}

func (f resolveFixture) assertUnresolved(t *testing.T, rowID uuid.UUID) {
	t.Helper()
	var e Entity
	if err := f.db.Where("id = ?", rowID).First(&e).Error; err != nil {
		t.Fatalf("read row: %v", err)
	}
	if e.CanonicalIngredientId != nil || e.NormalizationStatus != string(StatusUnresolved) {
		t.Errorf("row changed: %v %s", e.CanonicalIngredientId, e.NormalizationStatus)
	}
}

func (f resolveFixture) count(t *testing.T, model interface{}) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(model).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestResolveIngredient_Scoped(t *testing.T) {
	t.Run("valid pair creates the alias", func(t *testing.T) {
		f := newResolveFixture(t)
		result, err := f.processor().ResolveIngredient(f.recipeID, f.rowID, f.canonical, true)
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if result.Model.NormalizationStatus() != StatusManuallyConfirmed || !result.AliasCreated {
			t.Errorf("result = %s, alias %v", result.Model.NormalizationStatus(), result.AliasCreated)
		}
		if n := f.count(t, &ingredient.AliasEntity{}); n != 1 {
			t.Errorf("aliases = %d, want 1", n)
		}
	})

	cases := []struct {
		name string
		args func(t *testing.T, f resolveFixture) (recipeID, rowID, canonicalID uuid.UUID)
		want error
	}{
		{"row of a different recipe", func(_ *testing.T, f resolveFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
			return uuid.New(), f.rowID, f.canonical
		}, ErrNotFound},
		{"row of another household", func(t *testing.T, f resolveFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
			recipeID := uuid.New()
			return recipeID, f.row(t, uuid.New(), recipeID), f.canonical
		}, ErrNotFound},
		{"another tenant's canonical ingredient", func(_ *testing.T, f resolveFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
			return f.recipeID, f.rowID, f.foreign
		}, ingredient.ErrNotFound},
		{"unknown canonical ingredient", func(_ *testing.T, f resolveFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
			return f.recipeID, f.rowID, uuid.New()
		}, ingredient.ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newResolveFixture(t)
			recipeID, rowID, canonicalID := tc.args(t, f)

			if _, err := f.processor().ResolveIngredient(recipeID, rowID, canonicalID, true); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}

			f.assertUnresolved(t, rowID)
			if n := f.count(t, &ingredient.AliasEntity{}); n != 0 {
				t.Errorf("aliases = %d, want none", n)
			}
		})
	}

	t.Run("a failed lookup is not reported as not found", func(t *testing.T) {
		f := newResolveFixture(t)
		if err := f.db.Migrator().DropTable(&Entity{}); err != nil {
			t.Fatalf("drop: %v", err)
		}
		if _, err := f.processor().ResolveIngredient(f.recipeID, f.rowID, f.canonical, false); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("got %v, want the database error", err)
		}
	})
}

func TestRenormalize_AuditsOnlyVisibleIngredients(t *testing.T) {
	f := newResolveFixture(t)
	hidden := uuid.New()
	f.row(t, uuid.New(), hidden)

	models, _, err := f.processor().Renormalize(f.tenantID, hidden)
	if err != nil || len(models) != 0 {
		t.Fatalf("renormalize: %d models, %v, want none", len(models), err)
	}
	if n := f.count(t, &audit.Entity{}); n != 0 {
		t.Errorf("audit events = %d, want none", n)
	}

	if _, _, err := f.processor().Renormalize(f.tenantID, f.recipeID); err != nil {
		t.Fatalf("renormalize: %v", err)
	}
	if n := f.count(t, &audit.Entity{}); n != 1 {
		t.Errorf("audit events = %d, want 1", n)
	}
}
