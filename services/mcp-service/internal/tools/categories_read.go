package tools

import "context"

func categoryReadTools() []Def {
	return []Def{
		define(Def{
			Name:        "list_categories",
			Description: "Lists the account's ingredient categories with their sort order.",
		}, listCategories, nil),
	}
}

func listCategories(ctx context.Context, d Deps, _ noInput) (any, error) {
	return getList(ctx, d, d.URLs.Category+"/api/v1/categories")
}
