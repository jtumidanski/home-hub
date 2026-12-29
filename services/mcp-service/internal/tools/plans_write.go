package tools

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

// mealSlots are the ones recipe-service accepts.
var mealSlots = []string{"breakfast", "lunch", "dinner", "snack", "side"}

// lockNotice is part of the description of every write a locked plan refuses.
const lockNotice = "Fails with 409 while the plan is locked; set_meal_plan_lock unlocks it."

type createMealPlanInput struct {
	StartsOn string  `json:"starts_on" jsonschema:"first day of the plan's week, as YYYY-MM-DD"`
	Name     *string `json:"name,omitempty" jsonschema:"name of the plan; a name with the date is used when omitted"`
}

type updateMealPlanInput struct {
	PlanID string `json:"plan_id" jsonschema:"ID of the meal plan"`
	Name   string `json:"name" jsonschema:"new name"`
}

type duplicateMealPlanInput struct {
	PlanID   string `json:"plan_id" jsonschema:"ID of the meal plan to copy"`
	StartsOn string `json:"starts_on" jsonschema:"first day of the copy's week, as YYYY-MM-DD"`
}

type setMealPlanLockInput struct {
	PlanID string `json:"plan_id" jsonschema:"ID of the meal plan"`
	Locked bool   `json:"locked" jsonschema:"true locks the plan, false unlocks it"`
}

// planItemFields are the inputs that add_meal_plan_item and
// update_meal_plan_item both leave optional.
type planItemFields struct {
	ServingMultiplier *float64 `json:"serving_multiplier,omitempty" jsonschema:"factor applied to the recipe's quantities"`
	PlannedServings   *int     `json:"planned_servings,omitempty" jsonschema:"number of servings planned"`
	Notes             *string  `json:"notes,omitempty" jsonschema:"note on the item; an empty string clears it"`
	Position          *int     `json:"position,omitempty" jsonschema:"order within the day and slot"`
}

func (f planItemFields) attributes() map[string]any {
	out := map[string]any{}
	setAttr(out, "serving_multiplier", f.ServingMultiplier)
	setAttr(out, "planned_servings", f.PlannedServings)
	setAttr(out, "notes", f.Notes)
	setAttr(out, "position", f.Position)
	return out
}

type addMealPlanItemInput struct {
	PlanID   string `json:"plan_id" jsonschema:"ID of the meal plan"`
	RecipeID string `json:"recipe_id" jsonschema:"ID of the recipe"`
	Day      string `json:"day" jsonschema:"date within the plan's week, as YYYY-MM-DD"`
	Slot     string `json:"slot" jsonschema:"one of: breakfast, lunch, dinner, snack, side"`
	planItemFields
}

type updateMealPlanItemInput struct {
	PlanID string  `json:"plan_id" jsonschema:"ID of the meal plan"`
	ItemID string  `json:"item_id" jsonschema:"ID of the item, from get_meal_plan"`
	Day    *string `json:"day,omitempty" jsonschema:"new date within the plan's week, as YYYY-MM-DD"`
	Slot   *string `json:"slot,omitempty" jsonschema:"one of: breakfast, lunch, dinner, snack, side"`
	planItemFields
}

type mealPlanItemInput struct {
	PlanID string `json:"plan_id" jsonschema:"ID of the meal plan"`
	ItemID string `json:"item_id" jsonschema:"ID of the item, from get_meal_plan"`
}

func planWriteTools() []Def {
	planTargets := func(planID string) Targets { return Targets{"plan_id": canonicalID(planID)} }
	itemTargets := func(planID, itemID string) Targets {
		return Targets{"plan_id": canonicalID(planID), "item_id": canonicalID(itemID)}
	}
	return []Def{
		define(Def{
			Name:  "create_meal_plan",
			Write: true,
			Description: "Creates an empty meal plan for the week starting on starts_on. A second plan with the same " +
				"starts_on gives a 409; overlapping start dates are not checked, so call list_meal_plans first.",
		}, createMealPlan, func(_ createMealPlanInput, out any) Targets { return planTargets(createdID(out)) }),
		define(Def{
			Name:        "update_meal_plan",
			Write:       true,
			Description: "Renames a meal plan. " + lockNotice,
		}, updateMealPlan, func(in updateMealPlanInput, _ any) Targets { return planTargets(in.PlanID) }),
		define(Def{
			Name:  "duplicate_meal_plan",
			Write: true,
			Description: "Copies a meal plan's items, without their notes, to a new plan for the week starting on " +
				"starts_on. Gives a 409 when a plan with that starts_on exists.",
		}, duplicateMealPlan, func(in duplicateMealPlanInput, out any) Targets {
			return Targets{"source_plan_id": canonicalID(in.PlanID), "plan_id": createdID(out)}
		}),
		define(Def{
			Name:  "set_meal_plan_lock",
			Write: true,
			Description: "Locks or unlocks a meal plan. A locked plan refuses changes. Gives a 409 when the plan is " +
				"already in the requested state.",
		}, setMealPlanLock, func(in setMealPlanLockInput, _ any) Targets { return planTargets(in.PlanID) }),
		define(Def{
			Name:        "add_meal_plan_item",
			Write:       true,
			Description: "Puts a recipe on one day and slot of a meal plan. " + lockNotice,
		}, addMealPlanItem, func(in addMealPlanItemInput, out any) Targets {
			t := planTargets(in.PlanID)
			t["recipe_id"], t["item_id"] = canonicalID(in.RecipeID), createdID(out)
			return t
		}),
		define(Def{
			Name:  "update_meal_plan_item",
			Write: true,
			Description: "Changes a meal plan item. Omitted fields stay unchanged. An empty string clears notes; " +
				"serving_multiplier and planned_servings cannot be cleared. The recipe cannot be changed: remove the " +
				"item and add a new one. " + lockNotice,
		}, updateMealPlanItem, func(in updateMealPlanItemInput, _ any) Targets {
			return itemTargets(in.PlanID, in.ItemID)
		}),
		define(Def{
			Name:        "remove_meal_plan_item",
			Write:       true,
			Destructive: true,
			Description: "Removes one item from a meal plan. " + lockNotice,
		}, removeMealPlanItem, func(in mealPlanItemInput, _ any) Targets { return itemTargets(in.PlanID, in.ItemID) }),
	}
}

// planURL returns the URL of the meal plan with that ID.
func planURL(d Deps, id string) string {
	return d.URLs.Recipe + "/api/v1/meals/plans/" + url.PathEscape(id)
}

// planItemURL checks the two IDs and returns the URL of the item.
func planItemURL(d Deps, planID, itemID string) (target, item string, err error) {
	plan, err := parseID("plan_id", planID)
	if err != nil {
		return "", "", err
	}
	item, err = parseID("item_id", itemID)
	if err != nil {
		return "", "", err
	}
	return planURL(d, plan) + "/items/" + url.PathEscape(item), item, nil
}

func requireDate(field, value string) error {
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return inputError(field + " must be a date in YYYY-MM-DD format")
	}
	return nil
}

func requireSlot(value string) error {
	if !slices.Contains(mealSlots, value) {
		return inputError("slot must be one of: " + strings.Join(mealSlots, ", "))
	}
	return nil
}

func createMealPlan(ctx context.Context, d Deps, in createMealPlanInput) (any, error) {
	if err := requireDate("starts_on", in.StartsOn); err != nil {
		return nil, err
	}
	attributes := map[string]any{"starts_on": in.StartsOn}
	if in.Name != nil {
		if err := requireText("name", *in.Name); err != nil {
			return nil, err
		}
		attributes["name"] = *in.Name
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: d.URLs.Recipe + "/api/v1/meals/plans", Type: "plans", Attributes: attributes,
	}))
}

func updateMealPlan(ctx context.Context, d Deps, in updateMealPlanInput) (any, error) {
	id, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	if err := requireText("name", in.Name); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: planURL(d, id), Type: "plans", ID: id,
		Attributes: map[string]any{"name": in.Name},
	}))
}

func duplicateMealPlan(ctx context.Context, d Deps, in duplicateMealPlanInput) (any, error) {
	id, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	if err := requireDate("starts_on", in.StartsOn); err != nil {
		return nil, err
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: planURL(d, id) + "/duplicate",
		Type: "plans", Attributes: map[string]any{"starts_on": in.StartsOn},
	}))
}

func setMealPlanLock(ctx context.Context, d Deps, in setMealPlanLockInput) (any, error) {
	id, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	action := "/unlock"
	if in.Locked {
		action = "/lock"
	}
	return one(d.API.Do(ctx, downstream.Request{Method: http.MethodPost, URL: planURL(d, id) + action, NoBody: true}))
}

func addMealPlanItem(ctx context.Context, d Deps, in addMealPlanItemInput) (any, error) {
	planID, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	recipeID, err := parseID("recipe_id", in.RecipeID)
	if err != nil {
		return nil, err
	}
	if err := requireDate("day", in.Day); err != nil {
		return nil, err
	}
	if err := requireSlot(in.Slot); err != nil {
		return nil, err
	}
	attributes := in.attributes()
	attributes["recipe_id"], attributes["day"], attributes["slot"] = recipeID, in.Day, in.Slot
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPost, URL: planURL(d, planID) + "/items", Type: "plan-items", Attributes: attributes,
	}))
}

func updateMealPlanItem(ctx context.Context, d Deps, in updateMealPlanItemInput) (any, error) {
	target, id, err := planItemURL(d, in.PlanID, in.ItemID)
	if err != nil {
		return nil, err
	}
	// The service ignores an empty day or slot, so both must be valid here.
	attributes := in.attributes()
	if in.Day != nil {
		if err := requireDate("day", *in.Day); err != nil {
			return nil, err
		}
		attributes["day"] = *in.Day
	}
	if in.Slot != nil {
		if err := requireSlot(*in.Slot); err != nil {
			return nil, err
		}
		attributes["slot"] = *in.Slot
	}
	if len(attributes) == 0 {
		return nil, errNoFields
	}
	return one(d.API.Do(ctx, downstream.Request{
		Method: http.MethodPatch, URL: target, Type: "plan-items", ID: id, Attributes: attributes,
	}))
}

func removeMealPlanItem(ctx context.Context, d Deps, in mealPlanItemInput) (any, error) {
	target, id, err := planItemURL(d, in.PlanID, in.ItemID)
	if err != nil {
		return nil, err
	}
	return remove(ctx, d, target, id)
}
