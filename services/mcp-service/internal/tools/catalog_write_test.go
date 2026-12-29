package tools_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools/toolstest"
)

const sharedSentence = "Ingredients and categories are shared: this affects every household in the account."

// writeCase is one call of a write tool that makes a single request.
type writeCase struct {
	name, tool   string
	args         map[string]any
	service      string
	method, path string
	body         string // "" means no body
	status       int
	reply        string
	want         string
}

func writeCases() []writeCase {
	recipe := single("recipes", `{"title":"Soup"}`)
	recipeOut := singleOut(`"title":"Soup"`)
	ingredient := single("ingredients", `{"name":"egg"}`)
	ingredientOut := singleOut(`"name":"egg"`)
	category := single("categories", `{"name":"Dairy"}`)
	categoryOut := singleOut(`"name":"Dairy"`)
	deleted := `{"id":"` + id1 + `","deleted":true}`
	patch := func(typ, attrs string) string {
		return `{"data":{"type":"` + typ + `","id":"` + id1 + `","attributes":` + attrs + `}}`
	}
	post := func(typ, attrs string) string { return `{"data":{"type":"` + typ + `","attributes":` + attrs + `}}` }

	updateRecipe := func(name string, args map[string]any, attrs string) writeCase {
		args["recipe_id"] = id1
		return writeCase{name, "update_recipe", args, "recipe", http.MethodPatch, "/api/v1/recipes/" + id1,
			patch("recipes", attrs), 200, recipe, recipeOut}
	}
	updateIngredient := func(name string, args map[string]any, attrs string) writeCase {
		args["ingredient_id"] = id1
		return writeCase{name, "update_ingredient", args, "recipe", http.MethodPatch, "/api/v1/ingredients/" + id1,
			patch("ingredients", attrs), 200, ingredient, ingredientOut}
	}
	updateCategory := func(name string, args map[string]any, attrs string) writeCase {
		args["category_id"] = id1
		return writeCase{name, "update_category", args, "category", http.MethodPatch, "/api/v1/categories/" + id1,
			patch("categories", attrs), 200, category, categoryOut}
	}

	return []writeCase{
		{
			"create_recipe minimal", "create_recipe", map[string]any{"title": "Soup", "source": "Boil @water{}."},
			"recipe", http.MethodPost, "/api/v1/recipes",
			post("recipes", `{"title":"Soup","source":"Boil @water{}."}`), 201, recipe, recipeOut,
		},
		{
			"create_recipe full", "create_recipe", map[string]any{
				"title": "Soup", "source": "Boil @water{}.", "description": "d", "servings": 4,
				"prep_time_minutes": 5, "cook_time_minutes": 10, "source_url": "https://example.test/r",
				"tags": []string{"a", "b"},
				"planner_config": map[string]any{
					"classification": "dinner", "servings_yield": 4, "eat_within_days": 3,
					"min_gap_days": 7, "max_consecutive_days": 2,
				},
			},
			"recipe", http.MethodPost, "/api/v1/recipes",
			post("recipes", `{"title":"Soup","source":"Boil @water{}.","description":"d","servings":4,
				"prepTimeMinutes":5,"cookTimeMinutes":10,"sourceUrl":"https://example.test/r","tags":["a","b"],
				"plannerConfig":{"classification":"dinner","servingsYield":4,"eatWithinDays":3,"minGapDays":7,"maxConsecutiveDays":2}}`),
			201, recipe, recipeOut,
		},
		{
			"create_recipe partial planner", "create_recipe",
			map[string]any{"title": "Soup", "source": "s", "tags": nil, "planner_config": map[string]any{"min_gap_days": 2}},
			"recipe", http.MethodPost, "/api/v1/recipes",
			post("recipes", `{"title":"Soup","source":"s","plannerConfig":{"minGapDays":2}}`), 201, recipe, recipeOut,
		},
		updateRecipe("update_recipe title", map[string]any{"title": "New"}, `{"title":"New"}`),
		updateRecipe("update_recipe description", map[string]any{"description": "d"}, `{"description":"d"}`),
		updateRecipe("update_recipe source", map[string]any{"source": "s"}, `{"source":"s"}`),
		updateRecipe("update_recipe source_url", map[string]any{"source_url": "u"}, `{"sourceUrl":"u"}`),
		updateRecipe("update_recipe servings", map[string]any{"servings": 2}, `{"servings":2}`),
		updateRecipe("update_recipe prep", map[string]any{"prep_time_minutes": 3}, `{"prepTimeMinutes":3}`),
		updateRecipe("update_recipe cook", map[string]any{"cook_time_minutes": 4}, `{"cookTimeMinutes":4}`),
		updateRecipe("update_recipe tags", map[string]any{"tags": []string{"a"}}, `{"tags":["a"]}`),
		updateRecipe("update_recipe normalized tags",
			map[string]any{"tags": []string{" Soup ", "soup", "", "A", "a", "  "}}, `{"tags":["soup","a"]}`),
		{
			"create_recipe normalized tags", "create_recipe",
			map[string]any{"title": "Soup", "source": "s", "tags": []string{"B", " b", " "},
				"planner_config": map[string]any{"classification": " ", "min_gap_days": 2}},
			"recipe", http.MethodPost, "/api/v1/recipes",
			post("recipes", `{"title":"Soup","source":"s","tags":["b"],"plannerConfig":{"minGapDays":2}}`), 201, recipe, recipeOut,
		},
		{
			"create_recipe blank classification only", "create_recipe",
			map[string]any{"title": "Soup", "source": "s", "planner_config": map[string]any{"classification": ""}},
			"recipe", http.MethodPost, "/api/v1/recipes",
			post("recipes", `{"title":"Soup","source":"s"}`), 201, recipe, recipeOut,
		},
		updateRecipe("update_recipe clear tags", map[string]any{"tags": []string{}}, `{"tags":[]}`),
		updateRecipe("update_recipe null tags", map[string]any{"title": "New", "tags": nil, "planner_config": map[string]any{}}, `{"title":"New"}`),
		{
			"delete_recipe", "delete_recipe", map[string]any{"recipe_id": strings.ToUpper(id1)},
			"recipe", http.MethodDelete, "/api/v1/recipes/" + id1, "", 204, "", deleted,
		},
		{
			"restore_recipe", "restore_recipe", map[string]any{"recipe_id": id1},
			"recipe", http.MethodPost, "/api/v1/recipes/restorations",
			post("recipe-restorations", `{"recipeId":"`+id1+`"}`), 201, recipe, recipeOut,
		},
		{
			"resolve_recipe_ingredient", "resolve_recipe_ingredient",
			map[string]any{"recipe_id": id1, "recipe_ingredient_id": id2, "ingredient_id": id1, "save_as_alias": false},
			"recipe", http.MethodPost, "/api/v1/recipes/" + id1 + "/ingredients/" + id2 + "/resolve",
			post("ingredient-resolutions", `{"canonicalIngredientId":"`+id1+`","saveAsAlias":false}`), 200,
			single("recipe-ingredients", `{"rawName":"egg"}`), singleOut(`"rawName":"egg"`),
		},
		{
			"renormalize_recipe", "renormalize_recipe", map[string]any{"recipe_id": id1},
			"recipe", http.MethodPost, "/api/v1/recipes/" + id1 + "/renormalize",
			`{"data":{"type":"recipe-renormalize"}}`, 200,
			unpaged("recipe-ingredients", `{"rawName":"egg"}`), unpagedOut(`"rawName":"egg"`),
		},
		{
			"create_ingredient minimal", "create_ingredient", map[string]any{"name": "egg"},
			"recipe", http.MethodPost, "/api/v1/ingredients",
			post("ingredients", `{"name":"egg"}`), 201, ingredient, ingredientOut,
		},
		{
			"create_ingredient full", "create_ingredient",
			map[string]any{"name": "egg", "display_name": "Egg", "unit_family": "count", "category_id": id2},
			"recipe", http.MethodPost, "/api/v1/ingredients",
			post("ingredients", `{"name":"egg","displayName":"Egg","unitFamily":"count","categoryId":"`+id2+`"}`),
			201, ingredient, ingredientOut,
		},
		updateIngredient("update_ingredient name", map[string]any{"name": "egg"}, `{"name":"egg"}`),
		updateIngredient("update_ingredient display_name", map[string]any{"display_name": "Egg"}, `{"displayName":"Egg"}`),
		updateIngredient("update_ingredient unit_family", map[string]any{"unit_family": "weight"}, `{"unitFamily":"weight"}`),
		updateIngredient("update_ingredient category_id", map[string]any{"category_id": id2}, `{"categoryId":"`+id2+`"}`),
		updateIngredient("update_ingredient clear_category", map[string]any{"clear_category": true}, `{"categoryId":""}`),
		updateIngredient("update_ingredient clear_category false", map[string]any{"name": "egg", "clear_category": false}, `{"name":"egg"}`),
		{
			"categorize_ingredients", "categorize_ingredients",
			map[string]any{"ingredient_ids": []string{id1, id2, id1}, "category_id": id2},
			"recipe", http.MethodPost, "/api/v1/ingredients/bulk-categorize",
			post("ingredient-bulk-categorize", `{"ingredient_ids":["`+id1+`","`+id2+`","`+id1+`"],"category_id":"`+id2+`"}`),
			204, "", `{"requested":3}`,
		},
		{
			"add_ingredient_alias", "add_ingredient_alias", map[string]any{"ingredient_id": id1, "name": "hen egg"},
			"recipe", http.MethodPost, "/api/v1/ingredients/" + id1 + "/aliases",
			post("ingredient-aliases", `{"name":"hen egg"}`), 201, ingredient, ingredientOut,
		},
		{
			"remove_ingredient_alias", "remove_ingredient_alias", map[string]any{"ingredient_id": id2, "alias_id": id1},
			"recipe", http.MethodDelete, "/api/v1/ingredients/" + id2 + "/aliases/" + id1, "", 204, "", deleted,
		},
		{
			"delete_ingredient", "delete_ingredient", map[string]any{"ingredient_id": id1},
			"recipe", http.MethodDelete, "/api/v1/ingredients/" + id1, "", 204, "", deleted,
		},
		{
			"merge_ingredients", "merge_ingredients",
			map[string]any{"source_ingredient_id": id1, "target_ingredient_id": id2},
			"recipe", http.MethodPost, "/api/v1/ingredients/" + id1 + "/reassign",
			post("ingredient-reassignments", `{"targetIngredientId":"`+id2+`"}`), 200,
			`{"meta":{"reassigned":7}}`, `{"reassigned":7}`,
		},
		{
			"create_category", "create_category", map[string]any{"name": "Dairy"},
			"category", http.MethodPost, "/api/v1/categories",
			post("categories", `{"name":"Dairy"}`), 201, category, categoryOut,
		},
		updateCategory("update_category name", map[string]any{"name": "Dairy"}, `{"name":"Dairy"}`),
		updateCategory("update_category sort_order", map[string]any{"sort_order": 0}, `{"sort_order":0}`),
		{
			"delete_category", "delete_category", map[string]any{"category_id": id1},
			"category", http.MethodDelete, "/api/v1/categories/" + id1, "", 204, "", deleted,
		},
	}
}

func TestCatalogWriteTools(t *testing.T) {
	for _, tc := range writeCases() {
		t.Run(tc.name, func(t *testing.T) {
			h := toolstest.New(t, "read_write")
			h.Handle(tc.service, tc.method+" "+tc.path, tc.status, tc.reply)

			text, isError := h.Call(tc.tool, tc.args)

			if isError {
				t.Fatalf("tool error: %s", text)
			}
			wantJSON(t, text, tc.want)
			reqs := h.Requests()
			if len(reqs) != 1 {
				t.Fatalf("requests = %d", len(reqs))
			}
			r := reqs[0]
			if r.Service != tc.service || r.Method != tc.method || r.Path != tc.path {
				t.Errorf("request = %s %s %s", r.Service, r.Method, r.Path)
			}
			if tc.body == "" {
				if r.Body != "" {
					t.Errorf("body = %s", r.Body)
				}
			} else {
				wantJSON(t, r.Body, tc.body)
			}
		})
	}
}

func TestCatalogWriteRegistry(t *testing.T) {
	destructive := []string{"delete_category", "delete_ingredient", "delete_recipe", "merge_ingredients", "remove_ingredient_alias"}
	shared := []string{
		"add_ingredient_alias", "categorize_ingredients", "create_category", "create_ingredient", "delete_category",
		"delete_ingredient", "merge_ingredients", "remove_ingredient_alias", "update_category", "update_ingredient",
	}
	want := append([]string{
		"create_recipe", "update_recipe", "delete_recipe", "restore_recipe", "resolve_recipe_ingredient", "renormalize_recipe",
	}, shared...)
	slices.Sort(want)

	var writes, destroys []string
	descriptions := map[string]string{}
	for _, tool := range toolstest.New(t, "read_write").Tools() {
		if tool.Annotations.ReadOnlyHint {
			continue
		}
		writes = append(writes, tool.Name)
		descriptions[tool.Name] = tool.Description
		if *tool.Annotations.DestructiveHint {
			destroys = append(destroys, tool.Name)
		}
	}
	slices.Sort(writes)
	slices.Sort(destroys)
	if !slices.Equal(writes, want) {
		t.Errorf("write tools = %v", writes)
	}
	if !slices.Equal(destroys, destructive) {
		t.Errorf("destructive tools = %v", destroys)
	}
	for _, name := range shared {
		if !strings.HasSuffix(descriptions[name], sharedSentence) {
			t.Errorf("%s: description %q", name, descriptions[name])
		}
	}
	prefix := "Moves every use of the source ingredient to the target, then permanently deletes the source. This cannot be undone."
	if !strings.HasPrefix(descriptions["merge_ingredients"], prefix) {
		t.Errorf("merge_ingredients: %q", descriptions["merge_ingredients"])
	}
	for name, fragment := range map[string]string{
		"categorize_ingredients":    "Unknown ingredient IDs are ignored",
		"delete_recipe":             "within 3 days",
		"renormalize_recipe":        "unknown recipe gives an empty list",
		"create_recipe":             "parse_recipe",
		"update_recipe":             "Omitted fields stay unchanged",
		"update_ingredient":         "Omitted fields stay unchanged",
		"update_category":           "Omitted fields stay unchanged",
		"resolve_recipe_ingredient": sharedSentence,
		"delete_ingredient":         "lose their link and become unresolved, and its aliases are deleted",
		"delete_category":           "are not moved, so categorize them again first or afterwards",
	} {
		if !strings.Contains(descriptions[name], fragment) {
			t.Errorf("%s: description lacks %q", name, fragment)
		}
	}
}

// An empty classification clears the stored one, and the description says so.
func TestUpdateRecipe_ClearsClassification(t *testing.T) {
	path := "/api/v1/recipes/" + id1
	h := toolstest.New(t, "read_write")
	h.Handle("recipe", "GET "+path, 200, single("recipes", `{"plannerConfig":{"classification":"lunch","minGapDays":7}}`))
	h.Handle("recipe", "PATCH "+path, 200, single("recipes", `{"title":"Soup"}`))

	text, isError := h.Call("update_recipe", map[string]any{
		"recipe_id": id1, "planner_config": map[string]any{"classification": ""},
	})

	if isError {
		t.Fatalf("tool error: %s", text)
	}
	wantJSON(t, h.Requests()[1].Body, `{"data":{"type":"recipes","id":"`+id1+
		`","attributes":{"plannerConfig":{"classification":"","minGapDays":7}}}}`)
	for _, tool := range h.Tools() {
		if tool.Name == "update_recipe" && !strings.Contains(tool.Description, "planner_config.classification \"\" clears it") {
			t.Errorf("description %q", tool.Description)
		}
	}
}

func TestUpdateRecipe_PreservesPlannerConfig(t *testing.T) {
	path := "/api/v1/recipes/" + id1
	patchBody := func(config string) string {
		return `{"data":{"type":"recipes","id":"` + id1 + `","attributes":{"plannerConfig":` + config + `}}}`
	}
	for name, tc := range map[string]struct {
		current, want string
	}{
		"all five": {
			`{"title":"Soup","plannerConfig":{"classification":"lunch","servingsYield":4,"eatWithinDays":3,"minGapDays":7,"maxConsecutiveDays":2}}`,
			`{"classification":"dinner","servingsYield":4,"eatWithinDays":3,"minGapDays":7,"maxConsecutiveDays":2}`,
		},
		"none yet": {`{"title":"Soup"}`, `{"classification":"dinner"}`},
	} {
		t.Run(name, func(t *testing.T) {
			h := toolstest.New(t, "read_write")
			h.Handle("recipe", "GET "+path, 200, single("recipes", tc.current))
			h.Handle("recipe", "PATCH "+path, 200, single("recipes", `{"title":"Soup"}`))

			text, isError := h.Call("update_recipe", map[string]any{
				"recipe_id": id1, "planner_config": map[string]any{"classification": "dinner"},
			})

			if isError {
				t.Fatalf("tool error: %s", text)
			}
			reqs := h.Requests()
			if len(reqs) != 2 || reqs[0].Method != http.MethodGet || reqs[1].Method != http.MethodPatch {
				t.Fatalf("requests = %v", reqs)
			}
			wantJSON(t, reqs[1].Body, patchBody(tc.want))
		})
	}

	t.Run("failed read", func(t *testing.T) {
		h := toolstest.New(t, "read_write")
		h.Handle("recipe", "GET "+path, 404, `{"errors":[{"detail":"Recipe not found"}]}`)

		text, isError := h.Call("update_recipe", map[string]any{
			"recipe_id": id1, "planner_config": map[string]any{"min_gap_days": 1},
		})

		if !isError || text != "404: Recipe not found" || len(h.Requests()) != 1 {
			t.Fatalf("got %v %q, %d requests", isError, text, len(h.Requests()))
		}
	})

	t.Run("without planner_config", func(t *testing.T) {
		h := toolstest.New(t, "read_write")
		h.Handle("recipe", "PATCH "+path, 200, single("recipes", `{"title":"Soup"}`))

		if text, isError := h.Call("update_recipe", map[string]any{"recipe_id": id1, "title": "Soup"}); isError {
			t.Fatalf("tool error: %s", text)
		}

		reqs := h.Requests()
		if len(reqs) != 1 {
			t.Fatalf("requests = %v", reqs)
		}
		wantJSON(t, reqs[0].Body, `{"data":{"type":"recipes","id":"`+id1+`","attributes":{"title":"Soup"}}}`)
	})
}

func TestCatalogWriteRefusals(t *testing.T) {
	ids := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = uuid.NewString()
		}
		return out
	}
	noFields := "no fields to update"
	blankTags := "tags holds only blank values; send an empty list to remove all tags"
	cleared := func(field string) string { return field + " cannot be cleared; omit it to leave it unchanged" }
	empty := func(field string) string { return field + " must not be empty" }
	type refusal struct {
		tool string
		args map[string]any
		want string
	}
	cases := []refusal{
		{"update_recipe", map[string]any{"recipe_id": id1}, noFields},
		{"update_recipe", map[string]any{"recipe_id": id1, "planner_config": map[string]any{}, "tags": nil}, noFields},
		{"update_ingredient", map[string]any{"ingredient_id": id1}, noFields},
		{"update_ingredient", map[string]any{"ingredient_id": id1, "clear_category": false}, noFields},
		{"update_category", map[string]any{"category_id": id1}, noFields},
		{"update_recipe", map[string]any{"recipe_id": id1, "tags": []string{"a"}, "source": "s"},
			"Send tags and source in separate calls: tags are ignored when source changes."},
		{"update_recipe", map[string]any{"recipe_id": id1, "tags": []string{}, "source": "s"},
			"Send tags and source in separate calls: tags are ignored when source changes."},
		{"update_ingredient", map[string]any{"ingredient_id": id1, "clear_category": true, "category_id": id2},
			"category_id cannot be combined with clear_category"},
		{"update_ingredient", map[string]any{"ingredient_id": id1, "unit_family": "length"},
			"unit_family must be one of: count, weight, volume"},
		{"create_ingredient", map[string]any{"name": "egg", "unit_family": ""},
			"unit_family must be one of: count, weight, volume"},
		{"create_ingredient", map[string]any{"name": "egg", "category_id": "x"}, "category_id must be a valid ID"},
		{"merge_ingredients", map[string]any{"source_ingredient_id": id1, "target_ingredient_id": strings.ToUpper(id1)},
			"source_ingredient_id and target_ingredient_id must differ"},
		{"categorize_ingredients", map[string]any{"ingredient_ids": []string{}, "category_id": id1},
			"ingredient_ids must hold 1 to 200 IDs"},
		{"categorize_ingredients", map[string]any{"ingredient_ids": ids(201), "category_id": id1},
			"ingredient_ids must hold 1 to 200 IDs"},
		{"categorize_ingredients", map[string]any{"ingredient_ids": []string{id1, "secret"}, "category_id": id1},
			"ingredient_ids[1] must be a valid ID"},
		{"create_recipe", map[string]any{"title": " ", "source": "s"}, empty("title")},
		{"create_recipe", map[string]any{"title": "t", "source": ""}, empty("source")},
		{"create_ingredient", map[string]any{"name": " "}, empty("name")},
		{"create_recipe", map[string]any{"title": "t", "source": "s", "tags": []string{" ", ""}}, blankTags},
		{"update_recipe", map[string]any{"recipe_id": id1, "tags": []string{"\t"}}, blankTags},
		{"create_category", map[string]any{"name": ""}, empty("name")},
		{"add_ingredient_alias", map[string]any{"ingredient_id": id1, "name": "  "}, empty("name")},
		{"delete_recipe", map[string]any{"recipe_id": "x"}, "recipe_id must be a valid ID"},
		{"restore_recipe", map[string]any{"recipe_id": "x"}, "recipe_id must be a valid ID"},
		{"renormalize_recipe", map[string]any{"recipe_id": "x"}, "recipe_id must be a valid ID"},
		{"resolve_recipe_ingredient", map[string]any{"recipe_id": id1, "recipe_ingredient_id": "..", "ingredient_id": id1, "save_as_alias": true},
			"recipe_ingredient_id must be a valid ID"},
		{"remove_ingredient_alias", map[string]any{"ingredient_id": id1, "alias_id": ".."}, "alias_id must be a valid ID"},
		{"delete_ingredient", map[string]any{"ingredient_id": ".."}, "ingredient_id must be a valid ID"},
		{"delete_category", map[string]any{"category_id": ".."}, "category_id must be a valid ID"},
	}
	for _, blank := range []struct {
		tool, idField string
		fields        []string
	}{
		{"update_recipe", "recipe_id", []string{"title", "description", "source", "source_url"}},
		{"update_ingredient", "ingredient_id", []string{"name", "display_name", "unit_family"}},
		{"update_category", "category_id", []string{"name"}},
	} {
		for _, field := range blank.fields {
			for _, value := range []string{"", " \t"} {
				cases = append(cases, refusal{blank.tool, map[string]any{blank.idField: id1, field: value}, cleared(field)})
			}
		}
	}

	for i, tc := range cases {
		t.Run(strconv.Itoa(i)+" "+tc.tool, func(t *testing.T) {
			h := toolstest.New(t, "read_write")

			text, isError := h.Call(tc.tool, tc.args)

			if !isError || text != tc.want {
				t.Errorf("got %v %q, want %q", isError, text, tc.want)
			}
			if n := len(h.Requests()); n != 0 {
				t.Errorf("requests = %d", n)
			}
		})
	}
}
