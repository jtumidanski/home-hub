package database

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"

	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

const (
	tenantClause    = "tenant_id = ?"
	householdClause = "`things`.`household_id` = ?"
)

type thing struct {
	Id          uuid.UUID
	TenantId    uuid.UUID
	HouseholdId uuid.UUID
	Name        string
}

func (thing) TableName() string { return "things" }

type tenantThing struct {
	Id       uuid.UUID
	TenantId uuid.UUID
	Name     string
}

type thingWithExtra struct {
	thing
	Extra string
}

// Base has no TableName: GORM would call a promoted one on the nil pointer.
type Base struct {
	Id          uuid.UUID
	HouseholdId uuid.UUID
}

type thingWithExtraPointer struct {
	*Base
	Extra string
}

type taggedThing struct {
	Id    uuid.UUID
	Owner uuid.UUID `gorm:"column:household_id"`
}

func (taggedThing) TableName() string { return "things" }

type indexedThing struct {
	Id    uuid.UUID
	Other uuid.UUID `gorm:"index:idx_things_household_id"`
}

func dryRunDB(t *testing.T, household bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	l := logrus.New()
	RegisterTenantCallbacks(l, db)
	if household {
		RegisterHouseholdCallbacks(l, db)
	}
	return db
}

func tenantContext(householdId uuid.UUID) context.Context {
	return tenant.WithContext(context.Background(), tenant.New(uuid.New(), householdId, uuid.New()))
}

func hasVar(tx *gorm.DB, want uuid.UUID) bool {
	for _, v := range tx.Statement.Vars {
		if id, ok := v.(uuid.UUID); ok && id == want {
			return true
		}
	}
	return false
}

func assertClauses(t *testing.T, tx *gorm.DB, wantTenant, wantHousehold bool) {
	t.Helper()
	if tx.Error != nil {
		t.Fatalf("unexpected error: %v", tx.Error)
	}
	sql := tx.Statement.SQL.String()
	if sql == "" {
		t.Fatal("no SQL generated")
	}
	if got := strings.Contains(sql, tenantClause); got != wantTenant {
		t.Errorf("tenant clause present = %v, want %v: %s", got, wantTenant, sql)
	}
	if got := strings.Contains(sql, "household_id"); got != wantHousehold {
		t.Errorf("household clause present = %v, want %v: %s", got, wantHousehold, sql)
	}
}

var operations = map[string]func(db *gorm.DB) *gorm.DB{
	"query":  func(db *gorm.DB) *gorm.DB { return db.Find(&[]thing{}) },
	"first":  func(db *gorm.DB) *gorm.DB { return db.First(&thing{}) },
	"count":  func(db *gorm.DB) *gorm.DB { var n int64; return db.Model(&thing{}).Count(&n) },
	"update": func(db *gorm.DB) *gorm.DB { return db.Model(&thing{}).Where("id = ?", 1).Update("name", "x") },
	"delete": func(db *gorm.DB) *gorm.DB { return db.Where("id = ?", 1).Delete(&thing{}) },
}

func TestHouseholdFilterAppliesToQueryUpdateDelete(t *testing.T) {
	household := uuid.New()
	for name, op := range operations {
		t.Run(name, func(t *testing.T) {
			tx := op(dryRunDB(t, true).WithContext(tenantContext(household)))
			assertClauses(t, tx, true, true)
			if sql := tx.Statement.SQL.String(); !strings.Contains(sql, householdClause) {
				t.Errorf("missing qualified household clause: %s", sql)
			}
			if !hasVar(tx, household) {
				t.Errorf("household not bound: %v", tx.Statement.Vars)
			}
		})
	}
}

func TestHouseholdFilterQualifiesWithMainTableInJoins(t *testing.T) {
	household := uuid.New()
	db := dryRunDB(t, true).WithContext(tenantContext(household))
	tx := db.Model(&thing{}).
		Joins("JOIN others ON others.thing_id = things.id").
		Find(&[]thingWithExtra{})
	assertClauses(t, tx, true, true)
	if sql := tx.Statement.SQL.String(); !strings.Contains(sql, householdClause) {
		t.Errorf("missing qualified household clause: %s", sql)
	}
	if !hasVar(tx, household) {
		t.Errorf("household not bound: %v", tx.Statement.Vars)
	}
}

func TestHouseholdFilterSeesEmbeddedAndTaggedFields(t *testing.T) {
	cases := map[string]any{
		"embedded":         &[]thingWithExtra{},
		"embedded pointer": &[]*thingWithExtraPointer{},
		"column tag":       &[]taggedThing{},
	}
	for name, dest := range cases {
		t.Run(name, func(t *testing.T) {
			tx := dryRunDB(t, true).WithContext(tenantContext(uuid.New())).Table("things").Find(dest)
			if sql := tx.Statement.SQL.String(); !strings.Contains(sql, householdClause) {
				t.Errorf("missing household clause: %s", sql)
			}
		})
	}
}

func TestHouseholdFilterSkipsEntitiesWithoutHousehold(t *testing.T) {
	db := dryRunDB(t, true).WithContext(tenantContext(uuid.New()))
	assertClauses(t, db.Find(&[]tenantThing{}), true, false)
	assertClauses(t, db.Find(&[]indexedThing{}), false, false)
}

func TestHouseholdFilterOptOuts(t *testing.T) {
	ctx := tenantContext(uuid.New())
	for name, op := range operations {
		t.Run(name, func(t *testing.T) {
			db := dryRunDB(t, true)
			assertClauses(t, op(db.WithContext(WithoutHouseholdFilter(ctx))), true, false)
			assertClauses(t, op(db.WithContext(WithoutTenantFilter(ctx))), false, false)
		})
	}
}

func TestHouseholdFilterWithoutTenantInContext(t *testing.T) {
	for name, op := range operations {
		t.Run(name, func(t *testing.T) {
			assertClauses(t, op(dryRunDB(t, true).WithContext(context.Background())), false, false)
		})
	}
}

func TestHouseholdFilterNilHouseholdMatchesNothing(t *testing.T) {
	tx := dryRunDB(t, true).WithContext(tenantContext(uuid.Nil)).Find(&[]thing{})
	assertClauses(t, tx, true, true)
	if !hasVar(tx, uuid.Nil) {
		t.Errorf("nil household not bound: %v", tx.Statement.Vars)
	}
}

func TestHouseholdFilterParenthesizesCallerOr(t *testing.T) {
	db := dryRunDB(t, true).WithContext(tenantContext(uuid.New()))
	tx := db.Where("name = ? OR id = ?", "a", 1).Find(&[]thing{})
	assertClauses(t, tx, true, true)
	if sql := tx.Statement.SQL.String(); !strings.Contains(sql, "(name = ? OR id = ?) AND ") {
		t.Errorf("caller OR not parenthesized: %s", sql)
	}
}

func TestHouseholdFilterIsOptIn(t *testing.T) {
	db := dryRunDB(t, false).WithContext(tenantContext(uuid.New()))
	for name, op := range operations {
		t.Run(name, func(t *testing.T) {
			assertClauses(t, op(db.Session(&gorm.Session{})), true, false)
		})
	}
}

func TestWithHouseholdFilterOption(t *testing.T) {
	o := &connectOptions{}
	WithHouseholdFilter()(o)
	if !o.householdFilter {
		t.Error("option did not enable the household filter")
	}
}
