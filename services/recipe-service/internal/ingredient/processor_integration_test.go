package ingredient

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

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
	if err := db.AutoMigrate(&Entity{}, &AliasEntity{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestProcessorIntegration(t *testing.T) {
	tests := []struct {
		name        string
		createName  string
		displayName string
		unitFamily  string
		wantErr     bool
		wantErrIs   error
	}{
		{
			name:        "create and retrieve ingredient",
			createName:  "flour",
			displayName: "All-Purpose Flour",
			unitFamily:  "weight",
		},
		{
			name:      "empty name returns error",
			wantErr:   true,
			wantErrIs: ErrNameRequired,
		},
		{
			name:       "invalid unit family returns error",
			createName: "sugar",
			unitFamily: "invalid",
			wantErr:    true,
			wantErrIs:  ErrInvalidUnitFamily,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()
			tenantID := uuid.New()
			ctx := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, uuid.New(), uuid.New()))
			proc := NewProcessor(l, ctx, db)

			m, err := proc.Create(tenantID, tt.createName, tt.displayName, tt.unitFamily, nil)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.wantErrIs != nil && err.Error() != tt.wantErrIs.Error() {
					t.Errorf("expected error %q, got %q", tt.wantErrIs, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got, err := proc.Get(m.Id())
			if err != nil {
				t.Fatalf("failed to get ingredient: %v", err)
			}
			if got.Name() != tt.createName {
				t.Errorf("Name() = %q, want %q", got.Name(), tt.createName)
			}
		})
	}
}

func TestProcessor_LookupByName(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	proc := NewProcessor(l, context.Background(), db)

	tenantID := uuid.New()
	created, err := proc.Create(tenantID, "egg", "Egg", "count", nil)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if _, err := proc.AddAlias(tenantID, created.Id(), "huevo"); err != nil {
		t.Fatalf("add alias failed: %v", err)
	}

	tests := []struct {
		name      string
		query     string
		wantMatch bool
	}{
		{name: "exact name match", query: "egg", wantMatch: true},
		{name: "case insensitive name match", query: "EGG", wantMatch: true},
		{name: "alias match", query: "huevo", wantMatch: true},
		{name: "plural normalized to singular", query: "eggs", wantMatch: true},
		{name: "leading article stripped", query: "the egg", wantMatch: true},
		{name: "miss returns false", query: "tofu", wantMatch: false},
		{name: "blank returns false", query: "   ", wantMatch: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, matched, err := proc.LookupByName(tenantID, tt.query)
			if err != nil {
				t.Fatalf("LookupByName error: %v", err)
			}
			if matched != tt.wantMatch {
				t.Errorf("matched = %v, want %v", matched, tt.wantMatch)
			}
			if matched && m.Id() != created.Id() {
				t.Errorf("matched id = %s, want %s", m.Id(), created.Id())
			}
		})
	}
}

func TestGetIngredientRecipesIncludesRecipeName(t *testing.T) {
	db := setupTestDB(t)
	if err := db.Exec(`CREATE TABLE recipes (
		id text primary key,
		title text not null,
		deleted_at datetime,
		created_at datetime not null,
		updated_at datetime not null
	)`).Error; err != nil {
		t.Fatalf("failed to create recipes table: %v", err)
	}
	if err := db.Exec(`CREATE TABLE recipe_ingredients (
		id text primary key,
		tenant_id text not null,
		household_id text not null,
		recipe_id text not null,
		canonical_ingredient_id text,
		raw_name text not null,
		created_at datetime not null,
		updated_at datetime not null
	)`).Error; err != nil {
		t.Fatalf("failed to create recipe_ingredients table: %v", err)
	}

	canonID := uuid.New()
	tenantID, householdID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	recipe1ID := uuid.New()
	recipe2ID := uuid.New()
	if err := db.Exec(
		`INSERT INTO recipes (id, title, created_at, updated_at) VALUES (?, ?, ?, ?), (?, ?, ?, ?)`,
		recipe1ID.String(), "Pancakes", now, now,
		recipe2ID.String(), "Waffles", now, now,
	).Error; err != nil {
		t.Fatalf("failed to insert recipes: %v", err)
	}
	if err := db.Exec(
		`INSERT INTO recipe_ingredients (id, tenant_id, household_id, recipe_id, canonical_ingredient_id, raw_name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.New().String(), tenantID.String(), householdID.String(), recipe1ID.String(), canonID.String(), "1 cup flour", now, now,
		uuid.New().String(), tenantID.String(), householdID.String(), recipe2ID.String(), canonID.String(), "2 cups flour", now, now.Add(time.Second),
	).Error; err != nil {
		t.Fatalf("failed to insert recipe_ingredients: %v", err)
	}

	refs, total, err := getIngredientRecipes(db, tenantID, householdID, canonID, 1, 10)
	if err != nil {
		t.Fatalf("getIngredientRecipes error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected 2 results, got %d", total)
	}
	if len(refs) != 2 {
		t.Fatalf("expected 2 refs, got %d", len(refs))
	}
	names := map[string]bool{refs[0].RecipeName: true, refs[1].RecipeName: true}
	if !names["Pancakes"] || !names["Waffles"] {
		t.Errorf("expected recipe names Pancakes and Waffles, got %+v", names)
	}

	// Soft-deleted recipe should be excluded.
	if err := db.Exec(`UPDATE recipes SET deleted_at = ? WHERE id = ?`, now, recipe2ID.String()).Error; err != nil {
		t.Fatalf("failed to soft-delete recipe: %v", err)
	}
	refs, total, err = getIngredientRecipes(db, tenantID, householdID, canonID, 1, 10)
	if err != nil {
		t.Fatalf("getIngredientRecipes error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected 1 result after soft-delete, got %d", total)
	}
	if len(refs) != 1 || refs[0].RecipeName != "Pancakes" {
		t.Errorf("expected only Pancakes, got %+v", refs)
	}
}

// suggestByPrefix uses ILIKE, which sqlite lacks, so the statement is inspected
// instead of executed.
func TestSuggestOrdersByTenantUsage(t *testing.T) {
	db := setupTestDB(t)
	tenantID := uuid.New()
	var sql string
	var vars []interface{}
	if err := db.Callback().Query().After("gorm:query").Register("test:capture", func(tx *gorm.DB) {
		sql, vars = tx.Statement.SQL.String(), tx.Statement.Vars
	}); err != nil {
		t.Fatalf("register capture: %v", err)
	}

	if _, err := suggestByPrefix(tenantID, "fl", 5)(db.Session(&gorm.Session{DryRun: true})); err != nil {
		t.Fatalf("suggestByPrefix: %v", err)
	}

	_, order, found := strings.Cut(sql, "ORDER BY")
	if !found || !strings.Contains(order, "recipe_ingredients.tenant_id = ?") || strings.Contains(order, "household_id") {
		t.Fatalf("usage ordering is not tenant-wide: %s", sql)
	}
	before := strings.Count(sql[:strings.Index(sql, "recipe_ingredients.tenant_id = ?")], "?")
	if before >= len(vars) || vars[before] != tenantID {
		t.Errorf("tenant condition bound to %v, want %s", vars, tenantID)
	}
}
