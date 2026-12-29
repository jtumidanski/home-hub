package plan

import (
	"context"
	"errors"
	"io"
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

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/audit"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/planitem"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipe"
	database "github.com/jtumidanski/home-hub/shared/go/database"
	"github.com/jtumidanski/home-hub/shared/go/server"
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
	if err := db.AutoMigrate(&Entity{}, &audit.Entity{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestProcessorIntegration(t *testing.T) {
	tests := []struct {
		name     string
		startsOn time.Time
		planName string
		wantErr  bool
	}{
		{
			name:     "create and get plan",
			startsOn: time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC),
			planName: "Test Week",
		},
		{
			name:    "missing starts_on returns error",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()
			proc := NewProcessor(l, context.Background(), db)

			m, err := proc.Create(uuid.New(), uuid.New(), uuid.New(), CreateAttrs{
				StartsOn: tt.startsOn,
				Name:     tt.planName,
			})
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got, err := proc.Get(m.Id())
			if err != nil {
				t.Fatalf("failed to get plan: %v", err)
			}
			if got.Name() != tt.planName {
				t.Errorf("Name() = %q, want %q", got.Name(), tt.planName)
			}
		})
	}
}

// isolationFixture is tenant T with households H1 and H2, and tenant U with
// household H3, each owning one plan, one recipe and one plan item.
type isolationFixture struct {
	db  *gorm.DB
	ctx context.Context // H1
	own seeded
	h2  seeded
	h3  seeded
}

type seeded struct {
	tenantID, householdID, planID, recipeID, itemID uuid.UUID
}

var isolationStartsOn = time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)

func newIsolationFixture(t *testing.T) isolationFixture {
	t.Helper()
	db := setupTestDB(t)
	if err := db.AutoMigrate(&recipe.Entity{}, &recipe.TagEntity{}, &planitem.Entity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	l, _ := test.NewNullLogger()

	seed := func(tenantID uuid.UUID) seeded {
		s := seeded{tenantID: tenantID, householdID: uuid.New()}
		ctx := tenantctx.WithContext(context.Background(), tenantctx.New(s.tenantID, s.householdID, uuid.New()))
		r, _, err := recipe.NewProcessor(l, ctx, db).Create(s.tenantID, s.householdID, recipe.CreateAttrs{Title: "Soup", Source: "Boil water."})
		if err != nil {
			t.Fatalf("seed recipe: %v", err)
		}
		m, err := NewProcessor(l, ctx, db).Create(s.tenantID, s.householdID, uuid.New(), CreateAttrs{StartsOn: isolationStartsOn, Name: "Week"})
		if err != nil {
			t.Fatalf("seed plan: %v", err)
		}
		item, err := planitem.NewProcessor(l, ctx, db).AddItem(m.Id(), isolationStartsOn, planitem.AddAttrs{Day: isolationStartsOn, Slot: "dinner", RecipeID: r.Id()})
		if err != nil {
			t.Fatalf("seed item: %v", err)
		}
		s.planID, s.recipeID, s.itemID = m.Id(), r.Id(), item.Id()
		return s
	}

	tenantT := uuid.New()
	f := isolationFixture{db: db, own: seed(tenantT), h2: seed(tenantT), h3: seed(uuid.New())}
	f.ctx = tenantctx.WithContext(context.Background(), tenantctx.New(tenantT, f.own.householdID, uuid.New()))
	return f
}

func (f isolationFixture) row(t *testing.T, id uuid.UUID) Entity {
	t.Helper()
	var e Entity
	if err := f.db.Where("id = ?", id).First(&e).Error; err != nil {
		t.Fatalf("read row: %v", err)
	}
	return e
}

func TestHouseholdIsolation(t *testing.T) {
	l, _ := test.NewNullLogger()

	t.Run("list", func(t *testing.T) {
		f := newIsolationFixture(t)
		models, total, err := NewProcessor(l, f.ctx, f.db).List(ListFilters{})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if total != 1 || len(models) != 1 || models[0].Id() != f.own.planID {
			t.Errorf("got %d plans (total %d), want only the H1 plan", len(models), total)
		}
	})

	for _, household := range []string{"H2", "H3"} {
		t.Run(household, func(t *testing.T) {
			f := newIsolationFixture(t)
			other := f.h2
			if household == "H3" {
				other = f.h3
			}
			before := f.row(t, other.planID)
			proc := NewProcessor(l, f.ctx, f.db)

			calls := map[string]func() error{
				"Get":        func() error { _, err := proc.Get(other.planID); return err },
				"UpdateName": func() error { _, err := proc.UpdateName(other.planID, "Hijacked"); return err },
				"Lock":       func() error { _, err := proc.Lock(other.planID); return err },
				"Unlock":     func() error { _, err := proc.Unlock(other.planID); return err },
				"Delete":     func() error { return proc.Delete(other.planID) },
				"Duplicate": func() error {
					_, err := proc.Duplicate(other.planID, f.own.tenantID, f.own.householdID, uuid.New(), isolationStartsOn.AddDate(0, 0, 7))
					return err
				},
			}
			for name, call := range calls {
				if err := call(); !errors.Is(err, ErrNotFound) {
					t.Errorf("%s: got %v, want ErrNotFound", name, err)
				}
			}
			if after := f.row(t, other.planID); after.Name != before.Name || after.Locked || after.HouseholdId != before.HouseholdId {
				t.Errorf("row changed: %+v", after)
			}

			if _, err := NewPlanProvider(f.db).GetPlan(f.ctx, other.planID); !errors.Is(err, gorm.ErrRecordNotFound) {
				t.Errorf("GetPlan: got %v, want not found", err)
			}
			if err := NewRecipeValidator(f.db).RecipeExists(f.ctx, other.recipeID); err == nil {
				t.Error("RecipeExists: foreign recipe accepted")
			}
		})
	}
}

func TestItemRoutesIsolation(t *testing.T) {
	f := newIsolationFixture(t)
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	planitem.InitializeRoutes(f.db, NewPlanProvider(f.db), NewRecipeValidator(f.db))(l, server.GetServerInformation(), router)

	serve := func(method, path, attributes string) *httptest.ResponseRecorder {
		var body io.Reader
		if attributes != "" {
			body = strings.NewReader(`{"data":{"type":"plan-items","id":"` + uuid.NewString() + `","attributes":` + attributes + `}}`)
		}
		req := httptest.NewRequest(method, path, body).WithContext(f.ctx)
		req.Header.Set("Content-Type", "application/vnd.api+json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	add := func(planID, recipeID uuid.UUID) *httptest.ResponseRecorder {
		return serve(http.MethodPost, "/meals/plans/"+planID.String()+"/items",
			`{"day":"2026-04-07","slot":"lunch","recipe_id":"`+recipeID.String()+`"}`)
	}
	expect := func(name string, rec *httptest.ResponseRecorder, status int, detail string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), detail) {
			t.Errorf("%s: status %d body %s, want %d %q", name, rec.Code, rec.Body.String(), status, detail)
		}
	}

	expect("own recipe", add(f.own.planID, f.own.recipeID), http.StatusCreated, "plan-items")
	expect("H2 recipe", add(f.own.planID, f.h2.recipeID), http.StatusNotFound, "Recipe not found or deleted")
	expect("H3 recipe", add(f.own.planID, f.h3.recipeID), http.StatusNotFound, "Recipe not found or deleted")
	expect("H2 plan", add(f.h2.planID, f.own.recipeID), http.StatusNotFound, "Plan not found")
	expect("H3 plan", add(f.h3.planID, f.own.recipeID), http.StatusNotFound, "Plan not found")

	for _, other := range []seeded{f.h2, f.h3} {
		path := "/meals/plans/" + f.own.planID.String() + "/items/" + other.itemID.String()
		expect("update foreign item", serve(http.MethodPatch, path, `{"slot":"snack"}`), http.StatusNotFound, "Plan item not found")
		expect("remove foreign item", serve(http.MethodDelete, path, ""), http.StatusNotFound, "Plan item not found")

		foreignPlan := "/meals/plans/" + other.planID.String() + "/items/" + other.itemID.String()
		expect("update in foreign plan", serve(http.MethodPatch, foreignPlan, `{"slot":"snack"}`), http.StatusNotFound, "Plan not found")
		expect("remove in foreign plan", serve(http.MethodDelete, foreignPlan, ""), http.StatusNotFound, "Plan not found")

		var item planitem.Entity
		if err := f.db.Where("id = ?", other.itemID).First(&item).Error; err != nil || item.Slot != "dinner" {
			t.Errorf("foreign item = %+v, %v, want unchanged", item, err)
		}
	}
}
