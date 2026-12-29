package apikey

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func create(db *gorm.DB, m Model) (Entity, error) {
	e := m.ToEntity()
	if err := db.Create(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}

// revoke revokes the user's key if it is not revoked yet, so that the first
// revoked_at is kept. It reports whether a row changed.
func revoke(db *gorm.DB, id, userID uuid.UUID, now time.Time) (bool, error) {
	res := db.Model(&Entity{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Updates(map[string]any{"revoked_at": now, "updated_at": now})
	return res.RowsAffected > 0, res.Error
}
