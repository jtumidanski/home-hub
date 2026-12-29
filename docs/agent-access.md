# Agent Access

An AI agent such as Claude Code can work with your household's recipes, ingredients, meal plans and shopping lists. It connects to Home Hub over the Model Context Protocol (MCP) with an API key that you create. The agent acts as you, in one household.

## Create a key

1. Open **Settings** and find **API keys**.
2. Choose **Create API key**.
3. Fill in the form:
   - **Name**: something that tells you where the key is used, such as "Claude Code on my laptop". At most 100 characters.
   - **Household**: the one household the agent works in. A key cannot switch households.
   - **Access level**: **Read only** or **Read and write**.
   - **Expires**: 30 days, 90 days, 1 year or never.
4. Copy the key or the setup command. **The key is shown only once.** Home Hub stores only a hash of it, so a lost key cannot be recovered. Revoke it and create another.

You can have 20 active keys. Revoked and expired keys do not count.

A key is a password. Anyone who has it can do what the key can do. A key works only for MCP; the regular Home Hub API does not accept it.

## Connect Claude Code

The dialog shows the command with your key and your server's address already filled in. It has this form (the key below is fake):

```sh
claude mcp add --transport http home-hub https://home-hub.example.com/mcp --header "Authorization: Bearer hh_0000000000000000000000000000000000000000000000000000000000000000"
```

The command contains the key, so your shell may keep it in its history.

Other MCP clients can connect to `https://<your server>/mcp` with the Streamable HTTP transport and the header `Authorization: Bearer <key>`. A key in the address or in a cookie is ignored.

After connecting, ask the agent which household it is connected to. It uses `get_connection` for that.

## Read only or read and write

A **read only** key offers 16 tools that change nothing. A **read and write** key offers those and 33 more, 49 in total. The extra tools include ones that permanently delete and merge data, so use read and write only for an agent you want to make changes.

Ingredients and categories are shared by every household in your account. Changing one affects all of those households.

## Tools

### Read tools (every key)

| Tool | What it does |
|------|--------------|
| `get_connection` | Shows the household, the access level and when the key expires |
| `list_recipes` | Lists recipes |
| `get_recipe` | Shows one recipe |
| `list_recipe_tags` | Lists recipe tags |
| `parse_recipe` | Checks Cooklang text without saving it |
| `list_ingredients` | Lists ingredients |
| `get_ingredient` | Shows one ingredient and its aliases |
| `lookup_ingredient` | Finds the ingredient behind a name or alias |
| `list_ingredient_recipes` | Lists the recipes that use an ingredient |
| `get_category_summary` | Counts ingredients per category |
| `list_categories` | Lists ingredient categories |
| `list_meal_plans` | Lists weekly meal plans |
| `get_meal_plan` | Shows one meal plan |
| `get_meal_plan_ingredients` | Totals the ingredients a meal plan needs |
| `list_shopping_lists` | Lists shopping lists |
| `get_shopping_list` | Shows one shopping list |

### Write tools (read and write keys only)

Tools marked "removes data" are flagged to the agent as destructive.

| Tool | What it does |
|------|--------------|
| `create_recipe` | Creates a recipe |
| `update_recipe` | Changes a recipe |
| `delete_recipe` | Deletes a recipe (removes data; can be restored for 3 days) |
| `restore_recipe` | Restores a recipe deleted within 3 days |
| `resolve_recipe_ingredient` | Links a recipe line to a shared ingredient |
| `renormalize_recipe` | Matches a recipe's lines against the ingredients again |
| `create_ingredient` | Creates an ingredient |
| `update_ingredient` | Changes an ingredient |
| `categorize_ingredients` | Puts up to 200 ingredients in one category |
| `add_ingredient_alias` | Adds another name for an ingredient |
| `remove_ingredient_alias` | Removes an alias (removes data) |
| `delete_ingredient` | Permanently deletes an ingredient (removes data) |
| `merge_ingredients` | Merges one ingredient into another (removes data) |
| `create_category` | Creates a category |
| `update_category` | Renames or reorders a category |
| `delete_category` | Deletes a category (removes data) |
| `create_meal_plan` | Creates a weekly meal plan |
| `update_meal_plan` | Renames a meal plan |
| `duplicate_meal_plan` | Copies a meal plan to another week |
| `set_meal_plan_lock` | Locks or unlocks a meal plan |
| `add_meal_plan_item` | Puts a recipe on a day and slot |
| `update_meal_plan_item` | Changes a planned item |
| `remove_meal_plan_item` | Removes a planned item (removes data) |
| `create_shopping_list` | Creates a shopping list |
| `rename_shopping_list` | Renames a shopping list |
| `set_shopping_list_archived` | Archives or unarchives a list |
| `delete_shopping_list` | Permanently deletes a list (removes data) |
| `add_shopping_items` | Adds 1 to 100 items to a list |
| `update_shopping_item` | Changes an item |
| `check_shopping_item` | Checks or unchecks an item |
| `uncheck_all_shopping_items` | Unchecks every item of a list |
| `remove_shopping_item` | Removes an item (removes data) |
| `import_meal_plan_to_shopping_list` | Adds a meal plan's ingredients to a list |

## Revoke a key

Open **Settings**, find the key under **API keys** and choose **Revoke**. The agent's next request is refused. A call already running may finish. Revoking cannot be undone.

The list shows each key's prefix, household, access level, status, creation and expiry dates, and when it was last used. The last-used time is updated at most once a minute.

A key also stops working when you are removed from its household.

## Rate limit

Each key can make 120 tool calls in any 60 seconds. A call over the limit fails with a message saying how many seconds to wait. Restarting the server resets the count.

## Errors

| Status | What it means | What to do |
|--------|---------------|------------|
| 401 | The key is missing, mistyped, expired or revoked, or you are no longer a member of its household | Check the key in Settings, or create a new one |
| 403 | The request came from a web page on a site the server does not allow (an `Origin` header not on the server's list) | Connect from a client such as Claude Code, or ask your administrator to allow the site |
| 503 | The server could not check the key | Try again shortly. If it persists, tell your administrator |

These are answers to the connection itself. A tool that fails after connecting returns an error message instead, such as `404: Plan not found`, or "The service is unavailable" with a request ID to give your administrator.
