package apikey

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Entity is the GORM entity for auth.api_keys.
type Entity struct {
	Id          uuid.UUID `gorm:"type:uuid;primaryKey"`
	TenantId    uuid.UUID `gorm:"type:uuid;not null;index"`
	HouseholdId uuid.UUID `gorm:"type:uuid;not null;index"`
	UserId      uuid.UUID `gorm:"type:uuid;not null;index"`
	Name        string    `gorm:"type:varchar(100);not null"`
	KeyHash     string    `gorm:"type:text;not null;uniqueIndex"`
	KeyPrefix   string    `gorm:"type:varchar(16);not null"`
	AccessLevel string    `gorm:"type:varchar(20);not null"`
	ExpiresAt   *time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time `gorm:"not null"`
	UpdatedAt   time.Time `gorm:"not null"`
}

func (Entity) TableName() string {
	return "api_keys"
}

// Migration returns the GORM auto-migration function for the API key entity.
func Migration(db *gorm.DB) error {
	return db.AutoMigrate(&Entity{})
}

// Make converts an Entity to a Model.
func Make(e Entity) (Model, error) {
	return NewBuilder().
		SetId(e.Id).
		SetTenantId(e.TenantId).
		SetHouseholdId(e.HouseholdId).
		SetUserId(e.UserId).
		SetName(e.Name).
		SetKeyHash(e.KeyHash).
		SetKeyPrefix(e.KeyPrefix).
		SetAccessLevel(e.AccessLevel).
		SetExpiresAt(e.ExpiresAt).
		SetLastUsedAt(e.LastUsedAt).
		SetRevokedAt(e.RevokedAt).
		SetCreatedAt(e.CreatedAt).
		SetUpdatedAt(e.UpdatedAt).
		Build()
}
