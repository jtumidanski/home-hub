package tools

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type createCategoryInput struct {
	Name string `json:"name" jsonschema:"name of the category"`
}

type updateCategoryInput struct {
	CategoryID string  `json:"category_id" jsonschema:"ID of the category"`
	Name       *string `json:"name,omitempty" jsonschema:"new name"`
	SortOrder  *int    `json:"sort_order,omitempty" jsonschema:"new position in the category order, 0 or more"`
}

type categoryInput struct {
	CategoryID string `json:"category_id" jsonschema:"ID of the category"`
}

func categoryWriteTools() []Def {
	return []Def{
		define(Def{
			Name:        "create_category",
			Write:       true,
			Description: "Creates an ingredient category. " + sharedNotice,
		}, createCategory, func(_ createCategoryInput, out any) Targets {
			return Targets{"category_id": createdID(out)}
		}),
		define(Def{
			Name:        "update_category",
			Write:       true,
			Description: "Renames or reorders an ingredient category. Omitted fields stay unchanged. " + sharedNotice,
		}, updateCategory, func(in updateCategoryInput, _ any) Targets {
			return Targets{"category_id": canonicalID(in.CategoryID)}
		}),
		define(Def{
			Name:        "delete_category",
			Write:       true,
			Destructive: true,
			Description: "Deletes an ingredient category. Ingredients in it are not moved, so " +
				"categorize them again first or afterwards. " + sharedNotice,
		}, deleteCategory, func(in categoryInput, _ any) Targets {
			return Targets{"category_id": canonicalID(in.CategoryID)}
		}),
	}
}

func createCategory(ctx context.Context, d Deps, in createCategoryInput) (any, error) {
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Category + "/api/v1/categories",
		Type: "categories", Attributes: map[string]any{"name": in.Name},
	}))
}

func updateCategory(ctx context.Context, d Deps, in updateCategoryInput) (any, error) {
	id, err := parseID("category_id", in.CategoryID)
	if err != nil {
		return nil, err
	}
	if err := refuseBlank(optionalText{"name", in.Name}); err != nil {
		return nil, err
	}
	attributes := map[string]any{}
	setAttr(attributes, "name", in.Name)
	setAttr(attributes, "sort_order", in.SortOrder)
	if len(attributes) == 0 {
		return nil, errNoFields
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: d.URLs.Category + "/api/v1/categories/" + url.PathEscape(id),
		Type: "categories", ID: id, Attributes: attributes,
	}))
}

func deleteCategory(ctx context.Context, d Deps, in categoryInput) (any, error) {
	id, err := parseID("category_id", in.CategoryID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, d.URLs.Category+"/api/v1/categories/"+url.PathEscape(id), id)
}
