package household

import (
	"github.com/google/uuid"
	"gorm.io/gorm"

	database "github.com/jtumidanski/home-hub/shared/go/database"
)

func getByID(id uuid.UUID) database.EntityProvider[Entity] {
	return database.Query[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("id = ?", id)
	})
}

// getByUser returns the households userID is a member of. Tenant filtering is
// automatic, so only the current tenant's are returned.
func getByUser(userID uuid.UUID) database.EntityProvider[[]Entity] {
	return database.SliceQuery[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("id IN (SELECT household_id FROM memberships WHERE user_id = ? AND memberships.tenant_id = households.tenant_id)", userID)
	})
}

// getAll returns all households for the current tenant.
// Tenant filtering is automatic via GORM callbacks when db.WithContext(ctx) is used.
func getAll() database.EntityProvider[[]Entity] {
	return database.SliceQuery[Entity](func(db *gorm.DB) *gorm.DB {
		return db
	})
}
