package restoration

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/productivity-service/internal/task"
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
	require.NoError(t, db.AutoMigrate(&task.Entity{}))
	require.NoError(t, db.AutoMigrate(&Entity{}))
	return db
}

func TestRestorationProcessor_Create(t *testing.T) {
	tenantID := uuid.New()
	householdID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name        string
		setup       func(t *testing.T, db *gorm.DB) uuid.UUID
		wantErr     bool
		checkErr    func(t *testing.T, err error)
		checkResult func(t *testing.T, m Model)
	}{
		{
			name: "successful restoration of a soft-deleted task",
			setup: func(t *testing.T, db *gorm.DB) uuid.UUID {
				l, _ := test.NewNullLogger()
				taskProc := task.NewProcessor(l, context.Background(), db)
				m, err := taskProc.Create(tenantID, householdID, "Restore Me", "", nil, false, nil)
				require.NoError(t, err)
				err = taskProc.Delete(m.Id())
				require.NoError(t, err)
				return m.Id()
			},
			wantErr: false,
			checkResult: func(t *testing.T, m Model) {
				require.NotEqual(t, uuid.Nil, m.Id())
				require.Equal(t, tenantID, m.TenantID())
				require.Equal(t, householdID, m.HouseholdID())
				require.Equal(t, userID, m.CreatedByUserID())
				require.False(t, m.CreatedAt().IsZero())
			},
		},
		{
			name: "restoration of non-existent task returns error",
			setup: func(t *testing.T, db *gorm.DB) uuid.UUID {
				return uuid.New()
			},
			wantErr: true,
			checkErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, task.ErrNotFound)
			},
		},
		{
			name: "restoration of non-deleted task returns ErrNotDeleted",
			setup: func(t *testing.T, db *gorm.DB) uuid.UUID {
				l, _ := test.NewNullLogger()
				taskProc := task.NewProcessor(l, context.Background(), db)
				m, err := taskProc.Create(tenantID, householdID, "Not Deleted", "", nil, false, nil)
				require.NoError(t, err)
				return m.Id()
			},
			wantErr: true,
			checkErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, task.ErrNotDeleted)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupTestDB(t)
			l, _ := test.NewNullLogger()
			taskID := tt.setup(t, db)

			p := NewProcessor(l, context.Background(), db)
			result, err := p.Create(tenantID, householdID, taskID, userID)

			if tt.wantErr {
				require.Error(t, err)
				if tt.checkErr != nil {
					tt.checkErr(t, err)
				}
			} else {
				require.NoError(t, err)
				if tt.checkResult != nil {
					tt.checkResult(t, result)
				}
			}
		})
	}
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

			seed := task.NewProcessor(l, context.Background(), db)
			m, err := seed.Create(foreignTenant, uuid.New(), "Foreign", "", nil, false, nil)
			require.NoError(t, err)
			require.NoError(t, seed.Delete(m.Id()))

			_, err = NewProcessor(l, own, db).Create(tenantID, h1, m.Id(), userID)
			require.ErrorIs(t, err, task.ErrNotFound)

			after, err := seed.ByIDProvider(m.Id())()
			require.NoError(t, err)
			require.True(t, after.IsDeleted())
			var rows int64
			require.NoError(t, db.Model(&Entity{}).Count(&rows).Error)
			require.Zero(t, rows)
		})
	}
}
