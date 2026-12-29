package apikey

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/database"
)

func getByIDAndUser(id, userID uuid.UUID) database.EntityProvider[Entity] {
	return database.Query[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("id = ? AND user_id = ?", id, userID)
	})
}

// getByUser lists a user's keys across tenants, newest first.
func getByUser(userID uuid.UUID) database.EntityProvider[[]Entity] {
	return database.SliceQuery[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("user_id = ?", userID).Order("created_at DESC, id")
	})
}

// countActive counts the user's keys that are neither revoked nor expired at
// now, with the same expiry boundary as Model.Status.
func countActive(db *gorm.DB, userID uuid.UUID, now time.Time) (int64, error) {
	var n int64
	err := db.Model(&Entity{}).
		Where("user_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", userID, now).
		Count(&n).Error
	return n, err
}
