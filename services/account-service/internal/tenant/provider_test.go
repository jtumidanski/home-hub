package tenant

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"
)

// sqlite drops the locking clause, so only the generated SQL can show it.
func TestLockTenantSQL(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("failed to open dry-run db: %v", err)
	}
	sql := lockByID(db, uuid.New()).First(&Entity{}).Statement.SQL.String()
	if !strings.HasSuffix(sql, "FOR UPDATE") {
		t.Errorf("SQL %q, want suffix FOR UPDATE", sql)
	}
}
