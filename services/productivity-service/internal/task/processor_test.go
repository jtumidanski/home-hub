package task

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

	ownerID := uuid.New()
	m, err := p.Create(uuid.New(), uuid.New(), "Test Task", "Some notes", nil, false, &ownerID)
	require.NoError(t, err)
	require.Equal(t, "Test Task", m.Title())
	require.Equal(t, "pending", m.Status())
	require.Equal(t, "Some notes", m.Notes())
	require.False(t, m.RolloverEnabled())
	require.Equal(t, &ownerID, m.OwnerUserID())
}

func TestUpdate_StatusTransitions(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)
	userID := uuid.New()

	m, err := p.Create(uuid.New(), uuid.New(), "Task", "", nil, false, nil)
	require.NoError(t, err)

	tests := []struct {
		name              string
		newStatus         string
		expectCompleted   bool
		expectCompletedAt bool
	}{
		{"complete task", "completed", true, true},
		{"reopen task", "pending", false, false},
	}

	current := m
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			updated, err := p.Update(current.Id(), "Task", "", tc.newStatus, nil, false, nil, userID)
			require.NoError(t, err)
			require.Equal(t, tc.expectCompleted, updated.IsCompleted())
			if tc.expectCompletedAt {
				require.NotNil(t, updated.CompletedAt())
			} else {
				require.Nil(t, updated.CompletedAt())
			}
			current = updated
		})
	}
}

func TestSoftDelete_And_Restore(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	m, err := p.Create(uuid.New(), uuid.New(), "Delete Me", "", nil, false, nil)
	require.NoError(t, err)

	require.NoError(t, p.Delete(m.Id()))

	deleted, err := p.ByIDProvider(m.Id())()
	require.NoError(t, err)
	require.True(t, deleted.IsDeleted())

	require.NoError(t, p.Restore(m.Id()))

	restored, err := p.ByIDProvider(m.Id())()
	require.NoError(t, err)
	require.False(t, restored.IsDeleted())
}

func TestRestore_Errors(t *testing.T) {
	db := setupTestDB(t)
	p := newTestProcessor(t, db)

	tests := []struct {
		name    string
		setup   func() uuid.UUID
		wantErr error
	}{
		{
			name: "not deleted",
			setup: func() uuid.UUID {
				m, _ := p.Create(uuid.New(), uuid.New(), "Not Deleted", "", nil, false, nil)
				return m.Id()
			},
			wantErr: ErrNotDeleted,
		},
		{
			name: "restore window expired",
			setup: func() uuid.UUID {
				m, _ := p.Create(uuid.New(), uuid.New(), "Old Delete", "", nil, false, nil)
				oldTime := time.Now().UTC().Add(-4 * 24 * time.Hour)
				db.Model(&Entity{}).Where("id = ?", m.Id()).Update("deleted_at", oldTime)
				return m.Id()
			},
			wantErr: ErrRestoreWindow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := tc.setup()
			err := p.Restore(id)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

// H2 is another household of the same tenant; H3 belongs to another tenant.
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
			yesterday := time.Now().UTC().Add(-48 * time.Hour)
			pending, err := seed.Create(foreignTenant, foreignHousehold, "Foreign pending", "", &yesterday, false, nil)
			require.NoError(t, err)
			done, err := seed.Create(foreignTenant, foreignHousehold, "Foreign done", "", nil, false, nil)
			require.NoError(t, err)
			_, err = seed.Update(done.Id(), "Foreign done", "", "completed", nil, false, nil, uuid.New())
			require.NoError(t, err)
			deleted, err := seed.Create(foreignTenant, foreignHousehold, "Foreign deleted", "", nil, false, nil)
			require.NoError(t, err)
			require.NoError(t, seed.Delete(deleted.Id()))

			snapshot := func() []Entity {
				var rows []Entity
				require.NoError(t, db.Order("title").Find(&rows).Error)
				return rows
			}
			before := snapshot()

			p := NewProcessor(l, own, db)
			_, err = p.ByIDProvider(pending.Id())()
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = p.Update(pending.Id(), "Hijacked", "", "completed", nil, false, nil, userID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.NoError(t, p.Delete(pending.Id()))
			require.ErrorIs(t, p.Restore(deleted.Id()), ErrNotFound)

			all, err := p.AllProvider(true)()
			require.NoError(t, err)
			require.Empty(t, all)
			byStatus, err := p.ByStatusProvider("pending")()
			require.NoError(t, err)
			require.Empty(t, byStatus)

			count, err := p.PendingCount()
			require.NoError(t, err)
			require.Zero(t, count)
			count, err = p.CompletedTodayCount(time.Now().UTC())
			require.NoError(t, err)
			require.Zero(t, count)
			count, err = p.OverdueCount(time.Now().UTC())
			require.NoError(t, err)
			require.Zero(t, count)

			require.Equal(t, before, snapshot())
		})
	}
}
