package tools

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type listRecipesInput struct {
	Search              *string  `json:"search,omitempty" jsonschema:"text to search for"`
	Tags                []string `json:"tags,omitempty" jsonschema:"tags to filter by; list_recipe_tags returns the tags in use"`
	Classification      *string  `json:"classification,omitempty" jsonschema:"classification tag to filter by, such as dinner"`
	NormalizationStatus *string  `json:"normalization_status,omitempty" jsonschema:"one of: complete, incomplete. complete means every ingredient is resolved"`
	PlannerReady        *bool    `json:"planner_ready,omitempty" jsonschema:"filter by whether the recipe can be used in a meal plan"`
	Sort                *string  `json:"sort,omitempty" jsonschema:"one of: usageCount, -usageCount"`
	IncludeUsage        *bool    `json:"include_usage,omitempty" jsonschema:"include how often and how recently each recipe was planned"`
	Page                *int     `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PageSize            *int     `json:"page_size,omitempty" jsonschema:"results per page, 1 to 100, default 50"`
}

type recipeInput struct {
	RecipeID string `json:"recipe_id" jsonschema:"ID of the recipe"`
}

type parseRecipeInput struct {
	Source string `json:"source" jsonschema:"recipe text in Cooklang"`
}

func recipeReadTools() []Def {
	return []Def{
		define(Def{
			Name: "list_recipes",
			Description: "Lists recipes without their source text. meta.total is the number of matches; " +
				"ask for the next page while it exceeds page times page_size.",
		}, listRecipes, nil),
		define(Def{
			Name:        "get_recipe",
			Description: "Returns one recipe with its Cooklang source, ingredients, steps, notes and planner settings.",
		}, getRecipe, nil),
		define(Def{
			Name:        "list_recipe_tags",
			Description: "Lists every recipe tag with the number of recipes that carry it.",
		}, listRecipeTags, nil),
		define(Def{
			Name: "parse_recipe",
			Description: "Parses Cooklang text and returns its ingredients, steps, errors and how the ingredients would " +
				"be matched. It saves nothing.",
		}, parseRecipe, nil),
	}
}

func listRecipes(ctx context.Context, d Deps, in listRecipesInput) (any, error) {
	q, err := pageArgs(in.Page, in.PageSize, 100)
	if err != nil {
		return nil, err
	}
	setText(q, "search", in.Search)
	setText(q, "classification", in.Classification)
	for _, tag := range in.Tags {
		q.Add("tag", tag)
	}
	if err := setEnum(q, "normalizationStatus", "normalization_status", in.NormalizationStatus, "complete", "incomplete"); err != nil {
		return nil, err
	}
	if err := setEnum(q, "sort", "sort", in.Sort, "usageCount", "-usageCount"); err != nil {
		return nil, err
	}
	if in.PlannerReady != nil {
		q.Set("plannerReady", strconv.FormatBool(*in.PlannerReady))
	}
	if in.IncludeUsage != nil {
		q.Set("include_usage", strconv.FormatBool(*in.IncludeUsage))
	}
	return list(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: d.URLs.Recipe + "/api/v1/recipes", Query: q}))
}

func getRecipe(ctx context.Context, d Deps, in recipeInput) (any, error) {
	id, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	return getOne(ctx, d, d.URLs.Recipe+"/api/v1/recipes/"+url.PathEscape(id))
}

func listRecipeTags(ctx context.Context, d Deps, _ noInput) (any, error) {
	return getList(ctx, d, d.URLs.Recipe+"/api/v1/recipes/tags")
}

func parseRecipe(ctx context.Context, d Deps, in parseRecipeInput) (any, error) {
	if err := requireText("source", in.Source); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/recipes/parse",
		Type: "recipe-parse", Attributes: map[string]any{"source": in.Source},
	}))
}
