package tools

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

const (
	maxAddItems = 100
	// addItemsBudget is how long add_shopping_items keeps starting items. It
	// ends before the agent's token and the ingress's timeout do.
	addItemsBudget = 45 * time.Second
)

// The statuses of one entry of add_shopping_items.
const (
	statusAdded        = "added"
	statusFailed       = "failed"
	statusNotAttempted = "not_attempted"
)

// mayBeAddedNotice follows the error of an item whose fate is unknown.
const mayBeAddedNotice = "The item may have been added: read the list before retrying it."

// archivedNotice is part of the description of every write an archived list
// refuses.
const archivedNotice = "Fails with 409 while the list is archived; set_shopping_list_archived unarchives it."

type createShoppingListInput struct {
	Name string `json:"name" jsonschema:"name of the list"`
}

type renameShoppingListInput struct {
	ListID string `json:"list_id" jsonschema:"ID of the shopping list"`
	Name   string `json:"name" jsonschema:"new name"`
}

type setShoppingListArchivedInput struct {
	ListID   string `json:"list_id" jsonschema:"ID of the shopping list"`
	Archived bool   `json:"archived" jsonschema:"true archives the list, false unarchives it"`
}

type newShoppingItem struct {
	Name       string  `json:"name" jsonschema:"name of the item"`
	Quantity   *string `json:"quantity,omitempty" jsonschema:"how much, as free text such as 2 l"`
	CategoryID *string `json:"category_id,omitempty" jsonschema:"ID of the category; when omitted, chosen from the name if the name is a known ingredient"`
}

type addShoppingItemsInput struct {
	ListID string            `json:"list_id" jsonschema:"ID of the shopping list"`
	Items  []newShoppingItem `json:"items" jsonschema:"1 to 100 items to add, in order"`
}

type updateShoppingItemInput struct {
	ListID     string  `json:"list_id" jsonschema:"ID of the shopping list"`
	ItemID     string  `json:"item_id" jsonschema:"ID of the item, from get_shopping_list"`
	Name       *string `json:"name,omitempty" jsonschema:"new name"`
	Quantity   *string `json:"quantity,omitempty" jsonschema:"new quantity; an empty string clears it"`
	CategoryID *string `json:"category_id,omitempty" jsonschema:"ID of the new category"`
	Position   *int    `json:"position,omitempty" jsonschema:"new position in the list"`
}

type checkShoppingItemInput struct {
	ListID  string `json:"list_id" jsonschema:"ID of the shopping list"`
	ItemID  string `json:"item_id" jsonschema:"ID of the item, from get_shopping_list"`
	Checked bool   `json:"checked" jsonschema:"true checks the item, false unchecks it"`
}

type shoppingItemInput struct {
	ListID string `json:"list_id" jsonschema:"ID of the shopping list"`
	ItemID string `json:"item_id" jsonschema:"ID of the item, from get_shopping_list"`
}

type importMealPlanInput struct {
	ListID string `json:"list_id" jsonschema:"ID of the shopping list"`
	PlanID string `json:"plan_id" jsonschema:"ID of the meal plan"`
}

type addedItem struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Status string `json:"status"`
	ID     string `json:"id,omitempty"`
	Error  string `json:"error,omitempty"`
}

type addItemsOutput struct {
	Attempted int         `json:"attempted"`
	Added     int         `json:"added"`
	Results   []addedItem `json:"results"`
}

func shoppingWriteTools() []Def {
	listTargets := func(listID string) Targets { return Targets{"list_id": canonicalID(listID)} }
	itemTargets := func(listID, itemID string) Targets {
		return Targets{"list_id": canonicalID(listID), "item_id": canonicalID(itemID)}
	}
	return []Def{
		define(Def{
			Name:        "create_shopping_list",
			Write:       true,
			Description: "Creates an empty shopping list.",
		}, createShoppingList, func(_ createShoppingListInput, out any) Targets { return listTargets(createdID(out)) }),
		define(Def{
			Name:        "rename_shopping_list",
			Write:       true,
			Description: "Renames a shopping list. " + archivedNotice,
		}, renameShoppingList, func(in renameShoppingListInput, _ any) Targets { return listTargets(in.ListID) }),
		define(Def{
			Name:  "set_shopping_list_archived",
			Write: true,
			Description: "Archives or unarchives a shopping list. An archived list refuses changes to its name and " +
				"items. Gives a 409 when the list is already in the requested state.",
		}, setShoppingListArchived, func(in setShoppingListArchivedInput, _ any) Targets {
			return listTargets(in.ListID)
		}),
		define(Def{
			Name:        "delete_shopping_list",
			Write:       true,
			Destructive: true,
			Description: "Permanently deletes a shopping list.",
		}, deleteShoppingList, func(in shoppingListInput, _ any) Targets { return listTargets(in.ListID) }),
		define(Def{
			Name:  "add_shopping_items",
			Write: true,
			Description: "Adds 1 to 100 items to a shopping list, one at a time, and reports each as added, failed " +
				"or not_attempted. A failure does not undo the others, so retry only items that were not added. When " +
				"it is unknown whether a failed item was saved, its error says: " + mayBeAddedNotice + " " +
				archivedNotice,
		}, addShoppingItems, func(in addShoppingItemsInput, out any) Targets {
			t := listTargets(in.ListID)
			if result, ok := out.(addItemsOutput); ok {
				var ids []string
				for _, item := range result.Results {
					ids = append(ids, item.ID)
				}
				t["item_ids"] = ids
			}
			return t
		}),
		define(Def{
			Name:  "update_shopping_item",
			Write: true,
			Description: "Changes a shopping list item. Omitted fields stay unchanged, and an empty string clears " +
				"quantity. Renaming an item without category_id re-categorizes it when the new name is a known " +
				"ingredient; otherwise the category is unchanged. " + archivedNotice,
		}, updateShoppingItem, func(in updateShoppingItemInput, _ any) Targets {
			t := itemTargets(in.ListID, in.ItemID)
			if in.CategoryID != nil {
				t["category_id"] = canonicalID(*in.CategoryID)
			}
			return t
		}),
		define(Def{
			Name:        "check_shopping_item",
			Write:       true,
			Description: "Checks or unchecks a shopping list item. " + archivedNotice,
		}, checkShoppingItem, func(in checkShoppingItemInput, _ any) Targets {
			return itemTargets(in.ListID, in.ItemID)
		}),
		define(Def{
			Name:        "uncheck_all_shopping_items",
			Write:       true,
			Description: "Unchecks every item of a shopping list. " + archivedNotice,
		}, uncheckAllShoppingItems, func(in shoppingListInput, _ any) Targets { return listTargets(in.ListID) }),
		define(Def{
			Name:        "remove_shopping_item",
			Write:       true,
			Destructive: true,
			Description: "Removes one item from a shopping list. " + archivedNotice,
		}, removeShoppingItem, func(in shoppingItemInput, _ any) Targets { return itemTargets(in.ListID, in.ItemID) }),
		define(Def{
			Name:  "import_meal_plan_to_shopping_list",
			Write: true,
			Description: "Adds the ingredients of a meal plan to a shopping list and returns the list. Repeating it " +
				"adds the items again. " + archivedNotice,
		}, importMealPlan, func(in importMealPlanInput, _ any) Targets {
			t := listTargets(in.ListID)
			t["plan_id"] = canonicalID(in.PlanID)
			return t
		}),
	}
}

// shoppingListURL returns the URL of the shopping list with that ID.
func shoppingListURL(d Deps, id string) string {
	return d.URLs.Shopping + "/api/v1/shopping/lists/" + url.PathEscape(id)
}

// shoppingItemURL checks the two IDs and returns the URL of the item.
func shoppingItemURL(d Deps, listID, itemID string) (target, item string, err error) {
	list, err := parseID("list_id", listID)
	if err != nil {
		return "", "", err
	}
	item, err = parseID("item_id", itemID)
	if err != nil {
		return "", "", err
	}
	return shoppingListURL(d, list) + "/items/" + url.PathEscape(item), item, nil
}

func createShoppingList(ctx context.Context, d Deps, in createShoppingListInput) (any, error) {
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Shopping + "/api/v1/shopping/lists",
		Type: "shopping-lists", Attributes: map[string]any{"name": in.Name},
	}))
}

func renameShoppingList(ctx context.Context, d Deps, in renameShoppingListInput) (any, error) {
	id, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: shoppingListURL(d, id), Type: "shopping-lists", ID: id,
		Attributes: map[string]any{"name": in.Name},
	}))
}

func setShoppingListArchived(ctx context.Context, d Deps, in setShoppingListArchivedInput) (any, error) {
	id, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	action := "/unarchive"
	if in.Archived {
		action = "/archive"
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: shoppingListURL(d, id) + action, Type: "shopping-lists",
	}))
}

func deleteShoppingList(ctx context.Context, d Deps, in shoppingListInput) (any, error) {
	id, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, shoppingListURL(d, id), id)
}

// addShoppingItems checks every item before it sends the first, then sends them
// one at a time: the service takes each position from the current maximum.
func addShoppingItems(ctx context.Context, d Deps, in addShoppingItemsInput) (any, error) {
	start := d.now()
	// A refused call has sent nothing, and its log entry says so.
	refused := func(err error) (any, error) {
		return partialResult{fields: logrus.Fields{"attempted": 0, "succeeded": 0}}, err
	}
	listID, err := parseID("list_id", in.ListID)
	if err != nil {
		return refused(err)
	}
	if len(in.Items) < 1 || len(in.Items) > maxAddItems {
		return refused(inputError("items must hold 1 to " + strconv.Itoa(maxAddItems) + " entries"))
	}
	bodies := make([]map[string]any, len(in.Items))
	for i, item := range in.Items {
		field := "items[" + strconv.Itoa(i) + "]."
		if err := requireText(field+"name", item.Name); err != nil {
			return refused(err)
		}
		bodies[i] = map[string]any{"name": item.Name}
		setAttr(bodies[i], "quantity", item.Quantity)
		if item.CategoryID != nil {
			id, err := parseID(field+"category_id", *item.CategoryID)
			if err != nil {
				return refused(err)
			}
			bodies[i]["category_id"] = id
		}
	}

	out := addItemsOutput{Results: make([]addedItem, len(in.Items))}
	for i, item := range in.Items {
		out.Results[i] = addedItem{Index: i, Name: item.Name, Status: statusNotAttempted}
	}
	target := shoppingListURL(d, listID) + "/items"
	// serviceFailure is the first item error that wrap warns about.
	var serviceFailure error
	for i := range out.Results {
		if ctx.Err() != nil || d.now().Sub(start) >= addItemsBudget {
			break
		}
		out.Attempted++
		res, err := d.API.Do(ctx, downstream.Request{
			Method: http.MethodPost, URL: target, Type: "shopping-items", Attributes: bodies[i],
		})
		result := &out.Results[i]
		if err == nil {
			out.Added++
			created, _ := res.Data.(map[string]any)
			result.Status, result.ID = statusAdded, createdID(created)
			continue
		}
		result.Status, result.Error = statusFailed, err.Error()
		var failed *downstream.Error
		if !errors.As(err, &failed) {
			continue
		}
		// Only a 4xx says that nothing was saved.
		if failed.Status < http.StatusBadRequest || failed.Status >= http.StatusInternalServerError {
			result.Error += " " + mayBeAddedNotice
		}
		if serviceFailure == nil && (failed.Status == 0 || failed.Status >= http.StatusInternalServerError) {
			serviceFailure = err
		}
		if failed.Status == http.StatusUnauthorized {
			break
		}
	}

	outcome := "partial"
	switch out.Added {
	case len(out.Results):
		outcome = "ok"
	case 0:
		outcome = "error"
	}
	return partialResult{
		output:  out,
		outcome: outcome,
		fields:  logrus.Fields{"attempted": out.Attempted, "succeeded": out.Added},
		isError: out.Added == 0,
		failure: serviceFailure,
	}, nil
}

func updateShoppingItem(ctx context.Context, d Deps, in updateShoppingItemInput) (any, error) {
	target, id, err := shoppingItemURL(d, in.ListID, in.ItemID)
	if err != nil {
		return nil, err
	}
	attributes := map[string]any{}
	if in.Name != nil {
		if err := requireText("name", *in.Name); err != nil {
			return nil, err
		}
		attributes["name"] = *in.Name
	}
	setAttr(attributes, "quantity", in.Quantity)
	setAttr(attributes, "position", in.Position)
	if in.CategoryID != nil {
		categoryID, err := parseID("category_id", *in.CategoryID)
		if err != nil {
			return nil, err
		}
		attributes["category_id"] = categoryID
	}
	if len(attributes) == 0 {
		return nil, errNoFields
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: target, Type: "shopping-items", ID: id, Attributes: attributes,
	}))
}

func checkShoppingItem(ctx context.Context, d Deps, in checkShoppingItemInput) (any, error) {
	target, id, err := shoppingItemURL(d, in.ListID, in.ItemID)
	if err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: target + "/check", Type: "shopping-items", ID: id,
		Attributes: map[string]any{"checked": in.Checked},
	}))
}

func uncheckAllShoppingItems(ctx context.Context, d Deps, in shoppingListInput) (any, error) {
	id, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: shoppingListURL(d, id) + "/items/uncheck-all", Type: "shopping-lists",
	}))
}

func removeShoppingItem(ctx context.Context, d Deps, in shoppingItemInput) (any, error) {
	target, id, err := shoppingItemURL(d, in.ListID, in.ItemID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, target, id)
}

func importMealPlan(ctx context.Context, d Deps, in importMealPlanInput) (any, error) {
	listID, err := parseID("list_id", in.ListID)
	if err != nil {
		return nil, err
	}
	planID, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: shoppingListURL(d, listID) + "/import/meal-plan",
		Type: "shopping-list-imports", Attributes: map[string]any{"plan_id": planID},
	}))
}
