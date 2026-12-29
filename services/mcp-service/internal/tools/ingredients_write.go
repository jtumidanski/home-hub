package tools

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

// sharedNotice ends the description of every tool that changes ingredients or
// categories.
const sharedNotice = "Ingredients and categories are shared: this affects every household in the account."

const maxBulkIngredients = 200

// unitFamilies are the ones recipe-service accepts.
var unitFamilies = []string{"count", "weight", "volume"}

type createIngredientInput struct {
	Name        string  `json:"name" jsonschema:"name of the ingredient"`
	DisplayName *string `json:"display_name,omitempty" jsonschema:"name as shown to people"`
	UnitFamily  *string `json:"unit_family,omitempty" jsonschema:"one of: count, weight, volume"`
	CategoryID  *string `json:"category_id,omitempty" jsonschema:"ID of the category"`
}

type updateIngredientInput struct {
	IngredientID  string  `json:"ingredient_id" jsonschema:"ID of the ingredient"`
	Name          *string `json:"name,omitempty" jsonschema:"new name"`
	DisplayName   *string `json:"display_name,omitempty" jsonschema:"new name as shown to people"`
	UnitFamily    *string `json:"unit_family,omitempty" jsonschema:"one of: count, weight, volume"`
	CategoryID    *string `json:"category_id,omitempty" jsonschema:"ID of the new category"`
	ClearCategory *bool   `json:"clear_category,omitempty" jsonschema:"true removes the category; not allowed with category_id"`
}

type categorizeIngredientsInput struct {
	IngredientIDs []string `json:"ingredient_ids" jsonschema:"IDs of 1 to 200 ingredients"`
	CategoryID    string   `json:"category_id" jsonschema:"ID of the category to put them in"`
}

type addAliasInput struct {
	IngredientID string `json:"ingredient_id" jsonschema:"ID of the ingredient"`
	Name         string `json:"name" jsonschema:"other name for the ingredient"`
}

type removeAliasInput struct {
	IngredientID string `json:"ingredient_id" jsonschema:"ID of the ingredient"`
	AliasID      string `json:"alias_id" jsonschema:"ID of the alias, from get_ingredient"`
}

type mergeIngredientsInput struct {
	SourceIngredientID string `json:"source_ingredient_id" jsonschema:"ID of the ingredient to remove"`
	TargetIngredientID string `json:"target_ingredient_id" jsonschema:"ID of the ingredient to keep"`
}

func ingredientWriteTools() []Def {
	return []Def{
		define(Def{
			Name:        "create_ingredient",
			Write:       true,
			Description: "Creates an ingredient. " + sharedNotice,
		}, createIngredient, func(in createIngredientInput, out any) Targets {
			t := Targets{"ingredient_id": createdID(out)}
			if in.CategoryID != nil {
				t["category_id"] = canonicalID(*in.CategoryID)
			}
			return t
		}),
		define(Def{
			Name:  "update_ingredient",
			Write: true,
			Description: "Changes an ingredient. Omitted fields stay unchanged. Text fields cannot be cleared; " +
				"clear_category removes the category. " + sharedNotice,
		}, updateIngredient, func(in updateIngredientInput, _ any) Targets {
			t := Targets{"ingredient_id": canonicalID(in.IngredientID)}
			if in.CategoryID != nil {
				t["category_id"] = canonicalID(*in.CategoryID)
			}
			return t
		}),
		define(Def{
			Name:  "categorize_ingredients",
			Write: true,
			Description: "Puts up to 200 ingredients in one category. Unknown ingredient IDs are ignored, so the " +
				"result counts the IDs requested, not the ingredients changed. " + sharedNotice,
		}, categorizeIngredients, func(in categorizeIngredientsInput, _ any) Targets {
			t := Targets{"category_id": canonicalID(in.CategoryID)}
			// A list refused for its size would make the log line unbounded.
			if len(in.IngredientIDs) <= maxBulkIngredients {
				ids := make([]string, len(in.IngredientIDs))
				for i, id := range in.IngredientIDs {
					ids[i] = canonicalID(id)
				}
				t["ingredient_ids"] = ids
			}
			return t
		}),
		define(Def{
			Name:        "add_ingredient_alias",
			Write:       true,
			Description: "Adds another name that refers to an ingredient. " + sharedNotice,
		}, addIngredientAlias, func(in addAliasInput, _ any) Targets {
			return Targets{"ingredient_id": canonicalID(in.IngredientID)}
		}),
		define(Def{
			Name:        "remove_ingredient_alias",
			Write:       true,
			Destructive: true,
			Description: "Removes one alias of an ingredient. " + sharedNotice,
		}, removeIngredientAlias, func(in removeAliasInput, _ any) Targets {
			return Targets{"ingredient_id": canonicalID(in.IngredientID), "alias_id": canonicalID(in.AliasID)}
		}),
		define(Def{
			Name:        "delete_ingredient",
			Write:       true,
			Destructive: true,
			Description: "Permanently deletes an ingredient. Recipe lines that use it lose their link and become " +
				"unresolved, and its aliases are deleted. " + sharedNotice,
		}, deleteIngredient, func(in ingredientInput, _ any) Targets {
			return Targets{"ingredient_id": canonicalID(in.IngredientID)}
		}),
		define(Def{
			Name:        "merge_ingredients",
			Write:       true,
			Destructive: true,
			Description: "Moves every use of the source ingredient to the target, then permanently deletes the " +
				"source. This cannot be undone. " + sharedNotice,
		}, mergeIngredients, func(in mergeIngredientsInput, _ any) Targets {
			return Targets{
				"source_ingredient_id": canonicalID(in.SourceIngredientID),
				"target_ingredient_id": canonicalID(in.TargetIngredientID),
			}
		}),
	}
}

// ingredientURL returns the URL of the ingredient with that ID.
func ingredientURL(d Deps, id string) string {
	return d.URLs.Recipe + "/api/v1/ingredients/" + url.PathEscape(id)
}

func createIngredient(ctx context.Context, d Deps, in createIngredientInput) (any, error) {
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	attributes := map[string]any{"name": in.Name}
	setAttr(attributes, "displayName", in.DisplayName)
	if err := setUnitFamily(attributes, in.UnitFamily); err != nil {
		return nil, err
	}
	if err := setCategoryID(attributes, in.CategoryID); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/ingredients",
		Type: "ingredients", Attributes: attributes,
	}))
}

func updateIngredient(ctx context.Context, d Deps, in updateIngredientInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	if err := refuseBlank(
		optionalText{"name", in.Name}, optionalText{"display_name", in.DisplayName},
		optionalText{"unit_family", in.UnitFamily},
	); err != nil {
		return nil, err
	}
	attributes := map[string]any{}
	setAttr(attributes, "name", in.Name)
	setAttr(attributes, "displayName", in.DisplayName)
	if err := setUnitFamily(attributes, in.UnitFamily); err != nil {
		return nil, err
	}
	if err := setCategoryID(attributes, in.CategoryID); err != nil {
		return nil, err
	}
	if in.ClearCategory != nil && *in.ClearCategory {
		if in.CategoryID != nil {
			return nil, inputError("category_id cannot be combined with clear_category")
		}
		attributes["categoryId"] = ""
	}
	if len(attributes) == 0 {
		return nil, errNoFields
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: ingredientURL(d, id), Type: "ingredients", ID: id, Attributes: attributes,
	}))
}

func setUnitFamily(attributes map[string]any, value *string) error {
	if value == nil {
		return nil
	}
	if !slices.Contains(unitFamilies, *value) {
		return inputError("unit_family must be one of: " + strings.Join(unitFamilies, ", "))
	}
	attributes["unitFamily"] = *value
	return nil
}

func setCategoryID(attributes map[string]any, value *string) error {
	if value == nil {
		return nil
	}
	id, err := parseID("category_id", *value)
	if err != nil {
		return err
	}
	attributes["categoryId"] = id
	return nil
}

func categorizeIngredients(ctx context.Context, d Deps, in categorizeIngredientsInput) (any, error) {
	count := len(in.IngredientIDs)
	if count < 1 || count > maxBulkIngredients {
		return nil, inputError("ingredient_ids must hold 1 to " + strconv.Itoa(maxBulkIngredients) + " IDs")
	}
	ids := make([]string, count)
	for i, value := range in.IngredientIDs {
		id, err := parseID("ingredient_ids["+strconv.Itoa(i)+"]", value)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	categoryID, err := parseID("category_id", in.CategoryID)
	if err != nil {
		return nil, err
	}
	// The service answers 204 and ignores IDs it does not know.
	if _, err := d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/ingredients/bulk-categorize",
		Type:       "ingredient-bulk-categorize",
		Attributes: map[string]any{"ingredient_ids": ids, "category_id": categoryID},
	}); err != nil {
		return nil, err
	}
	return map[string]any{"requested": count}, nil
}

func addIngredientAlias(ctx context.Context, d Deps, in addAliasInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: ingredientURL(d, id) + "/aliases",
		Type: "ingredient-aliases", Attributes: map[string]any{"name": in.Name},
	}))
}

func removeIngredientAlias(ctx context.Context, d Deps, in removeAliasInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	aliasID, err := parseID("alias_id", in.AliasID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, ingredientURL(d, id)+"/aliases/"+url.PathEscape(aliasID), aliasID)
}

func deleteIngredient(ctx context.Context, d Deps, in ingredientInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, ingredientURL(d, id), id)
}

func mergeIngredients(ctx context.Context, d Deps, in mergeIngredientsInput) (any, error) {
	source, err := parseID("source_ingredient_id", in.SourceIngredientID)
	if err != nil {
		return nil, err
	}
	target, err := parseID("target_ingredient_id", in.TargetIngredientID)
	if err != nil {
		return nil, err
	}
	if source == target {
		return nil, inputError("source_ingredient_id and target_ingredient_id must differ")
	}
	res, err := d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: ingredientURL(d, source) + "/reassign",
		Type: "ingredient-reassignments", Attributes: map[string]any{"targetIngredientId": target},
	})
	if err != nil {
		return nil, err
	}
	reassigned, ok := res.Meta["reassigned"]
	if !ok {
		return nil, errBadPayload
	}
	return map[string]any{"reassigned": reassigned}, nil
}
