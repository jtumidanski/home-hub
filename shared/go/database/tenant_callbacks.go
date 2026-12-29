package database

import (
	"context"
	"reflect"
	"sync"

	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/tenant"
)

// hasTenantIDCache memoizes the result of struct introspection so the tenant
// callback does not walk reflect fields on every query. Keyed by reflect.Type.
var hasTenantIDCache sync.Map

type skipTenantFilterKey struct{}

// WithoutTenantFilter returns a context that bypasses automatic tenant filtering.
func WithoutTenantFilter(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipTenantFilterKey{}, true)
}

func shouldSkipTenantFilter(ctx context.Context) bool {
	skip, _ := ctx.Value(skipTenantFilterKey{}).(bool)
	return skip
}

// RegisterTenantCallbacks registers GORM callbacks that automatically inject
// WHERE tenant_id = ? on Query, Update, and Delete operations.
func RegisterTenantCallbacks(l *logrus.Logger, db *gorm.DB) {
	callback := func(db *gorm.DB) {
		if db.Statement.Context == nil {
			return
		}
		if shouldSkipTenantFilter(db.Statement.Context) {
			return
		}
		if !hasTenantIDField(db) {
			return
		}
		t, ok := tenant.FromContext(db.Statement.Context)
		if !ok {
			return
		}
		db.Statement.Where("tenant_id = ?", t.Id())
	}

	registerFilterCallbacks(l, db, "tenant", callback)
}

// registerFilterCallbacks registers callback as <name>:query, <name>:update and
// <name>:delete, ahead of the GORM operation it filters.
func registerFilterCallbacks(l logrus.FieldLogger, db *gorm.DB, name string, callback func(db *gorm.DB)) {
	if err := db.Callback().Query().Before("gorm:query").Register(name+":query", callback); err != nil {
		l.WithError(err).Warnf("failed to register %s query callback", name)
	}
	if err := db.Callback().Update().Before("gorm:update").Register(name+":update", callback); err != nil {
		l.WithError(err).Warnf("failed to register %s update callback", name)
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register(name+":delete", callback); err != nil {
		l.WithError(err).Warnf("failed to register %s delete callback", name)
	}
}

// statementStructType returns the struct type a statement operates on, taken
// from its Model or else its Dest, with pointers and slices unwrapped.
func statementStructType(db *gorm.DB) (reflect.Type, bool) {
	target := db.Statement.Model
	if target == nil {
		target = db.Statement.Dest
	}
	if target == nil {
		return nil, false
	}

	t := reflect.TypeOf(target)
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	return t, t.Kind() == reflect.Struct
}

func hasTenantIDField(db *gorm.DB) bool {
	t, ok := statementStructType(db)
	if !ok {
		return false
	}

	if cached, ok := hasTenantIDCache.Load(t); ok {
		return cached.(bool)
	}

	result := false
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		tag := field.Tag.Get("gorm")
		if field.Name == "TenantId" || contains(tag, "tenant_id") {
			result = true
			break
		}
	}
	hasTenantIDCache.Store(t, result)
	return result
}

func contains(tag, substr string) bool {
	return len(tag) > 0 && len(substr) > 0 && tagContains(tag, substr)
}

func tagContains(tag, col string) bool {
	for i := 0; i <= len(tag)-len(col); i++ {
		if tag[i:i+len(col)] == col {
			return true
		}
	}
	return false
}
