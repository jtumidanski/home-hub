# Shopping Item Substitution — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-11-29
---

## 1. Overview

Most shopping lists in Home Hub are built by importing a meal plan, which turns
recipe ingredients into shopping items. When shopping, the household often
substitutes an ingredient — shallots instead of red onion, Greek yogurt instead
of sour cream — because of availability, price, or preference. Today the only
option is to rename the item, which loses the information about what the
recipe actually called for. Mid-aisle, the shopper can no longer tell what the
item stands in for, and later, at the stove, the cook can't tell why the
recipe's ingredient is missing.

This feature lets a user mark any shopping item as **substituted**. The item's
name becomes the substitute (that is what gets bought and checked off), while
the item keeps a visible reference to the original ingredient and quantity
("for: red onion · 1 cup"). The substitute is auto-categorized so it sorts into
the right aisle. A substitution can be removed, which exactly restores the
original item.

The change is contained to `shopping-service` (new item fields plus two
endpoints) and the shopping list detail page in the frontend. Recipes and meal
plans are never modified.

## 2. Goals

Primary goals:
- Substitute any shopping item (imported or hand-added) with a different
  ingredient name in one action.
- Keep the original ingredient name and quantity visible on the item while
  shopping.
- Auto-categorize the substitute so it sorts with its real aisle, unless the
  user picks a category explicitly.
- Exactly restore the original item (name, quantity, category) when the
  substitution is removed.

Non-goals:
- Writing substitutions back to recipes, meal plans, or ingredient records.
- Showing which recipe(s) the original ingredient came from (the import does
  not record recipe provenance; not added here).
- A saved substitution library or suggestions ("always use X for Y").
- Changing how meal-plan import consolidates ingredients.
- Nutrition or quantity conversion between original and substitute.
- Substitutions on wish-list items.

## 3. User Stories

- As a shopper, I want to swap "red onion" for "shallots" on my list so that I
  buy the shallots and check them off like any other item.
- As a shopper, I want the substituted item to show "for: red onion · 1 cup"
  so that I remember what it replaces and how much the recipe needs.
- As a shopper, I want the substitute to move to the right category so that it
  shows up in the aisle where I'll find it.
- As a shopper, I want to change my mind (shallots → leeks) without losing
  track of the original red onion.
- As a shopper, I want to undo a substitution and get the original item back
  exactly as it was.
- As a cook after shopping, I want to look at the list and see which recipe
  ingredients were swapped.

## 4. Functional Requirements

### 4.1 Substituting an item

- FR-1: Any item on a non-archived list can be substituted, whether it came from
  a meal-plan import or was added by hand.
- FR-2: Substituting takes a **substitute name** (required, trimmed, 1–255
  characters) and an optional **category ID**.
- FR-3: On the first substitution of an item (the item is not substituted yet),
  the service snapshots the item's current `name`, `quantity`, `category_id`,
  `category_name`, and `category_sort_order` into the `original_*` fields, then
  sets `name` to the substitute name.
- FR-4: **Quantity is kept.** The item's `quantity` stays as it was. The user
  can edit the quantity afterwards with the normal item update. That edit does
  not touch `original_quantity`.
- FR-5: **Category:**
  - If `category_id` is supplied, it is enriched from category-service (name
    and sort order), the same way the existing item update does it.
  - If not supplied, the service runs the existing auto-categorize lookup
    (recipe-service canonical-ingredient resolution, as `UpdateItem` does on a
    name change) using the substitute name and adopts the result.
  - If the lookup finds no category, the item keeps its current category.
    "No match" does not make it uncategorized.
- FR-6: **Re-substitution.** Substituting an item that is already substituted
  replaces `name` (and the category, by the FR-5 rules) but does **not**
  overwrite any `original_*` field. The first original is always the reference.
- FR-7: The substitute name must differ from the original name
  (case-insensitive, after trimming): from `original_name` when the item is
  already substituted, otherwise from the current `name`. If not, return 422.
- FR-8: The item's `checked` state and `position` are not changed by
  substituting.

### 4.2 Removing a substitution

- FR-9: Removing a substitution restores `name`, `quantity`, `category_id`,
  `category_name`, and `category_sort_order` from the `original_*` fields, then
  clears every `original_*` field.
- FR-10: Restoring overwrites any quantity or category edits made while the
  item was substituted (an exact restore, by decision).
- FR-11: `checked` and `position` are not changed by removing a substitution.
- FR-12: Removing a substitution from an item that is not substituted returns
  409.

### 4.3 Interaction with existing item operations

- FR-13: `PATCH` item update on a substituted item edits the *current*
  (substitute) values. It never reads or writes `original_*` fields, and the
  item stays substituted. Renaming via PATCH is allowed and is treated like
  editing the substitute's name.
- FR-14: Deleting a substituted item deletes it normally. Check/uncheck and
  uncheck-all behave as before.
- FR-15: An item is "substituted" exactly when `original_name` is non-null. This
  is exposed as the derived boolean `is_substituted`.
- FR-16: Meal-plan import and manual add always create unsubstituted items.
- FR-17: All substitution operations on an archived list return 409, consistent
  with other item mutations.

### 4.4 Frontend (shopping list detail page)

- FR-18: Each item has a **Substitute…** action in its existing item actions
  (alongside edit/delete). It opens a dialog with a substitute-name input
  (required) and an optional category picker. The dialog's helper text shows
  the original name and quantity. If the user leaves the category empty, the
  service auto-categorizes.
- FR-19: A substituted item shows the substitute name as the primary text, plus
  a secondary line or badge: **"for: {original_name}"**, followed by
  **" · {original_quantity}"** when the original quantity is present. A small
  swap icon marks the item as substituted. The current `quantity` shows where
  it does today.
- FR-20: A substituted item offers **Remove substitution** in its actions. It
  calls the remove endpoint without a confirmation dialog, since the result is
  shown immediately and can be redone.
- FR-21: The "for: …" reference stays visible when the item is checked
  (the existing struck-through/dimmed checked style may apply to it).
- FR-22: The substitute and remove actions are hidden or disabled on archived
  lists, matching other item actions there.
- FR-23: Validation uses Zod: name required, trimmed, max 255. Server 422 errors
  are shown inline in the dialog.
- FR-24: After either mutation succeeds, React Query invalidates the list detail
  query so sorting and categories refresh.

## 5. API Surface

All endpoints are under `/api/v1`, require JWT auth (the `access_token`
cookie), and are tenant-scoped through the parent list, as existing item
endpoints are.

### 5.1 Modified: `shopping-items` resource attributes

These fields are added to both `RestModel` (top-level item responses) and
`NestedRestModel` (items embedded in `GET /shopping/lists/{id}`):

| Field | Type | Description |
|---|---|---|
| is_substituted | bool | True when the item has an active substitution |
| original_name | string/null | Original ingredient name, null when not substituted |
| original_quantity | string/null | Original quantity, null when not substituted or the original had none |
| original_category_id | UUID/null | Original category, null when not substituted or uncategorized |
| original_category_name | string/null | Original category name |
| original_category_sort_order | int/null | Original category sort order |

Existing request bodies (`CreateRequest`, `UpdateRequest`) do **not** accept
`original_*` fields. Clients cannot set them directly.

### 5.2 New: `POST /shopping/lists/{id}/items/{itemId}/substitution`

Sets or replaces a substitution.

Request (JSON:API resource type `shopping-item-substitutions`):

```json
{
  "data": {
    "type": "shopping-item-substitutions",
    "attributes": {
      "name": "shallots",
      "category_id": "optional-uuid"
    }
  }
}
```

| Field | Type | Required | Description |
|---|---|---|---|
| name | string | yes | Substitute name, 1–255 chars after trim |
| category_id | UUID | no | Explicit category. If omitted, auto-categorized |

Response: `200 OK` with the updated `shopping-items` resource.

Errors:

| Status | Condition |
|---|---|
| 400 | Malformed body |
| 404 | List or item not found (including an item that belongs to a different list) |
| 409 | List is archived |
| 422 | Name empty, over 255 chars, or equal to the original name (case-insensitive) |

### 5.3 New: `DELETE /shopping/lists/{id}/items/{itemId}/substitution`

Removes the substitution and restores the original.

Response: `200 OK` with the restored `shopping-items` resource. This returns 200
rather than 204 because the client needs the restored values.

Errors:

| Status | Condition |
|---|---|
| 404 | List or item not found |
| 409 | List is archived, or the item is not substituted |

### 5.4 Example substituted item (nested in list detail)

```json
{
  "id": "…",
  "name": "shallots",
  "quantity": "1 cup",
  "category_id": "…produce…",
  "category_name": "Produce",
  "category_sort_order": 1,
  "checked": false,
  "position": 4,
  "is_substituted": true,
  "original_name": "red onion",
  "original_quantity": "1 cup",
  "original_category_id": "…produce…",
  "original_category_name": "Produce",
  "original_category_sort_order": 1,
  "created_at": "…",
  "updated_at": "…"
}
```

## 6. Data Model

### `shopping_items`: new nullable columns

| Column | Type | Constraints |
|---|---|---|
| original_name | varchar(255) | Nullable. Non-null ⇔ item is substituted |
| original_quantity | varchar(100) | Nullable |
| original_category_id | uuid | Nullable |
| original_category_name | varchar(100) | Nullable |
| original_category_sort_order | int | Nullable |

- Column sizes match the existing `name`, `quantity`, `category_name` columns.
- Tenancy: `shopping_items` has no `tenant_id`. Tenant and household scoping
  comes from the parent `shopping_lists` row, as it does for every other item
  operation (`validateListModifiable` plus the list lookup). Substitution
  endpoints must resolve the list first and confirm the item belongs to it.
- Migration: additive nullable columns via the existing GORM `AutoMigrate` on
  `item.Entity`. Existing rows read as unsubstituted. No backfill. No new
  indexes (substitution state is never queried or filtered on).
- Domain model: `item.Model` gains the immutable private fields, getters, and
  an `IsSubstituted()` method. The builder gains matching setters. Substitute
  and restore are pure transformations that produce a new model.

## 7. Service Impact

### shopping-service
- `internal/item`: entity columns, model fields and getters, builder setters,
  `Make`/`ToEntity`, rest models and transforms, a new
  `SubstituteRequest` JSON:API request type, and processor methods
  `Substitute(id, input)` and `RemoveSubstitution(id)` that implement FR-3 to
  FR-12.
- `internal/list`: processor methods `SubstituteItem(listID, itemID, input,
  accessToken)` and `RemoveItemSubstitution(listID, itemID)`. They do the
  archived-list check, list/item ownership, and category resolution (reusing
  the existing auto-categorize and enrich helpers). Two new routes in
  `resource.go`.
- Docs: `docs/domain.md`, `docs/rest.md`, `docs/storage.md`.

### frontend
- Shopping item types and the JSON:API service gain the new attributes and two
  API calls. New React Query mutations.
- `ShoppingListDetailPage.tsx` and its item row/actions components: the
  Substitute dialog, the "for: …" display, and Remove substitution.

### recipe-service / category-service
- No code changes. They are used only through the existing client calls
  (auto-categorize lookup, category enrichment).

## 8. Non-Functional Requirements

- **Multi-tenancy:** every substitution endpoint resolves the list in the
  caller's tenant/household context first. Items in another tenant's list
  return 404. An item ID that exists but belongs to a different list than
  `{id}` returns 404.
- **Atomicity:** substitute and restore are each a single-row update. Snapshot
  and rename happen in one write, so there is never a partially snapshotted
  state.
- **Resilience:** if recipe-service or category-service is unavailable during
  auto-categorize or enrichment, the substitution still succeeds and keeps the
  item's current category. The failure is logged with `list_id` and `item_id`
  (same behavior as the existing add/update paths).
- **Performance:** no extra queries on list read. The new fields come back in
  the same row.
- **Observability:** handlers are registered with named routes
  (`SubstituteShoppingItem`, `RemoveShoppingItemSubstitution`) for
  request logging and tracing, consistent with the existing routes.
- **Testing:** unit tests for the model substitute/restore transformations,
  processor tests for FR-3 to FR-12 and FR-17, REST/handler tests for each
  error code, and frontend tests for the dialog validation and the rendering
  of the "for: …" line.

## 9. Open Questions

- None blocking. Possible follow-ups: recipe provenance on imported items
  ("for: Chicken Tikka"), and remembered substitutions offered on the next
  import.

## 10. Acceptance Criteria

- [ ] `shopping_items` has the five nullable `original_*` columns after service
      start. Existing items load as `is_substituted: false`.
- [ ] `POST …/items/{itemId}/substitution` with `{name: "shallots"}` on
      "red onion / 1 cup" returns `name: "shallots"`, `quantity: "1 cup"`,
      `is_substituted: true`, `original_name: "red onion"`,
      `original_quantity: "1 cup"`.
- [ ] When `category_id` is omitted, the substitute's category comes from the
      auto-categorize lookup. When no match is found, the prior category is
      kept.
- [ ] When `category_id` is supplied, it is used and enriched with name and
      sort order.
- [ ] Substituting again (shallots → leeks) keeps `original_name: "red onion"`.
- [ ] A substitute name equal to the original (case-insensitive, trimmed)
      returns 422. Empty or >255-char names return 422.
- [ ] `DELETE …/substitution` restores name, quantity, and category exactly,
      even after the quantity was edited via PATCH, and clears all
      `original_*` fields.
- [ ] `DELETE …/substitution` on an unsubstituted item returns 409. Both
      endpoints return 409 on archived lists and 404 for a missing or
      foreign item.
- [ ] `checked` and `position` are unchanged by substitute and remove.
- [ ] PATCH on a substituted item edits current values and leaves the
      `original_*` fields untouched.
- [ ] Frontend: Substitute… dialog validates input. A substituted item shows the
      substitute name plus "for: {original_name} · {original_quantity}" and a
      swap indicator, including when checked. Remove substitution restores the
      item in the UI. Actions are unavailable on archived lists.
- [ ] shopping-service `docs/domain.md`, `docs/rest.md`, and `docs/storage.md`
      are updated.
- [ ] Flagless `tools/verify.sh` exits 0.
