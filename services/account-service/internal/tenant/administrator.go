package tenant

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func create(db *gorm.DB, name string, createdBy uuid.UUID) (Entity, error) {
	now := time.Now().UTC()
	e := Entity{
		Id:        uuid.New(),
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if createdBy != uuid.Nil {
		e.CreatedByUserId = &createdBy
	}
	if err := db.Create(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}
