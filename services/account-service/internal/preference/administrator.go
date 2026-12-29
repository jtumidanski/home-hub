package preference

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func create(db *gorm.DB, tenantID, userID uuid.UUID) (Entity, error) {
	now := time.Now().UTC()
	e := Entity{
		Id:        uuid.New(),
		TenantId:  tenantID,
		UserId:    userID,
		Theme:     "light",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Create(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}

// updateOwn writes the non-nil fields in one statement to the row matching both
// id and userID.
func updateOwn(db *gorm.DB, id, userID uuid.UUID, theme *string, householdID *uuid.UUID) error {
	fields := map[string]any{"updated_at": time.Now().UTC()}
	if theme != nil {
		fields["theme"] = *theme
	}
	if householdID != nil {
		fields["active_household_id"] = *householdID
	}
	res := db.Model(&Entity{}).Where("id = ? AND user_id = ?", id, userID).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func updateTheme(db *gorm.DB, id uuid.UUID, theme string) (Entity, error) {
	var e Entity
	if err := db.Where("id = ?", id).First(&e).Error; err != nil {
		return Entity{}, err
	}
	e.Theme = theme
	e.UpdatedAt = time.Now().UTC()
	if err := db.Save(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}

func setActiveHousehold(db *gorm.DB, id uuid.UUID, householdID uuid.UUID) (Entity, error) {
	var e Entity
	if err := db.Where("id = ?", id).First(&e).Error; err != nil {
		return Entity{}, err
	}
	e.ActiveHouseholdId = &householdID
	e.UpdatedAt = time.Now().UTC()
	if err := db.Save(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}

func clearActiveHousehold(db *gorm.DB, id uuid.UUID) (Entity, error) {
	var e Entity
	if err := db.Where("id = ?", id).First(&e).Error; err != nil {
		return Entity{}, err
	}
	e.ActiveHouseholdId = nil
	e.UpdatedAt = time.Now().UTC()
	if err := db.Save(&e).Error; err != nil {
		return Entity{}, err
	}
	return e, nil
}
