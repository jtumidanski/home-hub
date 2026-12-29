package apikey

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/jtumidanski/home-hub/services/auth-service/internal/user"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/auth/authtest"
	"github.com/jtumidanski/home-hub/shared/go/database"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("failed to access sql db: %v", err)
	}
	// Every connection to :memory: is its own database.
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	l, _ := test.NewNullLogger()
	database.RegisterTenantCallbacks(l, db)
	for _, m := range []func(*gorm.DB) error{user.Migration, Migration} {
		if err := m(db); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	}
	return db
}

type fixture struct {
	db      *gorm.DB
	checker *authtest.FakeChecker
	p       *Processor
	hook    *test.Hook
	grant   authtest.Call
}

// newFixture has one user who is a member of one household.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := setupTestDB(t)
	grant := authtest.Call{UserID: createUser(t, db), TenantID: uuid.New(), HouseholdID: uuid.New()}
	checker := authtest.NewFakeChecker(grant)
	l, hook := test.NewNullLogger()
	l.SetLevel(logrus.TraceLevel)
	return &fixture{db: db, checker: checker, p: NewProcessor(l, context.Background(), db, checker), hook: hook, grant: grant}
}

func createUser(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	l, _ := test.NewNullLogger()
	u, err := user.NewProcessor(l, context.Background(), db).FindOrCreate(uuid.NewString()+"@example.com", "Key User", "", "", "")
	if err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	return u.Id()
}

func (f *fixture) attrs() CreateAttrs {
	days := 90
	return CreateAttrs{Name: "Claude Code", HouseholdID: f.grant.HouseholdID, AccessLevel: auth.AccessReadWrite, ExpiresInDays: &days}
}

func (f *fixture) create(t *testing.T) (Model, string) {
	t.Helper()
	m, raw, err := f.p.Create(f.grant.UserID, f.attrs())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m, raw
}

func (f *fixture) count(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(&Entity{}).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// seed stores a key directly, bypassing the processor's checks.
func (f *fixture) seed(t *testing.T, userID uuid.UUID, createdAt time.Time, expiresAt, revokedAt *time.Time) uuid.UUID {
	t.Helper()
	e := Entity{
		Id: uuid.New(), TenantId: uuid.New(), HouseholdId: uuid.New(), UserId: userID,
		Name: "seeded", KeyHash: hashKey(uuid.NewString()), KeyPrefix: "hh_00000000", AccessLevel: auth.AccessRead,
		ExpiresAt: expiresAt, RevokedAt: revokedAt, CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	if err := f.db.Create(&e).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	return e.Id
}

func TestCreate_Validation(t *testing.T) {
	days := func(n int) *int { return &n }
	for name, tc := range map[string]struct {
		edit func(a *CreateAttrs)
		want error
	}{
		"empty name":          {func(a *CreateAttrs) { a.Name = "" }, ErrInvalidName},
		"blank name":          {func(a *CreateAttrs) { a.Name = "   " }, ErrInvalidName},
		"101 runes":           {func(a *CreateAttrs) { a.Name = strings.Repeat("é", 101) }, ErrInvalidName},
		"empty access level":  {func(a *CreateAttrs) { a.AccessLevel = "" }, ErrInvalidAccessLevel},
		"other access level":  {func(a *CreateAttrs) { a.AccessLevel = "admin" }, ErrInvalidAccessLevel},
		"expiry zero":         {func(a *CreateAttrs) { a.ExpiresInDays = days(0) }, ErrInvalidExpiry},
		"expiry seven":        {func(a *CreateAttrs) { a.ExpiresInDays = days(7) }, ErrInvalidExpiry},
		"expiry negative":     {func(a *CreateAttrs) { a.ExpiresInDays = days(-1) }, ErrInvalidExpiry},
		"no household":        {func(a *CreateAttrs) { a.HouseholdID = uuid.Nil }, ErrNotMember},
		"100 runes":           {func(a *CreateAttrs) { a.Name = strings.Repeat("é", 100) }, nil},
		"one rune":            {func(a *CreateAttrs) { a.Name = "a" }, nil},
		"read access":         {func(a *CreateAttrs) { a.AccessLevel = auth.AccessRead }, nil},
		"expiry 30":           {func(a *CreateAttrs) { a.ExpiresInDays = days(30) }, nil},
		"expiry 90":           {func(a *CreateAttrs) { a.ExpiresInDays = days(90) }, nil},
		"expiry 365":          {func(a *CreateAttrs) { a.ExpiresInDays = days(365) }, nil},
		"expiry never":        {func(a *CreateAttrs) { a.ExpiresInDays = nil }, nil},
		"name padded to trim": {func(a *CreateAttrs) { a.Name = "  " + strings.Repeat("a", 100) + "  " }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			a := f.attrs()
			tc.edit(&a)

			m, _, err := f.p.Create(f.grant.UserID, a)

			if tc.want != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("err %v, want %v", err, tc.want)
				}
				if f.count(t) != 0 || len(f.checker.Calls()) != 0 {
					t.Error("expected no row and no membership check")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if m.Name() != strings.TrimSpace(a.Name) || m.AccessLevel() != a.AccessLevel {
				t.Errorf("stored name %q level %q", m.Name(), m.AccessLevel())
			}
			if a.ExpiresInDays == nil {
				if m.ExpiresAt() != nil {
					t.Errorf("expiresAt %v, want nil", m.ExpiresAt())
				}
				return
			}
			want := m.CreatedAt().Add(time.Duration(*a.ExpiresInDays) * 24 * time.Hour)
			if m.ExpiresAt() == nil || !m.ExpiresAt().Equal(want) {
				t.Errorf("expiresAt %v, want %v", m.ExpiresAt(), want)
			}
		})
	}
}

func TestCreate_Membership(t *testing.T) {
	t.Run("tenant comes from the checker", func(t *testing.T) {
		f := newFixture(t)
		m, _ := f.create(t)
		want := authtest.Call{UserID: f.grant.UserID, HouseholdID: f.grant.HouseholdID}
		if calls := f.checker.Calls(); len(calls) != 1 || calls[0] != want {
			t.Errorf("calls %+v, want %+v", calls, want)
		}
		if m.TenantId() != f.grant.TenantID || m.HouseholdId() != f.grant.HouseholdID || m.UserId() != f.grant.UserID {
			t.Errorf("stored tenant %s household %s user %s", m.TenantId(), m.HouseholdId(), m.UserId())
		}
	})

	t.Run("not a member", func(t *testing.T) {
		f := newFixture(t)
		a := f.attrs()
		a.HouseholdID = uuid.New()
		if _, _, err := f.p.Create(f.grant.UserID, a); !errors.Is(err, ErrNotMember) {
			t.Errorf("err %v, want ErrNotMember", err)
		}
		if f.count(t) != 0 {
			t.Error("expected no row")
		}
	})

	t.Run("checker error", func(t *testing.T) {
		f := newFixture(t)
		f.checker.FailWith(errors.New("boom"))
		if _, _, err := f.p.Create(f.grant.UserID, f.attrs()); !errors.Is(err, ErrMembershipUnavailable) {
			t.Errorf("err %v, want ErrMembershipUnavailable", err)
		}
		if f.count(t) != 0 {
			t.Error("expected no row")
		}
	})

	t.Run("allowed without a tenant", func(t *testing.T) {
		f := newFixture(t)
		userID := createUser(t, f.db)
		checker := authtest.NewFakeChecker(authtest.Call{UserID: userID, HouseholdID: f.grant.HouseholdID})
		l, _ := test.NewNullLogger()
		p := NewProcessor(l, context.Background(), f.db, checker)
		if _, _, err := p.Create(userID, f.attrs()); !errors.Is(err, ErrMembershipUnavailable) {
			t.Errorf("err %v, want ErrMembershipUnavailable", err)
		}
	})

	t.Run("unknown user", func(t *testing.T) {
		f := newFixture(t)
		ghost := authtest.Call{UserID: uuid.New(), TenantID: uuid.New(), HouseholdID: f.grant.HouseholdID}
		l, _ := test.NewNullLogger()
		p := NewProcessor(l, context.Background(), f.db, authtest.NewFakeChecker(ghost))
		if _, _, err := p.Create(ghost.UserID, f.attrs()); !errors.Is(err, ErrNotMember) {
			t.Errorf("err %v, want ErrNotMember", err)
		}
	})
}

func TestCreate_StoresOnlyTheHash(t *testing.T) {
	f := newFixture(t)
	var sqlLog bytes.Buffer
	f.db.Logger = logger.New(log.New(&sqlLog, "", 0), logger.Config{LogLevel: logger.Info})

	_, raw := f.create(t)

	if !validFormat(raw) {
		t.Fatal("raw key has the wrong format")
	}
	var row map[string]any
	if err := f.db.Table("api_keys").Take(&row).Error; err != nil {
		t.Fatalf("read row: %v", err)
	}
	sum := sha256.Sum256([]byte(raw))
	if row["key_hash"] != hex.EncodeToString(sum[:]) {
		t.Error("key_hash is not the SHA-256 hex of the key")
	}
	if row["key_prefix"] != raw[:11] {
		t.Errorf("key_prefix %v, want the first 11 characters", row["key_prefix"])
	}
	secret := raw[3:]
	for col, v := range row {
		if strings.Contains(fmt.Sprint(v), secret) {
			t.Errorf("column %s holds the raw key", col)
		}
	}
	for _, e := range f.hook.AllEntries() {
		if s, err := e.String(); err != nil || strings.Contains(s, secret) {
			t.Error("a log entry holds the raw key")
		}
	}
	if sqlLog.Len() == 0 || strings.Contains(sqlLog.String(), secret) {
		t.Error("SQL log is empty or holds the raw key")
	}
}

func TestCreate_Limit(t *testing.T) {
	now := time.Now().UTC()
	past := now.Add(-time.Hour)

	t.Run("twenty active keys", func(t *testing.T) {
		f := newFixture(t)
		for range 20 {
			f.seed(t, f.grant.UserID, now, nil, nil)
		}
		if _, _, err := f.p.Create(f.grant.UserID, f.attrs()); !errors.Is(err, ErrKeyLimit) {
			t.Errorf("err %v, want ErrKeyLimit", err)
		}
		if n := f.count(t); n != 20 {
			t.Errorf("%d rows, want 20", n)
		}
	})

	t.Run("expired, revoked and other users' keys do not count", func(t *testing.T) {
		f := newFixture(t)
		other := createUser(t, f.db)
		future := now.Add(time.Hour)
		for range 19 {
			f.seed(t, f.grant.UserID, now, &future, nil)
		}
		for range 5 {
			f.seed(t, f.grant.UserID, past, &past, nil)
			f.seed(t, f.grant.UserID, past, nil, &past)
			f.seed(t, other, now, nil, nil)
		}
		f.create(t)
		if _, _, err := f.p.Create(f.grant.UserID, f.attrs()); !errors.Is(err, ErrKeyLimit) {
			t.Errorf("err %v, want ErrKeyLimit", err)
		}
	})
}

func TestCreate_ConcurrentLimit(t *testing.T) {
	f := newFixture(t)
	sqlDB, err := f.db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	for range 19 {
		f.seed(t, f.grant.UserID, time.Now().UTC(), nil, nil)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for range 10 {
		wg.Go(func() {
			_, _, err := f.p.Create(f.grant.UserID, f.attrs())
			errs <- err
		})
	}
	wg.Wait()
	close(errs)

	succeeded := 0
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, ErrKeyLimit):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if succeeded != 1 {
		t.Errorf("%d succeeded, want 1", succeeded)
	}
	if n := f.count(t); n != 20 {
		t.Errorf("%d rows, want 20", n)
	}
}

func TestListByUser(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC()
	past := now.Add(-time.Minute)
	oldest := f.seed(t, f.grant.UserID, now.Add(-3*time.Hour), &past, nil)
	middle := f.seed(t, f.grant.UserID, now.Add(-2*time.Hour), nil, &past)
	newest := f.seed(t, f.grant.UserID, now.Add(-time.Hour), nil, nil)
	f.seed(t, createUser(t, f.db), now, nil, nil)

	got, err := f.p.ListByUser(f.grant.UserID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []uuid.UUID{newest, middle, oldest}
	if len(got) != len(want) {
		t.Fatalf("%d keys, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Id() != want[i] {
			t.Errorf("position %d: %s, want %s", i, got[i].Id(), want[i])
		}
	}
}

func TestRevoke(t *testing.T) {
	f := newFixture(t)
	m, _ := f.create(t)
	revokedAt := func() *time.Time {
		t.Helper()
		keys, err := f.p.ListByUser(f.grant.UserID)
		if err != nil || len(keys) != 1 {
			t.Fatalf("list: %d keys, err %v", len(keys), err)
		}
		return keys[0].RevokedAt()
	}

	if err := f.p.Revoke(m.Id(), createUser(t, f.db)); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user: err %v, want ErrNotFound", err)
	}
	if revokedAt() != nil {
		t.Fatal("another user revoked the key")
	}
	if err := f.p.Revoke(uuid.New(), f.grant.UserID); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown key: err %v, want ErrNotFound", err)
	}

	if err := f.p.Revoke(m.Id(), f.grant.UserID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	first := revokedAt()
	if first == nil {
		t.Fatal("revoked_at not set")
	}
	time.Sleep(5 * time.Millisecond)
	if err := f.p.Revoke(m.Id(), f.grant.UserID); err != nil {
		t.Fatalf("second revoke: %v", err)
	}
	if second := revokedAt(); second == nil || !second.Equal(*first) {
		t.Errorf("revoked_at changed from %v to %v", first, second)
	}
}
