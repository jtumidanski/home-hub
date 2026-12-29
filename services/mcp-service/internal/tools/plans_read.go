package tools

import (
	"context"
	"net/http"
	"net/url"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
)

type listMealPlansInput struct {
	StartsOn *string `json:"starts_on,omitempty" jsonschema:"only the plan starting on this date, as YYYY-MM-DD"`
	Page     *int    `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PageSize *int    `json:"page_size,omitempty" jsonschema:"results per page, 1 to 100, default 50"`
}

type mealPlanInput struct {
	PlanID string `json:"plan_id" jsonschema:"ID of the meal plan"`
}

func planReadTools() []Def {
	return []Def{
		define(Def{
			Name: "list_meal_plans",
			Description: "Lists weekly meal plans with their item counts. meta.total is the number of matches; " +
				"ask for the next page while it exceeds page times page_size.",
		}, listMealPlans, nil),
		define(Def{
			Name:        "get_meal_plan",
			Description: "Returns one meal plan with its items: day, slot, recipe and servings.",
		}, getMealPlan, nil),
		define(Def{
			Name:        "get_meal_plan_ingredients",
			Description: "Returns the combined ingredients and quantities a meal plan needs.",
		}, getMealPlanIngredients, nil),
	}
}

func listMealPlans(ctx context.Context, d Deps, in listMealPlansInput) (any, error) {
	q, err := pageArgs(in.Page, in.PageSize, 100)
	if err != nil {
		return nil, err
	}
	if err := setDate(q, "starts_on", "starts_on", in.StartsOn); err != nil {
		return nil, err
	}
	return list(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: d.URLs.Recipe + "/api/v1/meals/plans", Query: q}))
}

func getMealPlan(ctx context.Context, d Deps, in mealPlanInput) (any, error) {
	id, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	return getOne(ctx, d, d.URLs.Recipe+"/api/v1/meals/plans/"+url.PathEscape(id))
}

func getMealPlanIngredients(ctx context.Context, d Deps, in mealPlanInput) (any, error) {
	id, err := parseID("plan_id", in.PlanID)
	if err != nil {
		return nil, err
	}
	return getList(ctx, d, d.URLs.Recipe+"/api/v1/meals/plans/"+url.PathEscape(id)+"/ingredients")
}
