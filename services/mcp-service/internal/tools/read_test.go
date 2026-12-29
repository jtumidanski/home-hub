package tools_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools/toolstest"
)

const (
	id1 = "0b0e7f3e-8d0a-4f4e-9a1c-2f6a1f0d9b11"
	id2 = "1c1f8a4f-9e1b-4a5f-8b2d-3a7b2a1e0c22"
)

func resource(typ, id, attrs string) string {
	return `{"type":"` + typ + `","id":"` + id + `","attributes":` + attrs + `}`
}

func single(typ, attrs string) string { return `{"data":` + resource(typ, id1, attrs) + `}` }

func paged(typ, attrs string) string {
	return `{"data":[` + resource(typ, id1, attrs) + `],"meta":{"total":1,"page":1,"pageSize":50}}`
}

func unpaged(typ, attrs string) string { return `{"data":[` + resource(typ, id1, attrs) + `]}` }

func pagedOut(attrs string) string {
	return `{"items":[{"id":"` + id1 + `",` + attrs + `}],"meta":{"total":1,"page":1,"pageSize":50}}`
}

func unpagedOut(attrs string) string { return `{"items":[{"id":"` + id1 + `",` + attrs + `}]}` }

func singleOut(attrs string) string { return `{"id":"` + id1 + `",` + attrs + `}` }

func wantJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("not JSON: %s", got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want: %s", want)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestReadTools(t *testing.T) {
	size := url.Values{"page[size]": {"50"}}
	for _, tc := range []struct {
		tool    string
		args    map[string]any
		service string
		method  string // GET when empty
		path    string
		query   url.Values
		body    string
		reply   string
		want    string
	}{
		{
			tool: "list_recipes",
			args: map[string]any{
				"search": "pea soup", "tags": []string{"a", "b"}, "classification": "dinner",
				"normalization_status": "incomplete", "planner_ready": false, "sort": "-usageCount",
				"include_usage": true, "page": 2, "page_size": 100,
			},
			service: "recipe", path: "/api/v1/recipes",
			query: url.Values{
				"search": {"pea soup"}, "tag": {"a", "b"}, "classification": {"dinner"},
				"normalizationStatus": {"incomplete"}, "plannerReady": {"false"}, "sort": {"-usageCount"},
				"include_usage": {"true"}, "page[number]": {"2"}, "page[size]": {"100"},
			},
			reply: paged("recipes", `{"title":"Soup","image":null}`), want: pagedOut(`"title":"Soup"`),
		},
		{
			tool: "list_recipes",
			args: map[string]any{
				"search": nil, "tags": nil, "classification": nil, "normalization_status": nil,
				"planner_ready": nil, "sort": nil, "include_usage": nil, "page": nil, "page_size": nil,
			},
			service: "recipe", path: "/api/v1/recipes", query: size,
			reply: `{"data":[],"meta":{"total":0,"page":1,"pageSize":50}}`,
			want:  `{"items":[],"meta":{"total":0,"page":1,"pageSize":50}}`,
		},
		{
			tool: "get_recipe", args: map[string]any{"recipe_id": strings.ToUpper(id1)},
			service: "recipe", path: "/api/v1/recipes/" + id1,
			reply: single("recipes", `{"title":"Soup","image":{"fullUrl":"u"}}`), want: singleOut(`"title":"Soup"`),
		},
		{
			tool: "list_recipe_tags", service: "recipe", path: "/api/v1/recipes/tags",
			reply: `{"data":[` + resource("recipe-tags", "soup", `{"tag":"soup","count":2}`) + `]}`,
			want:  `{"items":[{"id":"soup","tag":"soup","count":2}]}`,
		},
		{
			tool: "parse_recipe", args: map[string]any{"source": "Boil @water{1%l}."},
			service: "recipe", method: http.MethodPost, path: "/api/v1/recipes/parse",
			body:  `{"data":{"type":"recipe-parse","attributes":{"source":"Boil @water{1%l}."}}}`,
			reply: single("recipe-parse", `{"ingredients":[{"name":"water"}],"steps":[]}`),
			want:  singleOut(`"ingredients":[{"name":"water"}],"steps":[]`),
		},
		{
			tool:    "list_ingredients",
			args:    map[string]any{"search": "egg", "category_id": id2, "page": 3, "page_size": 200},
			service: "recipe", path: "/api/v1/ingredients",
			query: url.Values{"search": {"egg"}, "filter[category_id]": {id2}, "page[number]": {"3"}, "page[size]": {"200"}},
			reply: paged("ingredients", `{"name":"egg"}`), want: pagedOut(`"name":"egg"`),
		},
		{
			tool: "list_ingredients", args: map[string]any{"uncategorized": true},
			service: "recipe", path: "/api/v1/ingredients",
			query: url.Values{"filter[category_id]": {"null"}, "page[size]": {"50"}},
			reply: paged("ingredients", `{"name":"egg"}`), want: pagedOut(`"name":"egg"`),
		},
		{
			tool: "get_ingredient", args: map[string]any{"ingredient_id": id1},
			service: "recipe", path: "/api/v1/ingredients/" + id1,
			reply: single("ingredients", `{"name":"egg","aliases":[]}`), want: singleOut(`"name":"egg","aliases":[]`),
		},
		{
			tool: "lookup_ingredient", args: map[string]any{"name": "egg & milk"},
			service: "recipe", path: "/api/v1/ingredients/lookup", query: url.Values{"name": {"egg & milk"}},
			reply: single("ingredient-lookups", `{"name":"egg"}`), want: singleOut(`"name":"egg"`),
		},
		{
			tool: "list_ingredient_recipes", args: map[string]any{"ingredient_id": id1},
			service: "recipe", path: "/api/v1/ingredients/" + id1 + "/recipes", query: size,
			reply: `{"data":[{"recipeId":"` + id2 + `","rawName":"egg","recipeName":"Soup"}],"meta":{"total":1,"page":1,"pageSize":50}}`,
			want:  `{"items":[{"recipeId":"` + id2 + `","rawName":"egg","recipeName":"Soup"}],"meta":{"total":1,"page":1,"pageSize":50}}`,
		},
		{
			tool: "get_category_summary", service: "recipe", path: "/api/v1/ingredients/category-summary",
			reply: unpaged("categories", `{"name":"Dairy","ingredient_count":4}`),
			want:  unpagedOut(`"name":"Dairy","ingredient_count":4`),
		},
		{
			tool: "list_categories", service: "category", path: "/api/v1/categories",
			reply: unpaged("categories", `{"name":"Dairy","sort_order":1}`), want: unpagedOut(`"name":"Dairy","sort_order":1`),
		},
		{
			tool: "list_meal_plans", args: map[string]any{"starts_on": "2026-03-02", "page": 1, "page_size": 10},
			service: "recipe", path: "/api/v1/meals/plans",
			query: url.Values{"starts_on": {"2026-03-02"}, "page[number]": {"1"}, "page[size]": {"10"}},
			reply: paged("plans", `{"starts_on":"2026-03-02"}`), want: pagedOut(`"starts_on":"2026-03-02"`),
		},
		{
			tool: "get_meal_plan", args: map[string]any{"plan_id": id1},
			service: "recipe", path: "/api/v1/meals/plans/" + id1,
			reply: single("plans", `{"name":"Week","items":[]}`), want: singleOut(`"name":"Week","items":[]`),
		},
		{
			tool: "get_meal_plan_ingredients", args: map[string]any{"plan_id": id1},
			service: "recipe", path: "/api/v1/meals/plans/" + id1 + "/ingredients",
			reply: unpaged("plan-ingredients", `{"name":"egg","quantity":2}`), want: unpagedOut(`"name":"egg","quantity":2`),
		},
		{
			tool: "list_shopping_lists", args: map[string]any{"status": "archived"},
			service: "shopping", path: "/api/v1/shopping/lists", query: url.Values{"status": {"archived"}},
			reply: unpaged("shopping-lists", `{"name":"Week"}`), want: unpagedOut(`"name":"Week"`),
		},
		{
			tool: "list_shopping_lists", service: "shopping", path: "/api/v1/shopping/lists",
			reply: `{"data":[]}`, want: `{"items":[]}`,
		},
		{
			tool: "get_shopping_list", args: map[string]any{"list_id": id1},
			service: "shopping", path: "/api/v1/shopping/lists/" + id1,
			reply: single("shopping-lists", `{"name":"Week","items":[{"id":"`+id2+`","name":"egg"}]}`),
			want:  singleOut(`"name":"Week","items":[{"id":"` + id2 + `","name":"egg"}]`),
		},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodGet
			}
			h := toolstest.New(t, "read")
			h.Handle(tc.service, method+" "+tc.path, http.StatusOK, tc.reply)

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
			if r.Service != tc.service || r.Method != method || r.Path != tc.path {
				t.Errorf("request = %s %s %s", r.Service, r.Method, r.Path)
			}
			if got, want := r.Query.Encode(), tc.query.Encode(); got != want {
				t.Errorf("query = %s, want %s", got, want)
			}
			if tc.body == "" {
				if r.Body != "" {
					t.Errorf("body = %s", r.Body)
				}
			} else {
				wantJSON(t, r.Body, tc.body)
			}
			if got := r.Header.Get("X-Request-ID"); got != toolstest.RequestID {
				t.Errorf("X-Request-ID = %q", got)
			}
			if len(h.Logs()) != 0 {
				t.Errorf("a read logged %d entries", len(h.Logs()))
			}
		})
	}
}

func TestGetConnection(t *testing.T) {
	expires := time.Date(2027, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 2*60*60))
	for name, tc := range map[string]struct {
		expires *time.Time
		want    string
	}{
		"expiring":      {&expires, `{"household_name":"Home","access_level":"read","key_expires_at":"2027-03-04T03:06:07Z"}`},
		"never expires": {nil, `{"household_name":"Home","access_level":"read"}`},
	} {
		t.Run(name, func(t *testing.T) {
			h := toolstest.New(t, "read")
			h.Principal.KeyExpiresAt = tc.expires
			path := "/api/v1/households/" + h.Principal.HouseholdID.String()
			h.Handle("account", "GET "+path, http.StatusOK, single("households", `{"name":"Home","timezone":"UTC"}`))

			text, isError := h.Call("get_connection", nil)

			if isError {
				t.Fatalf("tool error: %s", text)
			}
			wantJSON(t, text, tc.want)
		})
	}
}

func TestPageSizeOverMaximum(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args map[string]any
		path string
		max  int
	}{
		{"list_recipes", nil, "/api/v1/recipes", 100},
		{"list_ingredients", nil, "/api/v1/ingredients", 200},
		{"list_ingredient_recipes", map[string]any{"ingredient_id": id1}, "/api/v1/ingredients/" + id1 + "/recipes", 100},
		{"list_meal_plans", nil, "/api/v1/meals/plans", 100},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			h := toolstest.New(t, "read")
			h.Handle("recipe", "GET "+tc.path, http.StatusOK, `{"data":[]}`)
			call := func(extra map[string]any) (string, bool) {
				args := map[string]any{}
				for _, m := range []map[string]any{tc.args, extra} {
					for k, v := range m {
						args[k] = v
					}
				}
				return h.Call(tc.tool, args)
			}
			wantText := "page_size must be between 1 and 100"
			if tc.max == 200 {
				wantText = "page_size must be between 1 and 200"
			}

			for _, size := range []int{tc.max + 1, 0} {
				if text, isError := call(map[string]any{"page_size": size}); !isError || text != wantText {
					t.Errorf("page_size %d: %v %q", size, isError, text)
				}
			}
			if text, isError := call(map[string]any{"page": 0}); !isError || text != "page must be at least 1" {
				t.Errorf("page 0: %v %q", isError, text)
			}
			if n := len(h.Requests()); n != 0 {
				t.Fatalf("refused inputs made %d requests", n)
			}
			if text, isError := call(map[string]any{"page_size": tc.max}); isError {
				t.Fatalf("maximum refused: %s", text)
			}
			if text, isError := call(nil); isError {
				t.Fatalf("omitted refused: %s", text)
			}
			if got := h.Requests()[1].Query.Get("page[size]"); got != "50" {
				t.Errorf("default page size = %q", got)
			}
		})
	}
}

func TestInvalidInputsMakeNoRequest(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_recipe", map[string]any{"recipe_id": "../ingredients"}, "recipe_id must be a valid ID"},
		{"get_ingredient", map[string]any{"ingredient_id": ""}, "ingredient_id must be a valid ID"},
		{"list_ingredient_recipes", map[string]any{"ingredient_id": "x"}, "ingredient_id must be a valid ID"},
		{"get_meal_plan", map[string]any{"plan_id": "x"}, "plan_id must be a valid ID"},
		{"get_meal_plan_ingredients", map[string]any{"plan_id": "x"}, "plan_id must be a valid ID"},
		{"get_shopping_list", map[string]any{"list_id": "x"}, "list_id must be a valid ID"},
		{"list_ingredients", map[string]any{"category_id": "x"}, "category_id must be a valid ID"},
		{"list_ingredients", map[string]any{"category_id": id1, "uncategorized": true}, "category_id cannot be combined with uncategorized"},
		{"list_recipes", map[string]any{"normalization_status": "done"}, "normalization_status must be one of: complete, incomplete"},
		{"list_recipes", map[string]any{"sort": "title"}, "sort must be one of: usageCount, -usageCount"},
		{"list_shopping_lists", map[string]any{"status": "old"}, "status must be one of: active, archived"},
		{"list_meal_plans", map[string]any{"starts_on": "03/02/2026"}, "starts_on must be a date in YYYY-MM-DD format"},
		{"lookup_ingredient", map[string]any{"name": "  "}, "name must not be empty"},
		{"parse_recipe", map[string]any{"source": ""}, "source must not be empty"},
	} {
		t.Run(tc.tool+" "+tc.want, func(t *testing.T) {
			h := toolstest.New(t, "read")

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

func TestDownstreamErrorReachesTheAgent(t *testing.T) {
	h := toolstest.New(t, "read")
	h.Handle("recipe", "GET /api/v1/recipes/"+id1, http.StatusNotFound, `{"errors":[{"detail":"Recipe not found"}]}`)

	text, isError := h.Call("get_recipe", map[string]any{"recipe_id": id1})

	if !isError || text != "404: Recipe not found" {
		t.Fatalf("got %v %q", isError, text)
	}
}
