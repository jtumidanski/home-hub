package reminder

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)
	require.NoError(t, db.AutoMigrate(&Entity{}))
	return db
}

func newTestProcessor(t *testing.T, db *gorm.DB) *Processor {
	t.Helper()
	l, _ := test.NewNullLogger()
	return NewProcessor(l, context.Background(), db)
}

func TestCreate(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	scheduled := time.Now().UTC().Add(1 * time.Hour)
	ownerID := uuid.New()
	m, err := p.Create(uuid.New(), uuid.New(), "Test Reminder", "Notes", scheduled, &ownerID)
	require.NoError(t, err)
	require.Equal(t, "Test Reminder", m.Title())
	require.Equal(t, "Notes", m.Notes())
	require.Equal(t, &ownerID, m.OwnerUserID())
}

func TestIsActive(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	tests := []struct {
		name         string
		scheduledFor time.Time
		expectActive bool
	}{
		{"future reminder not active", time.Now().UTC().Add(1 * time.Hour), false},
		{"past reminder is active", time.Now().UTC().Add(-1 * time.Hour), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := p.Create(uuid.New(), uuid.New(), tc.name, "", tc.scheduledFor, nil)
			require.NoError(t, err)
			require.Equal(t, tc.expectActive, m.IsActive())
		})
	}
}

func TestSnooze(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	tests := []struct {
		name            string
		durationMinutes int
		expectError     bool
	}{
		{"valid 10 minutes", 10, false},
		{"valid 30 minutes", 30, false},
		{"valid 60 minutes", 60, false},
		{"invalid 15 minutes", 15, true},
		{"invalid 0 minutes", 0, true},
		{"invalid 45 minutes", 45, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			past := time.Now().UTC().Add(-1 * time.Hour)
			m, err := p.Create(uuid.New(), uuid.New(), tc.name, "", past, nil)
			require.NoError(t, err)

			snoozedUntil, err := p.Snooze(m.Id(), tc.durationMinutes)
			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.True(t, snoozedUntil.After(time.Now().UTC()))
			}
		})
	}
}

func TestDismiss(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	past := time.Now().UTC().Add(-1 * time.Hour)
	m, err := p.Create(uuid.New(), uuid.New(), "Dismiss Me", "", past, nil)
	require.NoError(t, err)
	require.True(t, m.IsActive())

	require.NoError(t, p.Dismiss(m.Id()))

	dismissed, err := p.ByIDProvider(m.Id())()
	require.NoError(t, err)
	require.False(t, dismissed.IsActive())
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
			foreignHousehold := uuid.New()

			seed := newTestProcessor(t, db)
			now := time.Now().UTC()
			due, err := seed.Create(foreignTenant, foreignHousehold, "Due", "", now.Add(-48*time.Hour), nil)
			require.NoError(t, err)
			_, err = seed.Create(foreignTenant, foreignHousehold, "Upcoming", "", now.Add(48*time.Hour), nil)
			require.NoError(t, err)
			snoozed, err := seed.Create(foreignTenant, foreignHousehold, "Snoozed", "", now.Add(-48*time.Hour), nil)
			require.NoError(t, err)
			require.NoError(t, db.Model(&Entity{}).Where("id = ?", snoozed.Id()).Update("last_snoozed_until", now.Add(48*time.Hour)).Error)

			snapshot := func() []Entity {
				var rows []Entity
				require.NoError(t, db.Order("title").Find(&rows).Error)
				return rows
			}
			before := snapshot()

			p := NewProcessor(l, own, db)
			_, err = p.ByIDProvider(due.Id())()
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = p.Update(due.Id(), "Hijacked", "", now, nil)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.ErrorIs(t, p.Delete(due.Id()), gorm.ErrRecordNotFound)
			require.ErrorIs(t, p.Dismiss(due.Id()), gorm.ErrRecordNotFound)
			_, err = p.Snooze(due.Id(), 10)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)

			all, err := p.AllProvider()()
			require.NoError(t, err)
			require.Empty(t, all)

			for _, count := range []func() (int64, error){p.DueNowCount, p.UpcomingCount, p.SnoozedCount} {
				n, err := count()
				require.NoError(t, err)
				require.Zero(t, n)
			}

			require.Equal(t, before, snapshot())
		})
	}
}
