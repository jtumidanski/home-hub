package access_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/access"
	"github.com/jtumidanski/home-hub/services/account-service/internal/household"
	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/database"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	l, _ := logtest.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	for _, migrate := range []func(*gorm.DB) error{household.Migration, membership.Migration} {
		if err := migrate(db); err != nil {
			t.Fatalf("failed to migrate: %v", err)
		}
	}
	return db
}

func createHousehold(t *testing.T, db *gorm.DB, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	e := household.Entity{Id: uuid.New(), TenantId: tenantID, Name: "Home", Timezone: "UTC", Units: "metric"}
	if err := db.Create(&e).Error; err != nil {
		t.Fatalf("failed to create household: %v", err)
	}
	return e.Id
}

func createMembership(t *testing.T, db *gorm.DB, id, tenantID, householdID, userID uuid.UUID, role string, createdAt time.Time) {
	t.Helper()
	e := membership.Entity{Id: id, TenantId: tenantID, HouseholdId: householdID, UserId: userID, Role: role, CreatedAt: createdAt}
	if err := db.Create(&e).Error; err != nil {
		t.Fatalf("failed to create membership: %v", err)
	}
}

type fixture struct {
	db *gorm.DB
	// user is an owner of household in tenant.
	user, tenant, household uuid.UUID
	// otherTenant holds otherHousehold, which user does not belong to.
	otherTenant, otherHousehold uuid.UUID
	// mismatched has one membership whose tenant is otherTenant while its
	// household belongs to tenant.
	mismatched, mismatchedHousehold uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{
		db:          setupTestDB(t),
		user:        uuid.New(),
		tenant:      uuid.New(),
		otherTenant: uuid.New(),
		mismatched:  uuid.New(),
	}
	f.household = createHousehold(t, f.db, f.tenant)
	f.otherHousehold = createHousehold(t, f.db, f.otherTenant)
	f.mismatchedHousehold = createHousehold(t, f.db, f.tenant)
	createMembership(t, f.db, uuid.New(), f.tenant, f.household, f.user, access.RoleOwner, time.Now())
	createMembership(t, f.db, uuid.New(), f.otherTenant, f.mismatchedHousehold, f.mismatched, access.RoleOwner, time.Now())
	return f
}

type checkCase struct {
	name                    string
	user, tenant, household uuid.UUID
	want                    sharedauth.Access
}

func checkCases(f fixture) []checkCase {
	full := sharedauth.Access{Allowed: true, TenantID: f.tenant, HouseholdID: f.household, Role: "owner"}
	denied := sharedauth.Access{}
	return []checkCase{
		{"household only", f.user, uuid.Nil, f.household, full},
		{"household and matching tenant", f.user, f.tenant, f.household, full},
		{"household and other tenant", f.user, f.otherTenant, f.household, denied},
		{"tenant only", f.user, f.tenant, uuid.Nil, sharedauth.Access{Allowed: true, TenantID: f.tenant}},
		{"non-member household", f.user, uuid.Nil, f.otherHousehold, denied},
		{"non-member tenant", f.user, f.otherTenant, uuid.Nil, denied},
		{"non-member user", uuid.New(), f.tenant, f.household, denied},
		{"unknown household", f.user, f.tenant, uuid.New(), denied},
		{"unknown tenant", f.user, uuid.New(), uuid.Nil, denied},
		{"both ids nil", f.user, uuid.Nil, uuid.Nil, denied},
		{"mismatched membership, household only", f.mismatched, uuid.Nil, f.mismatchedHousehold, denied},
		{"mismatched membership, household tenant", f.mismatched, f.tenant, f.mismatchedHousehold, denied},
		{"mismatched membership, membership tenant", f.mismatched, f.otherTenant, f.mismatchedHousehold, denied},
		{"mismatched membership, household tenant only", f.mismatched, f.tenant, uuid.Nil, denied},
		{"mismatched membership, membership tenant only", f.mismatched, f.otherTenant, uuid.Nil, denied},
	}
}

func runCheckCases(t *testing.T, ctx context.Context, f fixture) {
	t.Helper()
	c := access.NewChecker(f.db)
	for _, tc := range checkCases(f) {
		t.Run(tc.name, func(t *testing.T) {
			got, err := c.Check(ctx, tc.user, tc.tenant, tc.household)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("Check = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	f := newFixture(t)
	runCheckCases(t, context.Background(), f)

	memberships, err := access.NewChecker(f.db).Memberships(context.Background(), f.mismatched)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(memberships) != 0 {
		t.Errorf("mismatched membership listed: %+v", memberships)
	}
}

func TestCheck_IgnoresAmbientTenant(t *testing.T) {
	f := newFixture(t)
	ctx := tenantctx.WithContext(context.Background(), tenantctx.New(uuid.New(), uuid.New(), uuid.New()))
	runCheckCases(t, ctx, f)

	memberships, err := access.NewChecker(f.db).Memberships(ctx, f.user)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(memberships) != 1 {
		t.Errorf("memberships = %+v, want one", memberships)
	}
}

func TestCheck_DatabaseError(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Migrator().DropTable(&household.Entity{}); err != nil {
		t.Fatalf("failed to drop table: %v", err)
	}
	got, err := access.NewChecker(f.db).Check(context.Background(), f.user, f.tenant, f.household)
	if err == nil {
		t.Fatal("expected an error")
	}
	if got.Allowed {
		t.Error("allowed despite the error")
	}
}

func TestMemberships_CreationOrder(t *testing.T) {
	db := setupTestDB(t)
	user := uuid.New()
	tenantA, tenantB := uuid.New(), uuid.New()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	later := access.Membership{TenantID: tenantA, HouseholdID: createHousehold(t, db, tenantA), Role: "viewer"}
	tiedSecond := access.Membership{TenantID: tenantB, HouseholdID: createHousehold(t, db, tenantB), Role: "editor"}
	tiedFirst := access.Membership{TenantID: tenantA, HouseholdID: createHousehold(t, db, tenantA), Role: "admin"}

	insert := func(id string, m access.Membership, at time.Time) {
		createMembership(t, db, uuid.MustParse(id), m.TenantID, m.HouseholdID, user, m.Role, at)
	}
	insert("00000000-0000-0000-0000-000000000001", later, base.Add(time.Hour))
	insert("00000000-0000-0000-0000-000000000003", tiedSecond, base)
	insert("00000000-0000-0000-0000-000000000002", tiedFirst, base)

	got, err := access.NewChecker(db).Memberships(context.Background(), user)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []access.Membership{tiedFirst, tiedSecond, later}
	if !slices.Equal(got, want) {
		t.Errorf("Memberships = %+v, want %+v", got, want)
	}
}

func TestIsPrivileged(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "editor": false, "viewer": false, "": false} {
		if got := access.IsPrivileged(role); got != want {
			t.Errorf("IsPrivileged(%q) = %v, want %v", role, got, want)
		}
	}
}
