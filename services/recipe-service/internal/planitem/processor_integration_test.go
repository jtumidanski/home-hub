package planitem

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
	database "github.com/jtumidanski/home-hub/shared/go/database"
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
		name    string
		slot    string
		wantErr bool
	}{
		{
			name: "add and retrieve item",
			slot: "dinner",
		},
		{
			name:    "invalid slot returns error",
			slot:    "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()
			proc := NewProcessor(l, context.Background(), db)

			planWeekID := uuid.New()
			startsOn := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)
			day := startsOn

			m, err := proc.AddItem(planWeekID, startsOn, AddAttrs{
				Day:      day,
				Slot:     tt.slot,
				RecipeID: uuid.New(),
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

			items, err := proc.GetByPlanWeekID(planWeekID)
			if err != nil {
				t.Fatalf("GetByPlanWeekID error: %v", err)
			}
			if len(items) != 1 {
				t.Fatalf("expected 1 item, got %d", len(items))
			}
			if items[0].Id() != m.Id() {
				t.Errorf("item ID mismatch: got %s, want %s", items[0].Id(), m.Id())
			}
		})
	}
}

func TestItemsAreBoundToTheirPlan(t *testing.T) {
	startsOn := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)
	l, _ := test.NewNullLogger()

	seed := func(t *testing.T) (*gorm.DB, *Processor, uuid.UUID, Model) {
		t.Helper()
		db := setupTestDB(t)
		proc := NewProcessor(l, context.Background(), db)
		planID := uuid.New()
		item, err := proc.AddItem(planID, startsOn, AddAttrs{Day: startsOn, Slot: "dinner", RecipeID: uuid.New()})
		if err != nil {
			t.Fatalf("add item: %v", err)
		}
		return db, proc, planID, item
	}

	t.Run("update through another plan", func(t *testing.T) {
		db, proc, _, item := seed(t)
		slot := "lunch"
		if _, err := proc.UpdateItem(uuid.New(), item.Id(), startsOn, UpdateAttrs{Slot: &slot}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
		e, err := getByPlanWeekIDAndID(item.PlanWeekID(), item.Id())(db)()
		if err != nil || e.Slot != "dinner" {
			t.Errorf("row = %+v, %v, want unchanged", e, err)
		}
	})

	t.Run("remove through another plan", func(t *testing.T) {
		db, proc, _, item := seed(t)
		if err := proc.RemoveItem(uuid.New(), item.Id()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
		if _, err := getByPlanWeekIDAndID(item.PlanWeekID(), item.Id())(db)(); err != nil {
			t.Errorf("row gone: %v", err)
		}
	})

	t.Run("update and remove through the owning plan", func(t *testing.T) {
		db, proc, planID, item := seed(t)
		slot := "lunch"
		if m, err := proc.UpdateItem(planID, item.Id(), startsOn, UpdateAttrs{Slot: &slot}); err != nil || m.Slot() != slot {
			t.Fatalf("update: %q, %v", m.Slot(), err)
		}
		if err := proc.RemoveItem(planID, item.Id()); err != nil {
			t.Fatalf("remove: %v", err)
		}
		if _, err := getByPlanWeekIDAndID(item.PlanWeekID(), item.Id())(db)(); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("row still there: %v", err)
		}
	})

	t.Run("a failed lookup is not reported as not found", func(t *testing.T) {
		db, proc, planID, item := seed(t)
		if err := db.Migrator().DropTable(&Entity{}); err != nil {
			t.Fatalf("drop: %v", err)
		}
		if _, err := proc.UpdateItem(planID, item.Id(), startsOn, UpdateAttrs{}); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("update: got %v, want the database error", err)
		}
		if err := proc.RemoveItem(planID, item.Id()); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("remove: got %v, want the database error", err)
		}
	})
}
