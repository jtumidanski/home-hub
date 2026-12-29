package tools_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools/toolstest"
)

// The tables of PRD 4.4, listed literally: this is the contract All() is held
// to. readTools is the read table.
var prdWriteTools = []string{
	"create_recipe", "update_recipe", "delete_recipe", "restore_recipe",
	"resolve_recipe_ingredient", "renormalize_recipe",
	"create_ingredient", "update_ingredient", "categorize_ingredients",
	"add_ingredient_alias", "remove_ingredient_alias", "delete_ingredient", "merge_ingredients",
	"create_category", "update_category", "delete_category",
	"create_meal_plan", "update_meal_plan", "duplicate_meal_plan", "set_meal_plan_lock",
	"add_meal_plan_item", "update_meal_plan_item", "remove_meal_plan_item",
	"create_shopping_list", "rename_shopping_list", "set_shopping_list_archived", "delete_shopping_list",
	"add_shopping_items", "update_shopping_item", "check_shopping_item",
	"uncheck_all_shopping_items", "remove_shopping_item", "import_meal_plan_to_shopping_list",
}

var prdDestructiveTools = []string{
	"delete_recipe", "remove_ingredient_alias", "delete_ingredient", "merge_ingredients", "delete_category",
	"remove_meal_plan_item", "delete_shopping_list", "remove_shopping_item",
}

// sharedDataTools change ingredients or categories.
var sharedDataTools = []string{
	"create_ingredient", "update_ingredient", "categorize_ingredients", "add_ingredient_alias",
	"remove_ingredient_alias", "delete_ingredient", "merge_ingredients",
	"create_category", "update_category", "delete_category",
}

func sorted(names ...[]string) []string {
	out := slices.Concat(names...)
	slices.Sort(out)
	return out
}

func TestRegistryMatchesPRD(t *testing.T) {
	if len(readTools) != 16 || len(prdWriteTools) != 33 || len(prdDestructiveTools) != 8 {
		t.Fatalf("lists hold %d read, %d write, %d destructive", len(readTools), len(prdWriteTools), len(prdDestructiveTools))
	}
	var names, writes, destructive []string
	for _, def := range tools.All() {
		names = append(names, def.Name)
		if def.Write {
			writes = append(writes, def.Name)
		}
		if def.Destructive {
			destructive = append(destructive, def.Name)
		}
	}
	if got, want := sorted(names), sorted(readTools, prdWriteTools); !slices.Equal(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}
	if got, want := sorted(writes), sorted(prdWriteTools); !slices.Equal(got, want) {
		t.Errorf("write tools = %v, want %v", got, want)
	}
	if got, want := sorted(destructive), sorted(prdDestructiveTools); !slices.Equal(got, want) {
		t.Errorf("destructive tools = %v, want %v", got, want)
	}
}

func TestRegistryAnnotationsAndSchemas(t *testing.T) {
	for _, tool := range toolstest.New(t, "read_write").Tools() {
		a := tool.Annotations
		if a == nil || a.DestructiveHint == nil || a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Fatalf("%s: annotations = %+v", tool.Name, a)
		}
		if a.ReadOnlyHint == slices.Contains(prdWriteTools, tool.Name) {
			t.Errorf("%s: read only = %v", tool.Name, a.ReadOnlyHint)
		}
		if *a.DestructiveHint != slices.Contains(prdDestructiveTools, tool.Name) {
			t.Errorf("%s: destructive = %v", tool.Name, *a.DestructiveHint)
		}
		if tool.Description == "" {
			t.Errorf("%s: no description", tool.Name)
		}
		if slices.Contains(sharedDataTools, tool.Name) && !strings.HasSuffix(tool.Description, sharedSentence) {
			t.Errorf("%s: description %q", tool.Name, tool.Description)
		}

		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		if schema["type"] != "object" {
			t.Errorf("%s: input schema type %v", tool.Name, schema["type"])
		}
		for _, name := range propertyNames(schema) {
			if name == "tenant_id" || name == "household_id" || name == "user_id" {
				t.Errorf("%s accepts %s", tool.Name, name)
			}
		}
	}
}

func TestToolListsByAccessLevel(t *testing.T) {
	for level, want := range map[string][]string{
		"read":       sorted(readTools),
		"read_write": sorted(readTools, prdWriteTools),
	} {
		var names []string
		for _, tool := range toolstest.New(t, level).Tools() {
			names = append(names, tool.Name)
		}
		if got := sorted(names); !slices.Equal(got, want) {
			t.Errorf("%s: tools = %v", level, got)
		}
	}

	t.Run("read key calls a write tool", func(t *testing.T) {
		h := toolstest.New(t, "read")

		// The read server holds no write tool, so the SDK refuses the name.
		res, err := h.CallRaw("delete_recipe", map[string]any{"recipe_id": id1})

		if err == nil && !res.IsError {
			t.Error("delete_recipe succeeded")
		}
		if n := len(h.Requests()); n != 0 {
			t.Errorf("requests = %d", n)
		}
	})
}
