package poller

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/package-service/internal/carrier"
	"github.com/jtumidanski/home-hub/services/package-service/internal/tracking"
	"github.com/jtumidanski/home-hub/services/package-service/internal/trackingevent"
	"github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

type recordingCarrier struct{ calls []string }

func (c *recordingCarrier) Name() string { return tracking.CarrierUPS }

func (c *recordingCarrier) Track(_ context.Context, trackingNumber string) (carrier.TrackingResult, error) {
	c.calls = append(c.calls, trackingNumber)
	return carrier.TrackingResult{Found: true, Status: tracking.StatusInTransit}, nil
}

// pollerFixture holds one package each in H1 and H2 of tenant T and in H3 of
// tenant U. ctx carries H1, so only the filter opt-out can reveal the others.
func pollerFixture(t *testing.T) (*gorm.DB, context.Context) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	database.RegisterHouseholdCallbacks(l, db)
	require.NoError(t, db.AutoMigrate(&tracking.Entity{}, &trackingevent.Entity{}))

	tenantT, h1 := uuid.New(), uuid.New()
	old := time.Now().UTC().Add(-30 * 24 * time.Hour)
	for number, scope := range map[string][2]uuid.UUID{
		"H1": {tenantT, h1},
		"H2": {tenantT, uuid.New()},
		"H3": {uuid.New(), uuid.New()},
	} {
		require.NoError(t, db.Create(&tracking.Entity{
			Id: uuid.New(), TenantId: scope[0], HouseholdId: scope[1], UserId: uuid.New(),
			TrackingNumber: number, Carrier: tracking.CarrierUPS, Status: tracking.StatusPreTransit,
			LastStatusChangeAt: &old, CreatedAt: old, UpdatedAt: old,
		}).Error)
	}
	return db, tenantctx.WithContext(context.Background(), tenantctx.New(tenantT, h1, uuid.New()))
}

func statuses(t *testing.T, db *gorm.DB) map[string]string {
	t.Helper()
	var rows []tracking.Entity
	require.NoError(t, db.Find(&rows).Error)
	out := map[string]string{}
	for _, r := range rows {
		out[r.TrackingNumber] = r.Status
	}
	return out
}

func allWith(status string) map[string]string {
	return map[string]string{"H1": status, "H2": status, "H3": status}
}

func TestPollersSeeAllHouseholds(t *testing.T) {
	l, _ := test.NewNullLogger()

	t.Run("poll", func(t *testing.T) {
		db, ctx := pollerFixture(t)
		fc := &recordingCarrier{}
		registry := carrier.NewRegistry()
		registry.Register(fc)

		NewEngine(db, registry, 25, l).pollDue(ctx, time.Hour, time.Minute)

		require.ElementsMatch(t, []string{"H1", "H2", "H3"}, fc.calls)
		require.Equal(t, allWith(tracking.StatusInTransit), statuses(t, db))
	})

	t.Run("stale mark", func(t *testing.T) {
		db, ctx := pollerFixture(t)

		NewEngine(db, carrier.NewRegistry(), 25, l).runStaleMark(ctx, 14)

		require.Equal(t, allWith(tracking.StatusStale), statuses(t, db))
	})
}
