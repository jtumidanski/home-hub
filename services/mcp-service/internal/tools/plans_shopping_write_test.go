package tools_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools/toolstest"
)

// planShoppingCases has a row for each meal plan and shopping write tool. Every
// reply of one resource carries id1.
func planShoppingCases() []writeCase {
	plan := single("plans", `{"name":"Week"}`)
	planOut := singleOut(`"name":"Week"`)
	item := single("plan-items", `{"slot":"dinner"}`)
	itemOut := singleOut(`"slot":"dinner"`)
	list := single("shopping-lists", `{"name":"Weekly"}`)
	listOut := singleOut(`"name":"Weekly"`)
	entry := single("shopping-items", `{"name":"Milk"}`)
	entryOut := singleOut(`"name":"Milk"`)
	deleted := `{"id":"` + id1 + `","deleted":true}`
	post := func(typ, attrs string) string { return `{"data":{"type":"` + typ + `","attributes":` + attrs + `}}` }
	patch := func(typ, attrs string) string {
		return `{"data":{"type":"` + typ + `","id":"` + id1 + `","attributes":` + attrs + `}}`
	}
	bare := func(typ string) string { return `{"data":{"type":"` + typ + `"}}` }

	const plans, lists = "/api/v1/meals/plans", "/api/v1/shopping/lists"
	items := plans + "/" + id2 + "/items"
	entries := lists + "/" + id2 + "/items"

	updatePlanItem := func(name string, args map[string]any, attrs string) writeCase {
		args["plan_id"], args["item_id"] = id2, id1
		return writeCase{
			name, "update_meal_plan_item", args, "recipe", http.MethodPatch, items + "/" + id1,
			patch("plan-items", attrs), 200, item, itemOut,
		}
	}
	updateEntry := func(name string, args map[string]any, attrs string) writeCase {
		args["list_id"], args["item_id"] = id2, id1
		return writeCase{
			name, "update_shopping_item", args, "shopping", http.MethodPatch, entries + "/" + id1,
			patch("shopping-items", attrs), 200, entry, entryOut,
		}
	}
	check := func(checked bool) writeCase {
		value := strconv.FormatBool(checked)
		return writeCase{
			"check_shopping_item " + value, "check_shopping_item",
			map[string]any{"list_id": id2, "item_id": id1, "checked": checked},
			"shopping", http.MethodPatch, entries + "/" + id1 + "/check",
			patch("shopping-items", `{"checked":`+value+`}`), 200, entry, entryOut,
		}
	}

	return []writeCase{
		{
			"create_meal_plan", "create_meal_plan",
			map[string]any{"starts_on": "2026-03-02"},
			"recipe", http.MethodPost, plans, post("plans", `{"starts_on":"2026-03-02"}`), 201, plan, planOut,
		},
		{
			"create_meal_plan named", "create_meal_plan",
			map[string]any{"starts_on": "2026-03-02", "name": "Week"},
			"recipe", http.MethodPost, plans, post("plans", `{"starts_on":"2026-03-02","name":"Week"}`), 201, plan, planOut,
		},
		{
			"update_meal_plan", "update_meal_plan",
			map[string]any{"plan_id": id1, "name": "Week"},
			"recipe", http.MethodPatch, plans + "/" + id1, patch("plans", `{"name":"Week"}`), 200, plan, planOut,
		},
		{
			"duplicate_meal_plan", "duplicate_meal_plan",
			map[string]any{"plan_id": id2, "starts_on": "2026-03-09"},
			"recipe", http.MethodPost, plans + "/" + id2 + "/duplicate",
			post("plans", `{"starts_on":"2026-03-09"}`), 201, plan, planOut,
		},
		{
			"set_meal_plan_lock true", "set_meal_plan_lock",
			map[string]any{"plan_id": id1, "locked": true},
			"recipe", http.MethodPost, plans + "/" + id1 + "/lock", "", 200, plan, planOut,
		},
		{
			"set_meal_plan_lock false", "set_meal_plan_lock",
			map[string]any{"plan_id": id1, "locked": false},
			"recipe", http.MethodPost, plans + "/" + id1 + "/unlock", "", 200, plan, planOut,
		},
		{
			"add_meal_plan_item", "add_meal_plan_item",
			map[string]any{"plan_id": id2, "recipe_id": id1, "day": "2026-03-02", "slot": "dinner"},
			"recipe", http.MethodPost, items,
			post("plan-items", `{"recipe_id":"`+id1+`","day":"2026-03-02","slot":"dinner"}`), 201, item, itemOut,
		},
		{
			"add_meal_plan_item full", "add_meal_plan_item",
			map[string]any{
				"plan_id": id2, "recipe_id": id1, "day": "2026-03-02", "slot": "side",
				"serving_multiplier": 1.5, "planned_servings": 6, "notes": "", "position": 0,
			},
			"recipe", http.MethodPost, items,
			post("plan-items", `{"recipe_id":"`+id1+`","day":"2026-03-02","slot":"side",
				"serving_multiplier":1.5,"planned_servings":6,"notes":"","position":0}`), 201, item, itemOut,
		},
		updatePlanItem("update_meal_plan_item day", map[string]any{"day": "2026-03-03"}, `{"day":"2026-03-03"}`),
		updatePlanItem("update_meal_plan_item slot", map[string]any{"slot": "snack"}, `{"slot":"snack"}`),
		updatePlanItem("update_meal_plan_item servings",
			map[string]any{"serving_multiplier": 2, "planned_servings": 3}, `{"serving_multiplier":2,"planned_servings":3}`),
		updatePlanItem("update_meal_plan_item clear notes", map[string]any{"notes": "", "day": nil}, `{"notes":""}`),
		updatePlanItem("update_meal_plan_item position", map[string]any{"position": 2}, `{"position":2}`),
		{
			"remove_meal_plan_item", "remove_meal_plan_item",
			map[string]any{"plan_id": id2, "item_id": id1},
			"recipe", http.MethodDelete, items + "/" + id1, "", 204, "", deleted,
		},
		{
			"create_shopping_list", "create_shopping_list",
			map[string]any{"name": "Weekly"},
			"shopping", http.MethodPost, lists, post("shopping-lists", `{"name":"Weekly"}`), 201, list, listOut,
		},
		{
			"rename_shopping_list", "rename_shopping_list",
			map[string]any{"list_id": id1, "name": "Weekly"},
			"shopping", http.MethodPatch, lists + "/" + id1, patch("shopping-lists", `{"name":"Weekly"}`), 200, list, listOut,
		},
		{
			"set_shopping_list_archived true", "set_shopping_list_archived",
			map[string]any{"list_id": id1, "archived": true},
			"shopping", http.MethodPost, lists + "/" + id1 + "/archive", bare("shopping-lists"), 200, list, listOut,
		},
		{
			"set_shopping_list_archived false", "set_shopping_list_archived",
			map[string]any{"list_id": id1, "archived": false},
			"shopping", http.MethodPost, lists + "/" + id1 + "/unarchive", bare("shopping-lists"), 200, list, listOut,
		},
		{
			"delete_shopping_list", "delete_shopping_list",
			map[string]any{"list_id": id1},
			"shopping", http.MethodDelete, lists + "/" + id1, "", 204, "", deleted,
		},
		{
			"add_shopping_items", "add_shopping_items",
			map[string]any{"list_id": id2, "items": []any{map[string]any{"name": "Milk", "quantity": "1 l", "category_id": id2}}},
			"shopping", http.MethodPost, entries,
			post("shopping-items", `{"name":"Milk","quantity":"1 l","category_id":"`+id2+`"}`), 201, entry,
			`{"attempted":1,"added":1,"results":[{"index":0,"name":"Milk","status":"added","id":"` + id1 + `"}]}`,
		},
		updateEntry("update_shopping_item name", map[string]any{"name": "Milk"}, `{"name":"Milk"}`),
		updateEntry("update_shopping_item clear quantity", map[string]any{"quantity": "", "name": nil}, `{"quantity":""}`),
		updateEntry("update_shopping_item category", map[string]any{"category_id": id2}, `{"category_id":"`+id2+`"}`),
		updateEntry("update_shopping_item position", map[string]any{"position": 4}, `{"position":4}`),
		check(true),
		check(false),
		{
			"uncheck_all_shopping_items", "uncheck_all_shopping_items",
			map[string]any{"list_id": id1},
			"shopping", http.MethodPost, lists + "/" + id1 + "/items/uncheck-all", bare("shopping-lists"), 200, list, listOut,
		},
		{
			"remove_shopping_item", "remove_shopping_item",
			map[string]any{"list_id": id2, "item_id": id1},
			"shopping", http.MethodDelete, entries + "/" + id1, "", 204, "", deleted,
		},
		{
			"import_meal_plan_to_shopping_list", "import_meal_plan_to_shopping_list",
			map[string]any{"list_id": id2, "plan_id": id1},
			"shopping", http.MethodPost, lists + "/" + id2 + "/import/meal-plan",
			post("shopping-list-imports", `{"plan_id":"`+id1+`"}`), 200, list, listOut,
		},
	}
}

func TestPlanShoppingWriteTools(t *testing.T) {
	for _, tc := range planShoppingCases() {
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

func TestPlanShoppingWriteRefusals(t *testing.T) {
	entries := func(values ...map[string]any) []any {
		out := []any{}
		for _, v := range values {
			out = append(out, v)
		}
		return out
	}
	named := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = map[string]any{"name": "Milk"}
		}
		return out
	}
	empty := func(field string) string { return field + " must not be empty" }
	date := func(field string) string { return field + " must be a date in YYYY-MM-DD format" }
	invalid := func(field string) string { return field + " must be a valid ID" }
	const slots = "slot must be one of: breakfast, lunch, dinner, snack, side"
	add := func(extra map[string]any) map[string]any {
		args := map[string]any{"plan_id": id1, "recipe_id": id2, "day": "2026-03-02", "slot": "lunch"}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	update := func(extra map[string]any) map[string]any {
		args := map[string]any{"plan_id": id1, "item_id": id2}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	entry := func(extra map[string]any) map[string]any {
		args := map[string]any{"list_id": id1, "item_id": id2}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}

	for i, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"create_meal_plan", map[string]any{"starts_on": "soon"}, date("starts_on")},
		{"create_meal_plan", map[string]any{"starts_on": "2026-03-02", "name": " "}, empty("name")},
		{"update_meal_plan", map[string]any{"plan_id": id1, "name": ""}, empty("name")},
		{"update_meal_plan", map[string]any{"plan_id": "x", "name": "n"}, invalid("plan_id")},
		{"duplicate_meal_plan", map[string]any{"plan_id": id1, "starts_on": ""}, date("starts_on")},
		{"duplicate_meal_plan", map[string]any{"plan_id": "x", "starts_on": "2026-03-02"}, invalid("plan_id")},
		{"set_meal_plan_lock", map[string]any{"plan_id": "..", "locked": true}, invalid("plan_id")},
		{"add_meal_plan_item", add(map[string]any{"slot": "brunch"}), slots},
		{"add_meal_plan_item", add(map[string]any{"slot": ""}), slots},
		{"add_meal_plan_item", add(map[string]any{"day": ""}), date("day")},
		{"add_meal_plan_item", add(map[string]any{"recipe_id": "x"}), invalid("recipe_id")},
		{"add_meal_plan_item", add(map[string]any{"plan_id": "x"}), invalid("plan_id")},
		{"update_meal_plan_item", update(nil), "no fields to update"},
		{"update_meal_plan_item", update(map[string]any{"day": nil, "notes": nil}), "no fields to update"},
		{"update_meal_plan_item", update(map[string]any{"slot": "brunch"}), slots},
		{"update_meal_plan_item", update(map[string]any{"slot": ""}), slots},
		{"update_meal_plan_item", update(map[string]any{"day": ""}), date("day")},
		{"update_meal_plan_item", update(map[string]any{"item_id": "x"}), invalid("item_id")},
		{"remove_meal_plan_item", map[string]any{"plan_id": id1, "item_id": ".."}, invalid("item_id")},
		{"create_shopping_list", map[string]any{"name": " "}, empty("name")},
		{"rename_shopping_list", map[string]any{"list_id": id1, "name": ""}, empty("name")},
		{"set_shopping_list_archived", map[string]any{"list_id": "x", "archived": true}, invalid("list_id")},
		{"delete_shopping_list", map[string]any{"list_id": ".."}, invalid("list_id")},
		{"add_shopping_items", map[string]any{"list_id": "x", "items": named(1)}, invalid("list_id")},
		{"add_shopping_items", map[string]any{"list_id": id1, "items": entries()}, "items must hold 1 to 100 entries"},
		{"add_shopping_items", map[string]any{"list_id": id1, "items": named(101)}, "items must hold 1 to 100 entries"},
		{"add_shopping_items", map[string]any{
			"list_id": id1,
			"items":   entries(map[string]any{"name": "Milk"}, map[string]any{"name": " "}),
		}, empty("items[1].name")},
		{
			"add_shopping_items",
			map[string]any{
				"list_id": id1,
				"items":   entries(map[string]any{"name": "Milk"}, map[string]any{"name": "Eggs", "category_id": "secret"}),
			},
			invalid("items[1].category_id"),
		},
		{"update_shopping_item", entry(nil), "no fields to update"},
		{"update_shopping_item", entry(map[string]any{"name": " "}), empty("name")},
		{"update_shopping_item", entry(map[string]any{"category_id": ""}), invalid("category_id")},
		{"check_shopping_item", entry(map[string]any{"item_id": "x", "checked": true}), invalid("item_id")},
		{"uncheck_all_shopping_items", map[string]any{"list_id": "x"}, invalid("list_id")},
		{"remove_shopping_item", entry(map[string]any{"list_id": "x"}), invalid("list_id")},
		{"import_meal_plan_to_shopping_list", map[string]any{"list_id": id1, "plan_id": "x"}, invalid("plan_id")},
	} {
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

// Leaving a boolean out must not pick the false endpoint.
func TestBooleanArgumentsAreRequired(t *testing.T) {
	for tool, tc := range map[string]struct {
		field string
		args  map[string]any
	}{
		"set_meal_plan_lock":         {"locked", map[string]any{"plan_id": id1}},
		"set_shopping_list_archived": {"archived", map[string]any{"list_id": id1}},
		"check_shopping_item":        {"checked", map[string]any{"list_id": id1, "item_id": id2}},
	} {
		for name, value := range map[string][]any{"omitted": nil, "null": {nil}} {
			t.Run(tool+" "+name, func(t *testing.T) {
				h := toolstest.New(t, "read_write")
				args := map[string]any{}
				for k, v := range tc.args {
					args[k] = v
				}
				if value != nil {
					args[tc.field] = value[0]
				}

				text, isError := h.Call(tool, args)

				if !isError || !strings.Contains(text, tc.field) {
					t.Errorf("got %v %q", isError, text)
				}
				if n := len(h.Requests()); n != 0 {
					t.Errorf("requests = %d", n)
				}
			})
		}
	}
}

func TestLockedPlanConflictReachesTheAgent(t *testing.T) {
	h := toolstest.New(t, "read_write")
	h.Handle("recipe", "POST /api/v1/meals/plans/"+id1+"/lock", 409, `{"errors":[{"detail":"Plan is already locked"}]}`)

	text, isError := h.Call("set_meal_plan_lock", map[string]any{"plan_id": id1, "locked": true})

	if !isError || text != "409: Plan is already locked" {
		t.Fatalf("got %v %q", isError, text)
	}
}

type itemOutcome struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Status string `json:"status"`
	ID     string `json:"id"`
	Error  string `json:"error"`
}

type itemsOutcome struct {
	Attempted int           `json:"attempted"`
	Added     int           `json:"added"`
	Results   []itemOutcome `json:"results"`
}

// addItems calls add_shopping_items with the named items, answering the nth
// request (from 1) with reply.
func addItems(t *testing.T, names []string, reply func(h *toolstest.Harness, n int) (int, string)) (*toolstest.Harness, itemsOutcome, bool) {
	t.Helper()
	h := toolstest.New(t, "read_write")
	n := 0
	h.HandleFunc("shopping", "POST /api/v1/shopping/lists/"+id2+"/items", func(toolstest.RecordedRequest) (int, string) {
		n++
		return reply(h, n)
	})
	items := make([]any, len(names))
	for i, name := range names {
		items[i] = map[string]any{"name": name}
	}

	text, isError := h.Call("add_shopping_items", map[string]any{"list_id": id2, "items": items})

	var out itemsOutcome
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("result %q: %v", text, err)
	}
	return h, out, isError
}

func added() (int, string) { return 201, single("shopping-items", `{"name":"x"}`) }

func statuses(out itemsOutcome) string {
	s := make([]string, len(out.Results))
	for i, r := range out.Results {
		s[i] = r.Status
	}
	return strings.Join(s, ",")
}

// writeEntry returns the one mcp_write entry and checks its counts.
func writeEntry(t *testing.T, h *toolstest.Harness, outcome string, attempted, succeeded int) *logrus.Entry {
	t.Helper()
	var found *logrus.Entry
	for _, e := range h.Logs() {
		if e.Message == "mcp_write" {
			if found != nil {
				t.Fatal("two write entries")
			}
			found = e
		}
	}
	if found == nil {
		t.Fatal("no write entry")
	}
	if found.Data["outcome"] != outcome || found.Data["attempted"] != attempted || found.Data["succeeded"] != succeeded {
		t.Errorf("entry = %v", found.Data)
	}
	return found
}

func warnings(h *toolstest.Harness) int {
	n := 0
	for _, e := range h.Logs() {
		if e.Message == "downstream request failed" {
			n++
		}
	}
	return n
}

const mayBeAdded = "The item may have been added: read the list before retrying it."

func TestAddShoppingItems_PartialFailure(t *testing.T) {
	h, out, isError := addItems(t, []string{"Milk", "Eggs", "Flour"}, func(_ *toolstest.Harness, n int) (int, string) {
		if n == 2 {
			return 400, `{"errors":[{"detail":"item name must not exceed 255 characters"}]}`
		}
		return added()
	})

	if isError || out.Attempted != 3 || out.Added != 2 {
		t.Fatalf("isError %v, out %+v", isError, out)
	}
	want := []itemOutcome{
		{Index: 0, Name: "Milk", Status: "added", ID: id1},
		{Index: 1, Name: "Eggs", Status: "failed", Error: "400: item name must not exceed 255 characters"},
		{Index: 2, Name: "Flour", Status: "added", ID: id1},
	}
	for i, r := range out.Results {
		if r != want[i] {
			t.Errorf("result %d = %+v", i, r)
		}
	}
	e := writeEntry(t, h, "partial", 3, 2)
	targets := e.Data["targets"].(tools.Targets)
	if ids, _ := targets["item_ids"].([]string); len(ids) != 2 || targets["list_id"] != id2 {
		t.Errorf("targets = %v", targets)
	}
	if warnings(h) != 0 {
		t.Errorf("warnings = %d", warnings(h))
	}
	var positions int
	for _, r := range h.Requests() {
		positions += strings.Count(r.Body, "position")
	}
	if positions != 0 {
		t.Error("items carry a position")
	}
}

func TestAddShoppingItems_AllFail(t *testing.T) {
	h, out, isError := addItems(t, []string{"Milk", "Eggs", "Flour"}, func(_ *toolstest.Harness, n int) (int, string) {
		if n == 1 {
			return 400, `{"errors":[{"detail":"bad"}]}`
		}
		return 500, `{"errors":[{"detail":"MESSAGE-MARKER"}]}`
	})

	if !isError || out.Attempted != 3 || out.Added != 0 || statuses(out) != "failed,failed,failed" {
		t.Fatalf("isError %v, out %+v", isError, out)
	}
	if got := out.Results[0].Error; got != "400: bad" {
		t.Errorf("error = %q", got)
	}
	want := "The service is unavailable. Request ID: " + toolstest.RequestID + " " + mayBeAdded
	if got := out.Results[1].Error; got != want {
		t.Errorf("error = %q", got)
	}
	writeEntry(t, h, "error", 3, 0)
	if warnings(h) != 1 {
		t.Errorf("warnings = %d", warnings(h))
	}
}

func TestAddShoppingItems_StopsAfter45Seconds(t *testing.T) {
	start := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	h := toolstest.New(t, "read_write")
	h.SetNow(start)
	n := 0
	h.HandleFunc("shopping", "POST /api/v1/shopping/lists/"+id2+"/items", func(toolstest.RecordedRequest) (int, string) {
		n++
		h.SetNow(start.Add(time.Duration(n) * 22500 * time.Millisecond)) // 45 s after the second
		return added()
	})
	items := []any{}
	for _, name := range []string{"a", "b", "c", "d"} {
		items = append(items, map[string]any{"name": name})
	}

	text, isError := h.Call("add_shopping_items", map[string]any{"list_id": id2, "items": items})

	var out itemsOutcome
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("result %q: %v", text, err)
	}
	if isError || out.Attempted != 2 || out.Added != 2 || statuses(out) != "added,added,not_attempted,not_attempted" {
		t.Fatalf("isError %v, out %+v", isError, out)
	}
	if len(h.Requests()) != 2 {
		t.Errorf("requests = %d", len(h.Requests()))
	}
	writeEntry(t, h, "partial", 2, 2)
}

func TestAddShoppingItems_StopsAfter401(t *testing.T) {
	h, out, isError := addItems(t, []string{"a", "b", "c", "d"}, func(_ *toolstest.Harness, n int) (int, string) {
		if n == 2 {
			return 401, `{}`
		}
		return added()
	})

	if isError || out.Attempted != 2 || out.Added != 1 || statuses(out) != "added,failed,not_attempted,not_attempted" {
		t.Fatalf("isError %v, out %+v", isError, out)
	}
	if got := out.Results[1].Error; got != "Authorization expired. Retry the call." {
		t.Errorf("error = %q", got)
	}
	if len(h.Requests()) != 2 {
		t.Errorf("requests = %d", len(h.Requests()))
	}
	writeEntry(t, h, "partial", 2, 1)
}

func TestAddShoppingItems_HundredItemsCountAsOneCall(t *testing.T) {
	names := make([]string, 100)
	for i := range names {
		names[i] = uuid.NewString()
	}
	h, out, isError := addItems(t, names, func(*toolstest.Harness, int) (int, string) { return added() })

	if isError || out.Attempted != 100 || out.Added != 100 {
		t.Fatalf("isError %v, attempted %d, added %d", isError, out.Attempted, out.Added)
	}
	writeEntry(t, h, "ok", 100, 100)
	h.Handle("shopping", "GET /api/v1/shopping/lists", 200, `{"data":[]}`)
	// The limit is 120 calls, so 119 are left.
	for i := range 119 {
		if text, isError := h.Call("list_shopping_lists", nil); isError {
			t.Fatalf("call %d: %s", i, text)
		}
	}
	if _, isError := h.Call("list_shopping_lists", nil); !isError {
		t.Error("the 121st call was allowed")
	}
}

func TestAddShoppingItems_RefusedLogsZeroCounts(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"bad list_id":     {"list_id": "x", "items": []any{map[string]any{"name": "Milk"}}},
		"no items":        {"list_id": id2, "items": []any{}},
		"blank name":      {"list_id": id2, "items": []any{map[string]any{"name": " "}}},
		"bad category_id": {"list_id": id2, "items": []any{map[string]any{"name": "Milk", "category_id": "x"}}},
	} {
		t.Run(name, func(t *testing.T) {
			h := toolstest.New(t, "read_write")
			if text, isError := h.Call("add_shopping_items", args); !isError {
				t.Fatalf("not refused: %s", text)
			}
			writeEntry(t, h, "error", 0, 0)
		})
	}
}

func TestPlanShoppingDescriptions(t *testing.T) {
	descriptions := map[string]string{}
	for _, tool := range toolstest.New(t, "read_write").Tools() {
		descriptions[tool.Name] = tool.Description
	}
	for name, fragments := range map[string][]string{
		"create_meal_plan":                  {"same starts_on gives a 409", "overlapping start dates are not checked", "list_meal_plans first"},
		"update_meal_plan":                  {"409 while the plan is locked", "set_meal_plan_lock"},
		"add_meal_plan_item":                {"409 while the plan is locked", "set_meal_plan_lock"},
		"update_meal_plan_item":             {"409 while the plan is locked", "remove the item and add a new one", "cannot be cleared", "clears"},
		"remove_meal_plan_item":             {"409 while the plan is locked"},
		"rename_shopping_list":              {"while the list is archived"},
		"add_shopping_items":                {"while the list is archived", mayBeAdded},
		"update_shopping_item":              {"re-categorizes it when the new name is a known ingredient", "otherwise the category is unchanged", "clears", "while the list is archived"},
		"check_shopping_item":               {"while the list is archived"},
		"uncheck_all_shopping_items":        {"while the list is archived"},
		"remove_shopping_item":              {"while the list is archived"},
		"import_meal_plan_to_shopping_list": {"adds the items again", "while the list is archived"},
	} {
		for _, fragment := range fragments {
			if !strings.Contains(descriptions[name], fragment) {
				t.Errorf("%s: description %q lacks %q", name, descriptions[name], fragment)
			}
		}
	}
}
