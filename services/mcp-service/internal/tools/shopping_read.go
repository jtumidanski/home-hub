package tools

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type listShoppingListsInput struct {
	Status *string `json:"status,omitempty" jsonschema:"one of: active, archived"`
}

type shoppingListInput struct {
	ListID string `json:"list_id" jsonschema:"ID of the shopping list"`
}

func shoppingReadTools() []Def {
	return []Def{
		define(Def{
			Name:        "list_shopping_lists",
			Description: "Lists shopping lists with their item and checked counts, without the items.",
		}, listShoppingLists, nil),
		define(Def{
			Name:        "get_shopping_list",
			Description: "Returns one shopping list with its items.",
		}, getShoppingList, nil),
	}
}

func listShoppingLists(ctx context.Context, d Deps, in listShoppingListsInput) (any, error) {
	q := url.Values{}
	if err := setEnum(q, "status", "status", in.Status, "active", "archived"); err != nil {
		return nil, err
	}
	return list(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: d.URLs.Shopping + "/api/v1/shopping/lists", Query: q}))
}

func getShoppingList(ctx context.Context, d Deps, in shoppingListInput) (any, error) {
	id, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	return getOne(ctx, d, d.URLs.Shopping+"/api/v1/shopping/lists/"+url.PathEscape(id))
}
