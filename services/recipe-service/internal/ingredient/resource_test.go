package ingredient_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/ingredient"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/normalization"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipe"
	database "github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

// fixture is tenant T with households H1 and H2, and tenant U with household
// H3. Every household has one recipe row referencing tenant T's source
// ingredient, so that a query which forgets its tenant condition reaches H3.
// Requests are made from H1.
type fixture struct {
	db               *gorm.DB
	tenantT, tenantU uuid.UUID
	h1, h2, h3       uuid.UUID
	source, target   uuid.UUID
	foreign          uuid.UUID // tenant U's ingredient
	rows             map[string]uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	// Each connection to :memory: is its own database.
	sqlDB.SetMaxOpenConns(1)
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)
	if err := db.AutoMigrate(&ingredient.Entity{}, &ingredient.AliasEntity{}, &recipe.Entity{}, &recipe.TagEntity{}, &normalization.Entity{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	f := fixture{
		db:      db,
		tenantT: uuid.New(), tenantU: uuid.New(),
		h1: uuid.New(), h2: uuid.New(), h3: uuid.New(),
		rows: map[string]uuid.UUID{},
	}
	f.source = f.ingredient(t, f.tenantT, "flour")
	f.target = f.ingredient(t, f.tenantT, "plain flour")
	f.foreign = f.ingredient(t, f.tenantU, "flour")
	f.recipeRow(t, "H1", f.tenantT, f.h1, f.source)
	f.recipeRow(t, "H2", f.tenantT, f.h2, f.source)
	f.recipeRow(t, "H3", f.tenantU, f.h3, f.source)
	return f
}

func (f fixture) create(t *testing.T, v interface{}) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("create %T: %v", v, err)
	}
}

func (f fixture) ingredient(t *testing.T, tenantID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	now := time.Now().UTC()
	id := uuid.New()
	f.create(t, &ingredient.Entity{Id: id, TenantId: tenantID, Name: name, CreatedAt: now, UpdatedAt: now})
	return id
}

func (f fixture) alias(t *testing.T, tenantID, ingredientID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.create(t, &ingredient.AliasEntity{Id: id, TenantId: tenantID, CanonicalIngredientId: ingredientID, Name: name, CreatedAt: time.Now().UTC()})
	return id
}

func (f fixture) recipeRow(t *testing.T, key string, tenantID, householdID, ingredientID uuid.UUID) {
	t.Helper()
	now := time.Now().UTC()
	recipeID, rowID := uuid.New(), uuid.New()
	f.create(t, &recipe.Entity{Id: recipeID, TenantId: tenantID, HouseholdId: householdID, Title: "Recipe " + key, Source: "Boil.", CreatedAt: now, UpdatedAt: now})
	f.create(t, &normalization.Entity{
		Id: rowID, TenantId: tenantID, HouseholdId: householdID, RecipeId: recipeID, RawName: "flour " + key,
		CanonicalIngredientId: &ingredientID, NormalizationStatus: string(normalization.StatusMatched),
		CreatedAt: now, UpdatedAt: now,
	})
	f.rows[key] = rowID
}

// canonical returns the ingredient the household's row points at, or uuid.Nil.
func (f fixture) canonical(t *testing.T, key string) uuid.UUID {
	t.Helper()
	var e normalization.Entity
	if err := f.db.Where("id = ?", f.rows[key]).First(&e).Error; err != nil {
		t.Fatalf("read row %s: %v", key, err)
	}
	if e.CanonicalIngredientId == nil {
		return uuid.Nil
	}
	return *e.CanonicalIngredientId
}

func (f fixture) assertRows(t *testing.T, want map[string]uuid.UUID) {
	t.Helper()
	for key, id := range want {
		if got := f.canonical(t, key); got != id {
			t.Errorf("row %s points at %s, want %s", key, got, id)
		}
	}
}

func (f fixture) untouched(t *testing.T) {
	t.Helper()
	f.assertRows(t, map[string]uuid.UUID{"H1": f.source, "H2": f.source, "H3": f.source})
}

func (f fixture) exists(t *testing.T, model interface{}, id uuid.UUID) bool {
	t.Helper()
	var n int64
	if err := f.db.Model(model).Where("id = ?", id).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	return n == 1
}

// failOn makes every delete or update of the table fail.
func (f fixture) failOn(t *testing.T, op, table string) {
	t.Helper()
	fail := func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			_ = tx.AddError(errors.New("injected failure"))
		}
	}
	var err error
	switch op {
	case "delete":
		err = f.db.Callback().Delete().Before("gorm:delete").Register("test:fail", fail)
	case "update":
		err = f.db.Callback().Update().Before("gorm:update").Register("test:fail", fail)
	}
	if err != nil {
		t.Fatalf("register failure: %v", err)
	}
}

func (f fixture) serve(method, path, body string) *httptest.ResponseRecorder {
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := tenantctx.WithContext(r.Context(), tenantctx.New(f.tenantT, f.h1, uuid.New()))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	ingredient.InitializeRoutes(f.db, nil)(l, server.GetServerInformation(), router)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func (f fixture) reassign(source, target uuid.UUID) *httptest.ResponseRecorder {
	body := `{"data":{"type":"ingredient-reassignments","attributes":{"targetIngredientId":"` + target.String() + `"}}}`
	return f.serve(http.MethodPost, "/ingredients/"+source.String()+"/reassign", body)
}

func (f fixture) addAlias(ingredientID uuid.UUID, name string) *httptest.ResponseRecorder {
	body := `{"data":{"type":"ingredient-aliases","attributes":{"name":"` + name + `"}}}`
	return f.serve(http.MethodPost, "/ingredients/"+ingredientID.String()+"/aliases", body)
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Errorf("status = %d, want %d, body = %s", rec.Code, want, rec.Body.String())
	}
}

func TestReassignHandler(t *testing.T) {
	t.Run("moves every household of the tenant", func(t *testing.T) {
		f := newFixture(t)
		alias := f.alias(t, f.tenantT, f.source, "farina")

		rec := f.reassign(f.source, f.target)

		assertStatus(t, rec, http.StatusOK)
		if got := strings.TrimSpace(rec.Body.String()); got != `{"meta":{"reassigned":2}}` {
			t.Errorf("body = %s", got)
		}
		f.assertRows(t, map[string]uuid.UUID{"H1": f.target, "H2": f.target, "H3": f.source})
		if f.exists(t, &ingredient.Entity{}, f.source) {
			t.Error("source still exists")
		}
		if f.exists(t, &ingredient.AliasEntity{}, alias) {
			t.Error("source alias was orphaned")
		}
	})

	cases := []struct {
		name   string
		ids    func(f fixture) (uuid.UUID, uuid.UUID)
		status int
	}{
		{"source equals target", func(f fixture) (uuid.UUID, uuid.UUID) { return f.source, f.source }, http.StatusBadRequest},
		{"unknown source", func(f fixture) (uuid.UUID, uuid.UUID) { return uuid.New(), f.target }, http.StatusNotFound},
		{"unknown target", func(f fixture) (uuid.UUID, uuid.UUID) { return f.source, uuid.New() }, http.StatusNotFound},
		{"foreign source", func(f fixture) (uuid.UUID, uuid.UUID) { return f.foreign, f.target }, http.StatusNotFound},
		{"foreign target", func(f fixture) (uuid.UUID, uuid.UUID) { return f.source, f.foreign }, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			source, target := tc.ids(f)

			assertStatus(t, f.reassign(source, target), tc.status)

			f.untouched(t)
			for _, id := range []uuid.UUID{f.source, f.target, f.foreign} {
				if !f.exists(t, &ingredient.Entity{}, id) {
					t.Errorf("ingredient %s was deleted", id)
				}
			}
		})
	}

	t.Run("a failed delete rolls the reassignment back", func(t *testing.T) {
		f := newFixture(t)
		f.failOn(t, "delete", "canonical_ingredients")

		assertStatus(t, f.reassign(f.source, f.target), http.StatusInternalServerError)

		f.untouched(t)
	})
}

func TestDeleteHandler(t *testing.T) {
	del := func(f fixture, id uuid.UUID) *httptest.ResponseRecorder {
		return f.serve(http.MethodDelete, "/ingredients/"+id.String(), "")
	}

	t.Run("clears references in every household of the tenant only", func(t *testing.T) {
		f := newFixture(t)
		alias := f.alias(t, f.tenantT, f.source, "farina")

		assertStatus(t, del(f, f.source), http.StatusNoContent)

		f.assertRows(t, map[string]uuid.UUID{"H1": uuid.Nil, "H2": uuid.Nil, "H3": f.source})
		if f.exists(t, &ingredient.Entity{}, f.source) {
			t.Error("ingredient still exists")
		}
		if f.exists(t, &ingredient.AliasEntity{}, alias) {
			t.Error("alias was orphaned")
		}
	})

	t.Run("a failed reference update aborts the delete", func(t *testing.T) {
		f := newFixture(t)
		f.failOn(t, "update", "recipe_ingredients")

		assertStatus(t, del(f, f.source), http.StatusInternalServerError)

		f.untouched(t)
		if !f.exists(t, &ingredient.Entity{}, f.source) {
			t.Error("ingredient was deleted")
		}
	})

	t.Run("another tenant's ingredient", func(t *testing.T) {
		f := newFixture(t)
		f.recipeRow(t, "U", f.tenantU, f.h3, f.foreign)

		assertStatus(t, del(f, f.foreign), http.StatusNotFound)

		f.assertRows(t, map[string]uuid.UUID{"U": f.foreign})
		if !f.exists(t, &ingredient.Entity{}, f.foreign) {
			t.Error("foreign ingredient was deleted")
		}
	})

	t.Run("unknown", func(t *testing.T) {
		assertStatus(t, del(newFixture(t), uuid.New()), http.StatusNotFound)
	})
}

func TestAliasHandlers(t *testing.T) {
	remove := func(f fixture, ingredientID, aliasID uuid.UUID) *httptest.ResponseRecorder {
		return f.serve(http.MethodDelete, "/ingredients/"+ingredientID.String()+"/aliases/"+aliasID.String(), "")
	}

	t.Run("remove through the owning ingredient", func(t *testing.T) {
		f := newFixture(t)
		alias := f.alias(t, f.tenantT, f.source, "farina")
		assertStatus(t, remove(f, f.source, alias), http.StatusNoContent)
		if f.exists(t, &ingredient.AliasEntity{}, alias) {
			t.Error("alias still exists")
		}
	})

	t.Run("remove through a different ingredient", func(t *testing.T) {
		f := newFixture(t)
		alias := f.alias(t, f.tenantT, f.source, "farina")
		assertStatus(t, remove(f, f.target, alias), http.StatusNotFound)
		if !f.exists(t, &ingredient.AliasEntity{}, alias) {
			t.Error("alias was removed")
		}
	})

	t.Run("remove another tenant's alias", func(t *testing.T) {
		f := newFixture(t)
		alias := f.alias(t, f.tenantU, f.foreign, "farina")
		assertStatus(t, remove(f, f.foreign, alias), http.StatusNotFound)
		if !f.exists(t, &ingredient.AliasEntity{}, alias) {
			t.Error("alias was removed")
		}
	})

	for name, id := range map[string]func(fixture) uuid.UUID{
		"add to an unknown ingredient":       func(fixture) uuid.UUID { return uuid.New() },
		"add to another tenant's ingredient": func(f fixture) uuid.UUID { return f.foreign },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			assertStatus(t, f.addAlias(id(f), "farina"), http.StatusNotFound)
			var n int64
			if err := f.db.Model(&ingredient.AliasEntity{}).Count(&n).Error; err != nil || n != 0 {
				t.Errorf("aliases = %d, %v, want none", n, err)
			}
		})
	}
}

func TestReadHandlers(t *testing.T) {
	t.Run("list usage counts cover the tenant", func(t *testing.T) {
		f := newFixture(t)
		rec := f.serve(http.MethodGet, "/ingredients", "")
		assertStatus(t, rec, http.StatusOK)
		var resp struct {
			Data []struct {
				Id         string `json:"id"`
				Attributes struct {
					UsageCount int `json:"usageCount"`
				} `json:"attributes"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		counts := map[string]int{}
		for _, d := range resp.Data {
			counts[d.Id] = d.Attributes.UsageCount
		}
		if len(counts) != 2 || counts[f.source.String()] != 2 {
			t.Errorf("usage counts = %v, want two ingredients with 2 for the source", counts)
		}
	})

	t.Run("recipes are limited to the caller's household", func(t *testing.T) {
		f := newFixture(t)
		rec := f.serve(http.MethodGet, "/ingredients/"+f.source.String()+"/recipes", "")
		assertStatus(t, rec, http.StatusOK)
		var resp struct {
			Data []ingredient.RecipeRef `json:"data"`
			Meta struct {
				Total int `json:"total"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.Meta.Total != 1 || len(resp.Data) != 1 || resp.Data[0].RecipeName != "Recipe H1" {
			t.Errorf("total %d, data %+v, want only H1's recipe", resp.Meta.Total, resp.Data)
		}
	})

	t.Run("get another tenant's ingredient", func(t *testing.T) {
		f := newFixture(t)
		assertStatus(t, f.serve(http.MethodGet, "/ingredients/"+f.foreign.String(), ""), http.StatusNotFound)
	})

	t.Run("a failed lookup is not reported as not found", func(t *testing.T) {
		f := newFixture(t)
		if err := f.db.Migrator().DropTable(&ingredient.Entity{}); err != nil {
			t.Fatalf("drop: %v", err)
		}
		path := "/ingredients/" + f.source.String()
		assertStatus(t, f.serve(http.MethodGet, path, ""), http.StatusInternalServerError)
		body := `{"data":{"type":"ingredients","id":"` + f.source.String() + `","attributes":{"displayName":"x"}}}`
		assertStatus(t, f.serve(http.MethodPatch, path, body), http.StatusInternalServerError)
	})
}
