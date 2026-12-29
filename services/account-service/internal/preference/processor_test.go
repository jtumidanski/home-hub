package preference

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/database"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	_ = db.AutoMigrate(&Entity{})
	return db
}

func TestProcessor(t *testing.T) {
	t.Run("FindOrCreate", func(t *testing.T) {
		tests := []struct {
			name      string
			setup     func(p *Processor, tenantID, userID uuid.UUID)
			wantTheme string
			wantNew   bool
		}{
			{
				name:      "creates new with default theme",
				setup:     func(_ *Processor, _, _ uuid.UUID) {},
				wantTheme: "light",
				wantNew:   true,
			},
			{
				name: "finds existing",
				setup: func(p *Processor, tenantID, userID uuid.UUID) {
					_, _ = p.FindOrCreate(tenantID, userID)
				},
				wantTheme: "light",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				db := setupTestDB(t)
				l, _ := test.NewNullLogger()
				p := NewProcessor(l, context.Background(), db)

				tenantID := uuid.New()
				userID := uuid.New()
				tt.setup(p, tenantID, userID)

				m, err := p.FindOrCreate(tenantID, userID)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if m.Theme() != tt.wantTheme {
					t.Errorf("expected theme %s, got %s", tt.wantTheme, m.Theme())
				}
				if tt.wantNew && m.ActiveHouseholdID() != nil {
					t.Error("expected nil active household for new preference")
				}
			})
		}
	})

	t.Run("FindOrCreate_idempotent", func(t *testing.T) {
		db := setupTestDB(t)
		l, _ := test.NewNullLogger()
		p := NewProcessor(l, context.Background(), db)

		tenantID := uuid.New()
		userID := uuid.New()

		first, _ := p.FindOrCreate(tenantID, userID)
		second, err := p.FindOrCreate(tenantID, userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if first.Id() != second.Id() {
			t.Errorf("expected same preference ID, got %s and %s", first.Id(), second.Id())
		}
	})

	t.Run("UpdateTheme", func(t *testing.T) {
		tests := []struct {
			name      string
			newTheme  string
			wantTheme string
		}{
			{"switch to dark", "dark", "dark"},
			{"switch to light", "light", "light"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				db := setupTestDB(t)
				l, _ := test.NewNullLogger()
				p := NewProcessor(l, context.Background(), db)

				m, _ := p.FindOrCreate(uuid.New(), uuid.New())
				updated, err := p.UpdateTheme(m.Id(), tt.newTheme)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if updated.Theme() != tt.wantTheme {
					t.Errorf("expected theme %s, got %s", tt.wantTheme, updated.Theme())
				}
			})
		}
	})

	t.Run("SetActiveHousehold", func(t *testing.T) {
		db := setupTestDB(t)
		l, _ := test.NewNullLogger()
		p := NewProcessor(l, context.Background(), db)

		m, _ := p.FindOrCreate(uuid.New(), uuid.New())
		hhID := uuid.New()
		updated, err := p.SetActiveHousehold(m.Id(), hhID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated.ActiveHouseholdID() == nil {
			t.Fatal("expected non-nil active household")
		}
		if *updated.ActiveHouseholdID() != hhID {
			t.Errorf("expected household %s, got %s", hhID, *updated.ActiveHouseholdID())
		}
	})
}

func TestFindOrCreatePerTenant(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	p := NewProcessor(l, database.WithoutTenantFilter(context.Background()), db)
	userID, tenantA, tenantB := uuid.New(), uuid.New(), uuid.New()

	a, err := p.FindOrCreate(tenantA, userID)
	if err != nil {
		t.Fatalf("tenant A: %v", err)
	}
	b, err := p.FindOrCreate(tenantB, userID)
	if err != nil {
		t.Fatalf("tenant B: %v", err)
	}
	if a.Id() == b.Id() || b.TenantID() != tenantB {
		t.Fatalf("expected a second preference for tenant B, got %s in tenant %s", b.Id(), b.TenantID())
	}
	for tenantID, want := range map[uuid.UUID]uuid.UUID{tenantA: a.Id(), tenantB: b.Id()} {
		got, err := p.FindOrCreate(tenantID, userID)
		if err != nil {
			t.Fatalf("lookup: %v", err)
		}
		if got.Id() != want {
			t.Errorf("tenant %s: preference %s, want %s", tenantID, got.Id(), want)
		}
	}
}

func TestFindOrCreateReturnsLookupError(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	boom := errors.New("forced lookup failure")
	if err := db.Callback().Query().Before("gorm:query").Register("test:fail", func(tx *gorm.DB) {
		_ = tx.AddError(boom)
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	_, err := NewProcessor(l, context.Background(), db).FindOrCreate(uuid.New(), uuid.New())
	if !errors.Is(err, boom) {
		t.Fatalf("expected the lookup error, got %v", err)
	}
	if err := db.Callback().Query().Remove("test:fail"); err != nil {
		t.Fatalf("remove callback: %v", err)
	}
	var count int64
	if err := db.Table("preferences").Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Errorf("expected no preference to be created, got %d", count)
	}
}
