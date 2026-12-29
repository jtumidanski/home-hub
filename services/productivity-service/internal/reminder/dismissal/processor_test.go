package dismissal

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	reminder "github.com/jtumidanski/home-hub/services/productivity-service/internal/reminder"
	database "github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "failed to open test db")
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)
	require.NoError(t, db.AutoMigrate(&reminder.Entity{}))
	require.NoError(t, db.AutoMigrate(&Entity{}))
	return db
}

func TestCreate_SuccessfulDismissal(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	ctx := context.Background()

	tenantID := uuid.New()
	householdID := uuid.New()
	userID := uuid.New()

	remProc := reminder.NewProcessor(l, ctx, db)
	scheduled := time.Now().UTC().Add(1 * time.Hour)
	rem, err := remProc.Create(tenantID, householdID, "Test Reminder", "Some notes", scheduled, nil)
	require.NoError(t, err)

	dismissalProc := NewProcessor(l, ctx, db)
	m, err := dismissalProc.Create(tenantID, householdID, rem.Id(), userID)
	require.NoError(t, err)
	require.Equal(t, rem.Id(), m.ReminderID())
	require.Equal(t, tenantID, m.TenantID())
	require.Equal(t, householdID, m.HouseholdID())
	require.Equal(t, userID, m.CreatedByUserID())
	require.NotEqual(t, uuid.Nil, m.Id())
	require.False(t, m.CreatedAt().IsZero())
}

func TestCreate_NonExistentReminder_ReturnsError(t *testing.T) {
	db := setupTestDB(t)
	l, _ := test.NewNullLogger()
	ctx := context.Background()

	tenantID := uuid.New()
	householdID := uuid.New()
	userID := uuid.New()
	nonExistentReminderID := uuid.New()

	dismissalProc := NewProcessor(l, ctx, db)
	_, err := dismissalProc.Create(tenantID, householdID, nonExistentReminderID, userID)
	require.Error(t, err)
}

func TestHouseholdIsolation(t *testing.T) {
	for name, otherTenant := range map[string]bool{"H2": false, "H3": true} {
		t.Run(name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()

			tenantID, h1, userID := uuid.New(), uuid.New(), uuid.New()
			own := tenantctx.WithContext(context.Background(), tenantctx.New(tenantID, h1, userID))
			foreignTenant := tenantID
			if otherTenant {
				foreignTenant = uuid.New()
			}

			seed := reminder.NewProcessor(l, context.Background(), db)
			m, err := seed.Create(foreignTenant, uuid.New(), "Foreign", "", time.Now().UTC().Add(-time.Hour), nil)
			require.NoError(t, err)
			var before reminder.Entity
			require.NoError(t, db.Where("id = ?", m.Id()).First(&before).Error)

			_, err = NewProcessor(l, own, db).Create(tenantID, h1, m.Id(), userID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)

			var after reminder.Entity
			require.NoError(t, db.Where("id = ?", m.Id()).First(&after).Error)
			require.Equal(t, before, after)
			var rows int64
			require.NoError(t, db.Model(&Entity{}).Count(&rows).Error)
			require.Zero(t, rows)
		})
	}
}
