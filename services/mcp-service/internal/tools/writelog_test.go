package tools_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools/toolstest"
)

// marked fills every free-text argument of the named call with a marker.
var marked = map[string]map[string]any{
	"create_recipe": {
		"title": "TITLE-MARKER", "source": "SOURCE-MARKER", "description": "DESCRIPTION-MARKER",
		"source_url": "URL-MARKER", "tags": []string{"TAG-MARKER"},
		"planner_config": map[string]any{"classification": "CLASS-MARKER"},
	},
	"update_recipe": {
		"title": "TITLE-MARKER", "source": "SOURCE-MARKER", "description": "DESCRIPTION-MARKER",
		"source_url": "URL-MARKER", "planner_config": map[string]any{"classification": "CLASS-MARKER"},
	},
	"update_recipe tags":   {"recipe_id": id1, "tags": []string{"TAG-MARKER"}},
	"create_ingredient":    {"name": "NAME-MARKER", "display_name": "DISPLAY-MARKER"},
	"update_ingredient":    {"name": "NAME-MARKER", "display_name": "DISPLAY-MARKER"},
	"add_ingredient_alias": {"name": "NAME-MARKER"},
	"create_category":      {"name": "NAME-MARKER"},
	"update_category":      {"name": "NAME-MARKER"},

	"create_meal_plan":      {"name": "NAME-MARKER"},
	"update_meal_plan":      {"name": "NAME-MARKER"},
	"add_meal_plan_item":    {"notes": "NOTES-MARKER"},
	"update_meal_plan_item": {"notes": "NOTES-MARKER"},
	"create_shopping_list":  {"name": "NAME-MARKER"},
	"rename_shopping_list":  {"name": "NAME-MARKER"},
	"add_shopping_items":    {"items": []any{map[string]any{"name": "NAME-MARKER", "quantity": "QUANTITY-MARKER"}}},
	"update_shopping_item":  {"name": "NAME-MARKER", "quantity": "QUANTITY-MARKER"},
}

// wantTargets is what each write tool logs for its row in writeCases, whose
// replies all carry id1.
var wantTargets = map[string]tools.Targets{
	"create_recipe":             {"recipe_id": id1},
	"update_recipe":             {"recipe_id": id1},
	"delete_recipe":             {"recipe_id": id1},
	"restore_recipe":            {"recipe_id": id1},
	"resolve_recipe_ingredient": {"recipe_id": id1, "recipe_ingredient_id": id2, "ingredient_id": id1},
	"renormalize_recipe":        {"recipe_id": id1},
	"create_ingredient":         {"ingredient_id": id1},
	"update_ingredient":         {"ingredient_id": id1},
	"categorize_ingredients":    {"ingredient_ids": []string{id1, id2, id1}, "category_id": id2},
	"add_ingredient_alias":      {"ingredient_id": id1},
	"remove_ingredient_alias":   {"ingredient_id": id2, "alias_id": id1},
	"delete_ingredient":         {"ingredient_id": id1},
	"merge_ingredients":         {"source_ingredient_id": id1, "target_ingredient_id": id2},
	"create_category":           {"category_id": id1},
	"update_category":           {"category_id": id1},
	"delete_category":           {"category_id": id1},

	"create_meal_plan":                  {"plan_id": id1},
	"update_meal_plan":                  {"plan_id": id1},
	"duplicate_meal_plan":               {"source_plan_id": id2, "plan_id": id1},
	"set_meal_plan_lock":                {"plan_id": id1},
	"add_meal_plan_item":                {"plan_id": id2, "recipe_id": id1, "item_id": id1},
	"update_meal_plan_item":             {"plan_id": id2, "item_id": id1},
	"remove_meal_plan_item":             {"plan_id": id2, "item_id": id1},
	"create_shopping_list":              {"list_id": id1},
	"rename_shopping_list":              {"list_id": id1},
	"set_shopping_list_archived":        {"list_id": id1},
	"delete_shopping_list":              {"list_id": id1},
	"add_shopping_items":                {"list_id": id2, "item_ids": []string{id1}},
	"update_shopping_item":              {"list_id": id2, "item_id": id1},
	"check_shopping_item":               {"list_id": id2, "item_id": id1},
	"uncheck_all_shopping_items":        {"list_id": id1},
	"remove_shopping_item":              {"list_id": id2, "item_id": id1},
	"import_meal_plan_to_shopping_list": {"list_id": id2, "plan_id": id1},
}

func TestWriteLog_FieldsAndNoContent(t *testing.T) {
	cases := map[string]writeCase{}
	for _, tc := range append(writeCases(), planShoppingCases()...) {
		if _, ok := cases[tc.tool]; !ok {
			cases[tc.tool] = tc // the first row of each tool
		}
	}
	if len(cases) != len(wantTargets) {
		t.Fatalf("%d tools with a case, %d with targets", len(cases), len(wantTargets))
	}
	for name := range marked {
		if _, ok := cases[name]; !ok {
			tc := cases[strings.Fields(name)[0]]
			tc.args = nil
			cases[name] = tc
		}
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := toolstest.New(t, "read_write")
			reply := `{"data":{"type":"x","id":"` + id1 + `","attributes":{"name":"REPLY-MARKER"}},"meta":{"reassigned":1,"note":"META-MARKER"}}`
			if tc.tool == "renormalize_recipe" {
				reply = unpaged("x", `{"name":"REPLY-MARKER"}`)
			}
			h.Handle(tc.service, tc.method+" "+tc.path, 200, reply)
			if tc.tool == "update_recipe" {
				h.Handle("recipe", "GET "+tc.path, 200, reply)
			}

			args := map[string]any{}
			for k, v := range tc.args {
				args[k] = v
			}
			for k, v := range marked[name] {
				args[k] = v
			}
			if name == "update_recipe" {
				args["recipe_id"] = id1
			}

			if text, isError := h.Call(tc.tool, args); isError {
				t.Fatalf("tool error: %s", text)
			}

			logs := h.Logs()
			if len(logs) != 1 {
				t.Fatalf("log entries = %d", len(logs))
			}
			e := logs[0]
			if e.Message != "mcp_write" || e.Level != logrus.InfoLevel {
				t.Fatalf("entry = %s %q", e.Level, e.Message)
			}
			var keys []string
			for k := range e.Data {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			want := []string{"duration_ms", "household_id", "key_id", "outcome", "request_id", "targets", "tenant_id", "tool", "user_id"}
			if tc.tool == "add_shopping_items" {
				want = append(want, "attempted", "succeeded")
				slices.Sort(want)
			}
			if !slices.Equal(keys, want) {
				t.Errorf("fields = %v", keys)
			}
			p := h.Principal
			for k, v := range map[string]any{
				"request_id": toolstest.RequestID, "key_id": p.KeyID.String(), "user_id": p.UserID.String(),
				"tenant_id": p.TenantID.String(), "household_id": p.HouseholdID.String(),
				"tool": tc.tool, "outcome": "ok",
			} {
				if e.Data[k] != v {
					t.Errorf("%s = %v, want %v", k, e.Data[k], v)
				}
			}
			if !reflect.DeepEqual(e.Data["targets"], wantTargets[tc.tool]) {
				t.Errorf("targets = %#v, want %#v", e.Data["targets"], wantTargets[tc.tool])
			}
			line, err := e.String()
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"MARKER", p.Token, "hh_"} {
				if strings.Contains(strings.ToUpper(line), strings.ToUpper(secret)) {
					t.Errorf("log holds %q: %s", secret, line)
				}
			}
		})
	}
}

// A list refused for its size is not logged, so that the line stays bounded.
func TestWriteLog_RefusedBulkListIsOmitted(t *testing.T) {
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = id1
	}
	h := toolstest.New(t, "read_write")

	h.Call("categorize_ingredients", map[string]any{"ingredient_ids": ids, "category_id": id2})

	logs := h.Logs()
	if len(logs) != 1 || !reflect.DeepEqual(logs[0].Data["targets"], tools.Targets{"category_id": id2}) {
		t.Fatalf("entries = %v", logs)
	}
}

// A read logs nothing, unless a service fails.
func TestDownstreamFailureLog(t *testing.T) {
	for status, logged := range map[int]bool{404: false, 500: true, 503: true} {
		h := toolstest.New(t, "read")
		h.Handle("recipe", "GET /api/v1/recipes/"+id1, status, `{"errors":[{"detail":"MESSAGE-MARKER"}]}`)

		h.Call("get_recipe", map[string]any{"recipe_id": id1})

		logs := h.Logs()
		if !logged {
			if len(logs) != 0 {
				t.Errorf("%d: %d entries", status, len(logs))
			}
			continue
		}
		if len(logs) != 1 || logs[0].Level != logrus.WarnLevel || logs[0].Message != "downstream request failed" {
			t.Fatalf("%d: entries = %v", status, logs)
		}
		want := logrus.Fields{
			"request_id": toolstest.RequestID, "key_id": h.Principal.KeyID.String(),
			"tool": "get_recipe", "status": status,
		}
		if !reflect.DeepEqual(logs[0].Data, want) {
			t.Errorf("%d: fields = %v", status, logs[0].Data)
		}
	}
}
