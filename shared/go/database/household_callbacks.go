package database

import (
	"context"
	"reflect"
	"sync"

	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

// hasHouseholdIDCache memoizes hasHouseholdIDField. Keyed by reflect.Type.
var hasHouseholdIDCache sync.Map

type skipHouseholdFilterKey struct{}

// WithoutHouseholdFilter returns a context that bypasses automatic household
// filtering while keeping tenant filtering. Use it for background work and for
// deliberate tenant-wide operations. WithoutTenantFilter bypasses both filters.
func WithoutHouseholdFilter(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipHouseholdFilterKey{}, true)
}

func shouldSkipHouseholdFilter(ctx context.Context) bool {
	skip, _ := ctx.Value(skipHouseholdFilterKey{}).(bool)
	return skip || shouldSkipTenantFilter(ctx)
}

// WithHouseholdFilter makes Connect register the household callbacks, so that
// entities with a household_id column are restricted to the household of the
// tenant in the context. See RegisterHouseholdCallbacks for what is filtered
// and when to opt out.
func WithHouseholdFilter() Option {
	return func(o *connectOptions) {
		o.householdFilter = true
	}
}

// RegisterHouseholdCallbacks registers GORM callbacks that add
// household_id = ? on Query, Update and Delete for entities that have a
// HouseholdId field, when the context carries a tenant. A tenant without a
// household matches no rows.
//
// Background work and deliberate tenant-wide operations must opt out with
// WithoutHouseholdFilter or WithoutTenantFilter.
//
// Not filtered: Create (including the insert Save falls back to when its update
// matches no row), Row, Rows and Scan, db.Raw, db.Exec, and db.Table(...) with
// a non-entity destination. Those callers must constrain household_id
// themselves.
func RegisterHouseholdCallbacks(l logrus.FieldLogger, db *gorm.DB) {
	registerFilterCallbacks(l, db, "household", func(db *gorm.DB) {
		ctx := db.Statement.Context
		if ctx == nil || shouldSkipHouseholdFilter(ctx) {
			return
		}
		if !hasHouseholdIDField(db) {
			return
		}
		t, ok := tenant.FromContext(ctx)
		if !ok {
			return
		}
		db.Statement.Where(clause.Eq{
			Column: clause.Column{Table: clause.CurrentTable, Name: "household_id"},
			Value:  t.HouseholdId(),
		})
	})
}

func hasHouseholdIDField(db *gorm.DB) bool {
	t, ok := statementStructType(db)
	if !ok {
		return false
	}

	if cached, ok := hasHouseholdIDCache.Load(t); ok {
		return cached.(bool)
	}

	result := structHasHouseholdID(t, map[reflect.Type]bool{})
	hasHouseholdIDCache.Store(t, result)
	return result
}

// structHasHouseholdID looks at the fields of t and of its anonymous embedded
// structs. visited stops recursion on self-embedding pointer types.
func structHasHouseholdID(t reflect.Type, visited map[reflect.Type]bool) bool {
	if visited[t] {
		return false
	}
	visited[t] = true

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Name == "HouseholdId" || schema.ParseTagSetting(field.Tag.Get("gorm"), ";")["COLUMN"] == "household_id" {
			return true
		}
		if !field.Anonymous {
			continue
		}
		embedded := field.Type
		if embedded.Kind() == reflect.Pointer {
			embedded = embedded.Elem()
		}
		if embedded.Kind() == reflect.Struct && structHasHouseholdID(embedded, visited) {
			return true
		}
	}
	return false
}
