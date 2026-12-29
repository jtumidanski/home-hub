package tools

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type listIngredientsInput struct {
	Search        *string `json:"search,omitempty" jsonschema:"text to search for"`
	CategoryID    *string `json:"category_id,omitempty" jsonschema:"ID of a category to filter by"`
	Uncategorized *bool   `json:"uncategorized,omitempty" jsonschema:"true lists only ingredients without a category; not allowed with category_id"`
	Page          *int    `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PageSize      *int    `json:"page_size,omitempty" jsonschema:"results per page, 1 to 200, default 50"`
}

type ingredientInput struct {
	IngredientID string `json:"ingredient_id" jsonschema:"ID of the ingredient"`
}

type lookupIngredientInput struct {
	Name string `json:"name" jsonschema:"ingredient name or alias"`
}

type ingredientRecipesInput struct {
	IngredientID string `json:"ingredient_id" jsonschema:"ID of the ingredient"`
	Page         *int   `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PageSize     *int   `json:"page_size,omitempty" jsonschema:"results per page, 1 to 100, default 50"`
}

func ingredientReadTools() []Def {
	return []Def{
		define(Def{
			Name: "list_ingredients",
			Description: "Lists the account's ingredients with their alias and usage counts. meta.total is the number " +
				"of matches; ask for the next page while it exceeds page times page_size.",
		}, listIngredients, nil),
		define(Def{
			Name:        "get_ingredient",
			Description: "Returns one ingredient with its aliases.",
		}, getIngredient, nil),
		define(Def{
			Name:        "lookup_ingredient",
			Description: "Finds the ingredient that a name or alias refers to. A 404 means there is none.",
		}, lookupIngredient, nil),
		define(Def{
			Name: "list_ingredient_recipes",
			Description: "Lists the recipes that use an ingredient, with the name each recipe gives it. meta.total is the " +
				"number of matches; ask for the next page while it exceeds page times page_size.",
		}, listIngredientRecipes, nil),
		define(Def{
			Name:        "get_category_summary",
			Description: "Returns each category with the number of ingredients in it.",
		}, getCategorySummary, nil),
	}
}

func listIngredients(ctx context.Context, d Deps, in listIngredientsInput) (any, error) {
	q, err := pageArgs(in.Page, in.PageSize, 200)
	if err != nil {
		return nil, err
	}
	setText(q, "search", in.Search)
	uncategorized := in.Uncategorized != nil && *in.Uncategorized
	if in.CategoryID != nil {
		if uncategorized {
			return nil, inputError("category_id cannot be combined with uncategorized")
		}
		id, err := parseID("category_id", *in.CategoryID)
		if err != nil {
			return nil, err
		}
		q.Set("filter[category_id]", id)
	}
	if uncategorized {
		q.Set("filter[category_id]", "null")
	}
	return list(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: d.URLs.Recipe + "/api/v1/ingredients", Query: q}))
}

func getIngredient(ctx context.Context, d Deps, in ingredientInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	return getOne(ctx, d, d.URLs.Recipe+"/api/v1/ingredients/"+url.PathEscape(id))
}

func lookupIngredient(ctx context.Context, d Deps, in lookupIngredientInput) (any, error) {
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodGet, URL: d.URLs.Recipe + "/api/v1/ingredients/lookup",
		Query: url.Values{"name": {in.Name}},
	}))
}

func listIngredientRecipes(ctx context.Context, d Deps, in ingredientRecipesInput) (any, error) {
	id, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	q, err := pageArgs(in.Page, in.PageSize, 100)
	if err != nil {
		return nil, err
	}
	return list(d.API.Do(ctx, downstream.Request{
		Method: http.MethodGet, URL: d.URLs.Recipe + "/api/v1/ingredients/" + url.PathEscape(id) + "/recipes", Query: q,
	}))
}

func getCategorySummary(ctx context.Context, d Deps, _ noInput) (any, error) {
	return getList(ctx, d, d.URLs.Recipe+"/api/v1/ingredients/category-summary")
}
