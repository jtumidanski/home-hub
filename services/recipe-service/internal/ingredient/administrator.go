package ingredient

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func createEntity(db *gorm.DB, e *Entity) error {
	return db.Create(e).Error
}

func saveEntity(db *gorm.DB, e *Entity) error {
	e.UpdatedAt = time.Now().UTC()
	return db.Save(e).Error
}

// deleteEntity removes the ingredient and its aliases. The aliases would also go
// through ON DELETE CASCADE; deleting them here does not depend on the constraint.
func deleteEntity(db *gorm.DB, tenantID, id uuid.UUID) error {
	if err := db.Where("canonical_ingredient_id = ? AND tenant_id = ?", id, tenantID).Delete(&AliasEntity{}).Error; err != nil {
		return err
	}
	return db.Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&Entity{}).Error
}

func createAlias(db *gorm.DB, alias *AliasEntity) error {
	return db.Create(alias).Error
}

func deleteAlias(db *gorm.DB, tenantID, ingredientID, aliasID uuid.UUID) (int64, error) {
	result := db.Where("id = ? AND canonical_ingredient_id = ? AND tenant_id = ?", aliasID, ingredientID, tenantID).Delete(&AliasEntity{})
	return result.RowsAffected, result.Error
}

func nullifyReferences(db *gorm.DB, tenantID, canonicalIngredientID uuid.UUID) error {
	return db.Table("recipe_ingredients").
		Where("canonical_ingredient_id = ? AND tenant_id = ?", canonicalIngredientID, tenantID).
		Updates(map[string]interface{}{
			"canonical_ingredient_id": nil,
			"normalization_status":    "unresolved",
			"updated_at":              time.Now().UTC(),
		}).Error
}

func bulkUpdateCategory(db *gorm.DB, ingredientIDs []uuid.UUID, tenantID, categoryID uuid.UUID) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return tx.Table("canonical_ingredients").
			Where("id IN ? AND tenant_id = ?", ingredientIDs, tenantID).
			Updates(map[string]interface{}{
				"category_id": categoryID,
				"updated_at":  time.Now().UTC(),
			}).Error
	})
}
