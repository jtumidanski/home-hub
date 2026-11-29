# Shopping Item Substitution — Design

Task: task-059-shopping-item-substitution
PRD: `docs/tasks/task-059-shopping-item-substitution/prd.md` (approved)
Created: 2026-11-29

---

## 1. Intent

A shopper often buys something other than what the recipe asked for (shallots
instead of red onion). Today the only option is renaming the item, which loses
what the recipe called for. This feature turns the item into the substitute
(that is what gets bought, checked off, and sorted by aisle) and keeps a
reference to the original name and quantity on the item. Removing the
substitution restores the original exactly.

What makes this a failure even if it technically works:

- The original reference gets lost or overwritten. This covers
  re-substitution, PATCH edits, and partial writes.
- A substitution reaches into another list's or another tenant's items.
- Substituting is hard to do mid-aisle, which is the main use case.

## 2. Goals, non-goals, constraints

Goals and non-goals are as in PRD §2. The constraints that shape this design:

- **Service boundary.** All changes are in `shopping-service` and the
  frontend. recipe-service and category-service are reached only through the
  existing `recipeclient.LookupIngredient` and `categoryclient.GetCategory`
  calls, from `list.Processor`. `item` must stay free of HTTP clients, which
  is how it works today.
- **Tenancy.** `shopping_items` has no `tenant_id`, so the shared GORM tenant
  callbacks (`shared/go/database/tenant_callbacks.go`) do not filter it.
  Isolation comes from resolving the parent list (which the callbacks do
  filter) **and** confirming the item belongs to that list.
- **Atomicity.** The snapshot and the rename happen in one `db.Save` of one
  row.
- **No extra read cost.** The new data lives in the same row and is returned by
  the existing `GetByListID` query.

## 3. Current state (what was found)

- `internal/item` holds `Model`, `Builder`, `Entity`, the rest models, and a
  `Processor` with `Add`, `Update`, `Delete`, `Check`, and `UncheckAll`. These
  mutate the loaded `Entity` in place and `Save` it. No existing operation
  goes through a model transformation.
- `internal/list.Processor` orchestrates item operations. It calls
  `validateListModifiable(listID)` (returns 404 or 409), then auto-categorizes
  with `autoCategorize`/`autoCategorizeUpdate` and enriches with
  `enrichCategory`/`enrichUpdateCategory`, and then calls the item processor.
  On a lookup miss or failure the category input stays untouched. On
  enrichment failure it logs and stores the `category_id` without a name or
  sort order.
- **Gap:** the existing item operations (`UpdateItem`, `RemoveItem`,
  `CheckItem`) look the item up by `itemID` alone. They never check that it
  belongs to `{id}`. The new endpoints must not repeat this (PRD §8). Fixing
  the existing endpoints is out of scope, but it is noted in §10.
- Existing item-name validation errors map to **400**. The PRD requires
  **422** for the new endpoint. The new endpoint gets its own error mapping.
  The existing mapping is unchanged.
- **Frontend:** `ShoppingListDetailPage.tsx` renders items inline. There is no
  separate row component and no edit action. In edit mode each row has a
  single trash `Button`. In shopping mode the whole row is a
  `<button role="checkbox">`. No shopping category picker exists, but
  `useIngredientCategories()` (category-service `/categories`) and
  `components/ui/select.tsx` and `dropdown-menu.tsx` do. `api.delete()`
  returns `Promise<void>` and ignores the response body.

## 4. Approaches considered

### 4.1 Storage

| Approach | Tradeoff | Verdict |
|---|---|---|
| **A. Five nullable `original_*` columns on `shopping_items`** | Additive `AutoMigrate`. Same row, so no extra read cost and one-row atomic writes. Typed columns. Five more fields through model, builder, entity, and rest. | **Chosen** (PRD §6) |
| B. 1:1 `shopping_item_substitutions` table | Keeps the item table narrow, but list reads need a join or a second query (breaks the "no extra queries" NFR). Substitute and restore become two-table writes that need a transaction. | Rejected |
| C. One JSONB `original` column | Fewer columns, but untyped. Needs a custom GORM serializer and makes "substituted ⇔ non-null" less obvious to read. | Rejected |

### 4.2 API shape

| Approach | Tradeoff | Verdict |
|---|---|---|
| **A. Sub-resource `POST`/`DELETE …/items/{itemId}/substitution`** | Explicit intent. Snapshot rules live in one place. Separate request type, so `original_*` can never come in through `PATCH`. | **Chosen** (PRD §5) |
| B. Extra attributes on `PATCH …/items/{itemId}` | No new routes, but it mixes "edit the substitute" with "substitute" semantics (FR-13) and makes clearing ambiguous. | Rejected |

### 4.3 Where the substitution rules live

| Approach | Tradeoff | Verdict |
|---|---|---|
| **A. Pure model methods `Model.Substitute` / `Model.RemoveSubstitution` returning a new `Model`; the item processor loads, transforms, and saves** | Matches the PRD and backend guidelines (immutable models, pure transformations). The FR-3/6/7/9/12 rules can be unit-tested with no DB. Breaks from the existing processors' "mutate entity in place" style. | **Chosen** |
| B. Mutate `Entity` in `item.Processor` like `Update` does | Consistent with nearby code, but the rules can then only be tested against a DB, and it goes against the PRD's explicit domain-model statement. | Rejected |

### 4.4 Frontend entry point

| Approach | Tradeoff | Verdict |
|---|---|---|
| **A. A per-row `⋯` `DropdownMenu` (Substitute… / Remove substitution / Delete), available in both edit and shopping modes on non-archived lists** | Works mid-aisle, which is the main use case. One place for item actions. In shopping mode the row must become a flex container holding the check-toggle `<button>` plus a sibling menu trigger, so there are no nested buttons. | **Chosen** |
| B. Extra icon buttons next to the trash icon, edit mode only | Smallest change, but the shopper has to leave shopping mode to substitute. That defeats the mid-aisle story in the PRD overview. | Rejected |

PRD FR-18 says "alongside edit/delete". There is no edit action today, so the
menu holds Substitute…, Remove substitution (only when substituted), and
Delete. It replaces the bare trash button in edit mode. (Design call.)

### 4.5 DELETE response on the client

| Approach | Tradeoff | Verdict |
|---|---|---|
| **A. Use the existing `api.delete()` (void) and rely on the FR-24 detail-query invalidation** | No change to the API client. The UI refreshes from the list detail, which it does anyway for sorting. | **Chosen** |
| B. Add a `deleteWithBody<T>()` to `lib/api/client.ts` | Lets the client use the restored item directly, but adds client surface for no visible gain, since invalidation is required regardless. | Rejected |

The server still returns `200` with the restored resource, as in PRD §5.3, for
API consumers and Bruno.

## 5. Backend design (shopping-service)

### 5.1 `internal/item` — data and model

- **Entity** (`entity.go`): add the following columns. No indexes.
  ```go
  OriginalName              *string    `gorm:"type:varchar(255)"`
  OriginalQuantity          *string    `gorm:"type:varchar(100)"`
  OriginalCategoryId        *uuid.UUID `gorm:"type:uuid"`
  OriginalCategoryName      *string    `gorm:"type:varchar(100)"`
  OriginalCategorySortOrder *int
  ```
  The existing `Migration` (`AutoMigrate(&Entity{})`) adds them. Existing rows
  read as NULL, which means unsubstituted.
- **Model** (`model.go`): add the private fields `originalName`,
  `originalQuantity`, `originalCategoryID`, `originalCategoryName`, and
  `originalCategorySortOrder`, their getters, and
  `IsSubstituted() bool { return m.originalName != nil }`.
- **Builder** (`builder.go`): add the matching setters. Add
  `CloneModel(m Model) *Builder` (or the equivalent `Builder.From`), which
  copies every field. The pure transformations build their result from it.
  `Build()` keeps its name validation. It also rejects an `original_name` that
  is set but empty, so the invariant is enforced in one place.
- **Make / ToEntity**: map the five fields both ways.
- **Errors** (new, in `item`):
  - `ErrSubstituteSameAsOriginal`. Maps to 422.
  - `ErrNotSubstituted`. Maps to 409.
  - Reuse `ErrNameRequired` and `ErrNameTooLong`. On this endpoint they map to
    422.

### 5.2 Pure transformations (`model.go`)

```go
type CategoryRef struct {
    ID        *uuid.UUID
    Name      *string
    SortOrder *int
}

// Substitute returns a new Model with name = substitute. category == nil
// means "keep the current category".
func (m Model) Substitute(name string, category *CategoryRef) (Model, error)

// RemoveSubstitution returns a new Model restored from original_* with
// original_* cleared.
func (m Model) RemoveSubstitution() (Model, error)
```

`Substitute` rules:

1. `name = strings.TrimSpace(name)`. If empty, return `ErrNameRequired`. If
   longer than 255 bytes, return `ErrNameTooLong`. This uses the same `len`
   check as `Builder`.
2. `ref = originalName` if substituted, otherwise `name` (FR-7). If
   `strings.EqualFold(name, strings.TrimSpace(ref))`, return
   `ErrSubstituteSameAsOriginal`.
3. If the item is **not** substituted, snapshot the current name, quantity,
   category ID, category name, and category sort order into the `original_*`
   fields (FR-3). If it **is** substituted, leave `original_*` untouched
   (FR-6).
4. Set `name`. Keep `quantity` (FR-4). If `category != nil`, replace all three
   category fields with it. Otherwise keep them (FR-5 "no match").
5. `checked`, `position`, `id`, `listID`, and `createdAt` are copied unchanged
   (FR-8).

Re-substituting to the same name the item already has (shallots → shallots)
is allowed. It only fails when the name equals the *original*. (Design call:
it is harmless and idempotent.)

`RemoveSubstitution` rules: if not substituted, return `ErrNotSubstituted`.
Otherwise set `name ← *originalName` and set quantity, category ID, category
name, and category sort order from their originals. These are pointer copies,
so an original NULL quantity or category is restored as NULL (FR-9, FR-10).
Then clear all five `original_*` fields. `checked` and `position` are
unchanged (FR-11).

### 5.3 `item.Processor`

```go
type SubstituteInput struct {
    Name     string
    Category *CategoryRef // nil = keep current
}

func (p *Processor) Substitute(listID, id uuid.UUID, input SubstituteInput) (Model, error)
func (p *Processor) RemoveSubstitution(listID, id uuid.UUID) (Model, error)
```

Each one runs `GetByIDInList(listID, id)`, which is a new provider:
`WHERE id = ? AND list_id = ?`. A miss returns `ErrNotFound`. Then `Make`,
the pure transformation, `ToEntity`, and `updateItem` (one `Save`, which bumps
`updated_at`). It returns the saved model.

*Deviation from the PRD's sketch* `Substitute(id, input)`: the methods take
`listID` so that ownership is enforced in the same query that loads the row.
This avoids a load-then-compare in `list` and keeps the check from being
forgotten. (Design call.)

`Update` (PATCH) is not modified. It loads the full entity and `Save`s it, so
the `original_*` columns round-trip untouched. This satisfies FR-13 with no
code change, and a processor test pins it.

### 5.4 `internal/list.Processor`

```go
func (p *Processor) SubstituteItem(listID, itemID uuid.UUID, name string, categoryID *uuid.UUID, accessToken string) (item.Model, error)
func (p *Processor) RemoveItemSubstitution(listID, itemID uuid.UUID) (item.Model, error)
```

`SubstituteItem`:

1. `validateListModifiable(listID)`. This returns `ErrNotFound` or
   `ErrArchived`, and it is tenant-scoped through the list callbacks
   (FR-17, PRD §8).
2. Resolve the category into `*item.CategoryRef`:
   - If `categoryID != nil`, set `ref = {ID: categoryID}` and enrich it
     through `catClient.GetCategory`. On enrichment failure, keep the ID with
     no name or sort order, which matches the existing add/update behavior.
   - Otherwise, if `recipeClient.LookupIngredient(trimmed name)` matches with
     a category, set `ref = {ID: lookup.CategoryID}` and enrich it the same
     way.
   - Otherwise (miss or lookup error), set `ref = nil`, which keeps the
     current category. A lookup error is logged at Warn with `list_id`,
     `item_id`, and `item_name` (PRD §8 resilience).
   - Implement this as a small helper, `resolveSubstituteCategory`, that
     reuses the client calls. The existing `autoCategorize*`/`enrich*`
     helpers are typed to `AddInput`/`UpdateInput`. Do not refactor them for
     this task. A helper that takes a name and an ID and returns a
     `CategoryRef` avoids a third input-typed copy.
   - Do not call recipe-service when the name is blank after trimming. Let
     validation fail in the model instead.
3. `item.NewProcessor(...).Substitute(listID, itemID, …)`.

`RemoveItemSubstitution` runs `validateListModifiable`, then
`itemProc.RemoveSubstitution(listID, itemID)`. It makes no external calls.

Order note: the archived check runs before item lookup. An archived list with
a foreign item therefore returns 409. This is consistent with the existing
endpoints.

### 5.5 REST (`item/rest.go`, `list/resource.go`)

- Add the six attributes to `RestModel` and `NestedRestModel`:
  `is_substituted` (bool, always present) plus the five `original_*` fields
  (pointer types, serialized as `null` when unset, so no `omitempty`). Update
  `Transform` and `TransformNested`.
- New request type in `item/rest.go`:
  ```go
  type SubstituteRequest struct {
      Id         uuid.UUID  `json:"-"`
      Name       string     `json:"name"`
      CategoryId *uuid.UUID `json:"category_id,omitempty"`
  }
  func (SubstituteRequest) GetName() string { return "shopping-item-substitutions" }
  // SetID tolerates "" like CreateRequest
  ```
  `CreateRequest` and `UpdateRequest` are not changed, so clients cannot set
  `original_*` through them.
- Routes, registered next to the item routes:
  ```go
  rihItemSubstitute := server.RegisterInputHandler[item.SubstituteRequest](l)(si)
  api.HandleFunc("/shopping/lists/{id}/items/{itemId}/substitution",
      rihItemSubstitute("SubstituteShoppingItem", substituteItemHandler(...))).Methods(http.MethodPost)
  api.HandleFunc("/shopping/lists/{id}/items/{itemId}/substitution",
      rh("RemoveShoppingItemSubstitution", removeItemSubstitutionHandler(...))).Methods(http.MethodDelete)
  ```
- Error mapping for both handlers:

  | Error | Status |
  |---|---|
  | body unmarshal failure (framework) | 400 |
  | `list.ErrNotFound` | 404 "Shopping list not found" |
  | `item.ErrNotFound` | 404 "Item not found" |
  | `list.ErrArchived` | 409 "Cannot modify archived list" |
  | `item.ErrNotSubstituted` | 409 "Item is not substituted" |
  | `item.ErrNameRequired`, `ErrNameTooLong`, `ErrSubstituteSameAsOriginal` | 422 "Validation Failed" + `err.Error()` |
  | other | 500 + log |

  Both handlers return `200` with the `shopping-items` resource through
  `server.MarshalResponse[item.RestModel]`.

### 5.6 Docs

Update `services/shopping-service/docs/domain.md` (the substitution concept,
invariant, and rules), `rest.md` (the new attributes, both endpoints, and
error tables), and `storage.md` (the five columns).

## 6. Frontend design

### 6.1 Types, service, and hooks

- `types/models/shopping.ts`: add `is_substituted: boolean`,
  `original_name: string | null`, `original_quantity: string | null`,
  `original_category_id: string | null`,
  `original_category_name: string | null`, and
  `original_category_sort_order: number | null` to `ShoppingItemAttributes`.
  `NestedShoppingItem` inherits them. Add
  `ShoppingItemSubstituteAttributes { name: string; category_id?: string }`.
- `services/api/shopping.ts`:
  - `substituteItem(tenant, listId, itemId, attrs)` POSTs `{ data: { type:
    "shopping-item-substitutions", attributes } }` and returns
    `ApiResponse<ShoppingItem>`. This mirrors `uncheckAll`/`importMealPlan`,
    which call `this.setTenant` and `api.post`.
  - `removeSubstitution(tenant, listId, itemId)` calls
    `this.remove(...)`, which returns `Promise<void>` (see §4.5).
- `lib/hooks/api/use-shopping.ts`: add
  `useSubstituteShoppingItem(listId)` and
  `useRemoveShoppingItemSubstitution(listId)`. On success both invalidate
  `shoppingKeys.detail(tenant, household, listId)`, the same as
  `useUpdateShoppingItem` (FR-24). Item counts do not change, so the lists
  query is not invalidated.
- `lib/schemas/shopping.schema.ts`: add
  `shoppingItemSubstituteSchema = z.object({ name: z.string().trim().min(1,
  "Name is required").max(255, …), category_id: z.string().optional() })`
  (FR-23).

### 6.2 Components

Extract per-item UI out of the 429-line page into
`components/features/shopping/`:

- `shopping-item-actions.tsx`: a `DropdownMenu` with a `⋯` trigger and an
  `aria-label` of "Actions for {name}". It contains:
  - "Substitute…", which opens the dialog.
  - "Remove substitution", only when `is_substituted`. It calls the remove
    mutation directly with no confirmation (FR-20).
  - "Delete", which replaces the bare trash button and calls the existing
    `removeItem`.

  It is not rendered on archived lists (FR-22).
- `substitute-item-dialog.tsx`: a `Dialog` with a react-hook-form form,
  `zodResolver(shoppingItemSubstituteSchema)`, a name `Input`, and a category
  `Select` populated from `useIngredientCategories()`. The Select's first
  option is "Auto (detect from name)" with sentinel value `__auto__`, mapped
  to `undefined` on submit, because Radix Select cannot use `""` as a value.
  Helper text reads "Replacing: {original_name ?? name} · {original_quantity ??
  quantity}", omitting the quantity part when it is null. When the item is
  already substituted the name field is prefilled empty. A server 422 is
  surfaced through `form.setError("name", { message })` (FR-23). The dialog
  closes on success.
- Substitution display, inside the existing `label` span: a `Repeat`/
  `ArrowLeftRight` lucide icon (`aria-label="Substituted"`) before the name,
  and a second line `<span className="block text-xs text-muted-foreground">for:
  {original_name}{original_quantity ? ` · ${original_quantity}` : ""}</span>`.
  It stays visible when checked, inheriting the row's `opacity-60`, and is not
  struck through. Only the name gets `line-through` (FR-21). The current
  `quantity` badge is unchanged (FR-19).

### 6.3 Row layout change (shopping mode)

Today an interactive row is a single `<button role="checkbox">`. In the new
layout a `div` flex container holds two siblings:

- the existing toggle `<button role="checkbox">`, which contains the box and
  the label and has `flex-1`
- the `ShoppingItemActions` trigger

This avoids nested interactive elements. The large touch target for checking
is preserved. The menu trigger is a separate 44px icon button. The page owns
the `useState<NestedShoppingItem | null>` for the item being substituted and
renders a single `SubstituteItemDialog` instance.

```
 [ ] shallots ⇄              [1 cup]   ⋯
     for: red onion · 1 cup
```

## 7. Testing

**Backend** (Go, table-driven, following the existing `*_test.go` style in
each package):

- `item` model tests:
  - First substitution snapshots all five fields and keeps the quantity.
  - Re-substitution keeps the originals.
  - Category nil versus set.
  - FR-7 case-insensitive and trimmed comparison against `original_name` when
    substituted and against `name` otherwise.
  - Empty and 256-character names.
  - Remove restores NULL quantity and category exactly.
  - Remove on an unsubstituted item returns `ErrNotSubstituted`.
  - `checked` and `position` are preserved by both operations.
- `item` entity and rest tests: `Make`/`ToEntity` round-trip of the
  `original_*` fields. `Transform` and `TransformNested` emit
  `is_substituted` and the originals.
- `item` processor tests (the existing sqlite/test DB setup):
  - Substitute then remove persists correctly.
  - A foreign item (wrong `listID`) returns `ErrNotFound`.
  - **PATCH on a substituted item leaves `original_*` untouched (FR-13).**
  - Restore after a PATCH quantity edit restores the original quantity
    (FR-10).
- `list` processor tests:
  - Archived list returns `ErrArchived` for both operations.
  - Auto-categorize hit adopts the category.
  - Miss or lookup error keeps the current category.
  - Explicit `category_id` is enriched.

  The client fakes follow whatever `list/processor_test.go` already uses for
  `recipeclient` and `categoryclient`.
- `list` rest and handler tests: every status in the §5.5 table for both
  routes.

**Frontend** (Vitest + Testing Library, following
`pages/__tests__/ShoppingListDetailPage.test.tsx`):

- Dialog validation: an empty name shows an error, and 255 characters is the
  limit.
- A server 422 is shown inline.
- Submitting with "Auto" omits `category_id`.
- A substituted item renders "for: red onion · 1 cup" and the swap indicator,
  including when checked.
- "Remove substitution" calls the mutation.
- The actions menu is absent on an archived list and present in shopping
  mode.

**Gate:** flagless `tools/verify.sh` exits 0. No `shared/` change is planned,
so the docker leg should only rebuild shopping-service and the frontend.

## 8. Decisions made in this design (for review)

1. `item.Processor.Substitute/RemoveSubstitution` take `listID` and load
   through a new `GetByIDInList` provider (§5.3).
2. The rules are pure `Model` methods built through a new `CloneModel`
   builder helper. Existing processors keep their entity-mutation style.
3. A new `resolveSubstituteCategory` helper is used instead of refactoring the
   `AddInput`/`UpdateInput`-typed helpers.
4. The new endpoint maps validation errors to 422. The existing 400 mapping on
   item create and update is unchanged.
5. The frontend uses one per-row `⋯` actions menu in both edit and shopping
   modes, replacing the bare trash button.
6. Removing a substitution on the client uses the existing void
   `api.delete` plus invalidation.
7. Re-substituting to the current substitute name is allowed.
8. Category picker options come from `useIngredientCategories()`, with an
   "Auto" sentinel.

## 9. Left to the builder

- Exact component file names and where the dialog state lives, within the
  §6.2 structure.
- Whether to add Bruno requests under `bruno/` for the two endpoints. This is
  recommended if a shopping collection already exists there.
- Icon choice (`Repeat` vs `ArrowLeftRight`) and the exact copy of the helper
  text.

## 10. Out of scope (observed, not fixed)

- The existing `UpdateItem`, `RemoveItem`, and `CheckItem` paths do not verify
  that `itemID` belongs to `{id}`. Because items have no `tenant_id`, an
  authenticated caller who knows an item UUID from another list could reach it
  through any of their own modifiable lists. This is worth a follow-up task
  that switches those paths to `GetByIDInList`. This design uses the scoped
  lookup for the new endpoints only.
