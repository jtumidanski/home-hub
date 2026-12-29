package normalization

import (
	"github.com/google/uuid"
	"gorm.io/gorm"

	database "github.com/jtumidanski/home-hub/shared/go/database"
)

func getByRecipeID(recipeID uuid.UUID) database.EntityProvider[[]Entity] {
	return database.SliceQuery[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("recipe_id = ?", recipeID).Order("position ASC")
	})
}

func getByRecipeIDs(recipeIDs []uuid.UUID) func(db *gorm.DB) ([]Entity, error) {
	return func(db *gorm.DB) ([]Entity, error) {
		if len(recipeIDs) == 0 {
			return []Entity{}, nil
		}
		var entities []Entity
		err := db.Where("recipe_id IN (?)", recipeIDs).Order("position ASC").Find(&entities).Error
		return entities, err
	}
}

func getByRecipeIDAndID(recipeID, id uuid.UUID) database.EntityProvider[Entity] {
	return database.Query[Entity](func(db *gorm.DB) *gorm.DB {
		return db.Where("id = ? AND recipe_id = ?", id, recipeID)
	})
}
