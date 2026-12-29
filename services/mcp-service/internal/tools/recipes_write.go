package tools

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type plannerConfigInput struct {
	Classification     *string `json:"classification,omitempty" jsonschema:"classification tag, such as dinner; on update an empty string clears it"`
	ServingsYield      *int    `json:"servings_yield,omitempty" jsonschema:"servings the planner counts for one cooking"`
	EatWithinDays      *int    `json:"eat_within_days,omitempty" jsonschema:"days within which leftovers are eaten"`
	MinGapDays         *int    `json:"min_gap_days,omitempty" jsonschema:"minimum days before the recipe is planned again"`
	MaxConsecutiveDays *int    `json:"max_consecutive_days,omitempty" jsonschema:"maximum days in a row the recipe is planned"`
}

// attributes returns the supplied fields under the service's names.
func (p *plannerConfigInput) attributes() map[string]any {
	out := map[string]any{}
	if p == nil {
		return out
	}
	setAttr(out, "classification", p.Classification)
	setAttr(out, "servingsYield", p.ServingsYield)
	setAttr(out, "eatWithinDays", p.EatWithinDays)
	setAttr(out, "minGapDays", p.MinGapDays)
	setAttr(out, "maxConsecutiveDays", p.MaxConsecutiveDays)
	return out
}

// recipeFields are the inputs that create_recipe and update_recipe both leave
// optional.
type recipeFields struct {
	Description     *string             `json:"description,omitempty" jsonschema:"short description"`
	Servings        *int                `json:"servings,omitempty" jsonschema:"number of servings"`
	PrepTimeMinutes *int                `json:"prep_time_minutes,omitempty" jsonschema:"preparation time in minutes"`
	CookTimeMinutes *int                `json:"cook_time_minutes,omitempty" jsonschema:"cooking time in minutes"`
	SourceURL       *string             `json:"source_url,omitempty" jsonschema:"web address the recipe came from"`
	Tags            []string            `json:"tags,omitempty" jsonschema:"tags, stored in lower case; on update they replace all tags and an empty list removes them"`
	PlannerConfig   *plannerConfigInput `json:"planner_config,omitempty" jsonschema:"meal planner settings"`
}

// normalizeTags trims, lower-cases and de-duplicates the tags as recipe-service
// does on create; its update stores them as sent, and a duplicate fails halfway
// through. A nil or empty list is left as it is.
func (f *recipeFields) normalizeTags() error {
	if len(f.Tags) == 0 {
		return nil
	}
	var tags []string
	for _, t := range f.Tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	if tags == nil {
		return inputError("tags holds only blank values; send an empty list to remove all tags")
	}
	f.Tags = tags
	return nil
}

// attributes returns the supplied fields, without the planner settings.
func (f recipeFields) attributes() map[string]any {
	out := map[string]any{}
	setAttr(out, "description", f.Description)
	setAttr(out, "servings", f.Servings)
	setAttr(out, "prepTimeMinutes", f.PrepTimeMinutes)
	setAttr(out, "cookTimeMinutes", f.CookTimeMinutes)
	setAttr(out, "sourceUrl", f.SourceURL)
	// An empty list is supplied: it removes every tag.
	if f.Tags != nil {
		out["tags"] = f.Tags
	}
	return out
}

type createRecipeInput struct {
	Title  string `json:"title" jsonschema:"title of the recipe"`
	Source string `json:"source" jsonschema:"recipe text in Cooklang"`
	recipeFields
}

type updateRecipeInput struct {
	RecipeID string  `json:"recipe_id" jsonschema:"ID of the recipe"`
	Title    *string `json:"title,omitempty" jsonschema:"new title"`
	Source   *string `json:"source,omitempty" jsonschema:"new recipe text in Cooklang; not allowed with tags"`
	recipeFields
}

type resolveIngredientInput struct {
	RecipeID           string `json:"recipe_id" jsonschema:"ID of the recipe"`
	RecipeIngredientID string `json:"recipe_ingredient_id" jsonschema:"ID of the ingredient line in the recipe, from get_recipe"`
	IngredientID       string `json:"ingredient_id" jsonschema:"ID of the shared ingredient the line refers to"`
	SaveAsAlias        bool   `json:"save_as_alias" jsonschema:"also add the line's name as an alias of the ingredient"`
}

func recipeWriteTools() []Def {
	recipeTargets := func(in recipeInput, _ any) Targets { return Targets{"recipe_id": canonicalID(in.RecipeID)} }
	return []Def{
		define(Def{
			Name:  "create_recipe",
			Write: true,
			Description: "Creates a recipe from Cooklang text. Use parse_recipe first to check the text without " +
				"saving it.",
		}, createRecipe, func(_ createRecipeInput, out any) Targets { return Targets{"recipe_id": createdID(out)} }),
		define(Def{
			Name:  "update_recipe",
			Write: true,
			Description: "Changes a recipe. Omitted fields stay unchanged, and title, description, source and " +
				"source_url cannot be cleared. Send tags and source in separate calls. planner_config fields are " +
				"merged into the current settings, and planner_config.classification \"\" clears it.",
		}, updateRecipe, func(in updateRecipeInput, _ any) Targets {
			return Targets{"recipe_id": canonicalID(in.RecipeID)}
		}),
		define(Def{
			Name:        "delete_recipe",
			Write:       true,
			Destructive: true,
			Description: "Deletes a recipe. It succeeds even when the recipe does not exist. restore_recipe can undo " +
				"it within 3 days.",
		}, deleteRecipe, recipeTargets),
		define(Def{
			Name:        "restore_recipe",
			Write:       true,
			Description: "Restores a recipe deleted within 3 days.",
		}, restoreRecipe, recipeTargets),
		define(Def{
			Name:  "resolve_recipe_ingredient",
			Write: true,
			Description: "Links one ingredient line of a recipe to a shared ingredient. With save_as_alias true it " +
				"also changes shared ingredient data. " + sharedNotice,
		}, resolveRecipeIngredient, func(in resolveIngredientInput, _ any) Targets {
			return Targets{
				"recipe_id":            canonicalID(in.RecipeID),
				"recipe_ingredient_id": canonicalID(in.RecipeIngredientID),
				"ingredient_id":        canonicalID(in.IngredientID),
			}
		}),
		define(Def{
			Name:  "renormalize_recipe",
			Write: true,
			Description: "Matches a recipe's ingredient lines against the shared ingredients again and returns them. " +
				"An unknown recipe gives an empty list.",
		}, renormalizeRecipe, recipeTargets),
	}
}

// recipeURL returns the URL of the recipe with that ID.
func recipeURL(d Deps, id string) string {
	return d.URLs.Recipe + "/api/v1/recipes/" + url.PathEscape(id)
}

func createRecipe(ctx context.Context, d Deps, in createRecipeInput) (any, error) {
	if err := requireText("title", in.Title); err != nil {
		return nil, err
	}
	if err := requireText("source", in.Source); err != nil {
		return nil, err
	}
	if err := in.normalizeTags(); err != nil {
		return nil, err
	}
	attributes := in.attributes()
	attributes["title"], attributes["source"] = in.Title, in.Source
	if len(in.Tags) == 0 {
		delete(attributes, "tags")
	}
	config := in.PlannerConfig.attributes()
	// There is nothing to clear on a new recipe.
	if c := in.PlannerConfig; c != nil && c.Classification != nil && strings.TrimSpace(*c.Classification) == "" {
		delete(config, "classification")
	}
	if len(config) > 0 {
		attributes["plannerConfig"] = config
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/recipes", Type: "recipes", Attributes: attributes,
	}))
}

func updateRecipe(ctx context.Context, d Deps, in updateRecipeInput) (any, error) {
	id, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	if in.Tags != nil && in.Source != nil {
		return nil, inputError("Send tags and source in separate calls: tags are ignored when source changes.")
	}
	if err := refuseBlank(
		optionalText{"title", in.Title}, optionalText{"description", in.Description},
		optionalText{"source", in.Source}, optionalText{"source_url", in.SourceURL},
	); err != nil {
		return nil, err
	}
	if err := in.normalizeTags(); err != nil {
		return nil, err
	}
	attributes := in.attributes()
	setAttr(attributes, "title", in.Title)
	setAttr(attributes, "source", in.Source)
	config := in.PlannerConfig.attributes()
	if len(attributes) == 0 && len(config) == 0 {
		return nil, errNoFields
	}
	if len(config) > 0 {
		// The service replaces the planner settings whole.
		current, err := plannerConfig(ctx, d, id)
		if err != nil {
			return nil, err
		}
		maps.Copy(current, config)
		attributes["plannerConfig"] = current
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: recipeURL(d, id), Type: "recipes", ID: id, Attributes: attributes,
	}))
}

// plannerConfig returns the planner settings the recipe has now, which may be
// none.
func plannerConfig(ctx context.Context, d Deps, id string) (map[string]any, error) {
	res, err := d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: recipeURL(d, id)})
	if err != nil {
		return nil, err
	}
	recipe, ok := res.Data.(map[string]any)
	if !ok {
		return nil, errBadPayload
	}
	if recipe["plannerConfig"] == nil {
		return map[string]any{}, nil
	}
	config, ok := recipe["plannerConfig"].(map[string]any)
	if !ok {
		return nil, errBadPayload
	}
	return config, nil
}

func deleteRecipe(ctx context.Context, d Deps, in recipeInput) (any, error) {
	id, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, recipeURL(d, id), id)
}

func restoreRecipe(ctx context.Context, d Deps, in recipeInput) (any, error) {
	id, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/recipes/restorations",
		Type: "recipe-restorations", Attributes: map[string]any{"recipeId": id},
	}))
}

func resolveRecipeIngredient(ctx context.Context, d Deps, in resolveIngredientInput) (any, error) {
	recipeID, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	lineID, err := parseID("recipe_ingredient_id", in.RecipeIngredientID)
	if err != nil {
		return nil, err
	}
	ingredientID, err := parseID("ingredient_id", in.IngredientID)
	if err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost,
		URL:    recipeURL(d, recipeID) + "/ingredients/" + url.PathEscape(lineID) + "/resolve",
		Type:   "ingredient-resolutions",
		Attributes: map[string]any{
			"canonicalIngredientId": ingredientID, "saveAsAlias": in.SaveAsAlias,
		},
	}))
}

func renormalizeRecipe(ctx context.Context, d Deps, in recipeInput) (any, error) {
	id, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	return list(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: recipeURL(d, id) + "/renormalize", Type: "recipe-renormalize",
	}))
}
