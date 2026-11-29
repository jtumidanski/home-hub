# Shopping Item Substitution Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a shopper substitute a shopping item (shallots for red onion) while the item keeps its original name, quantity, and category, and restore the original exactly on removal.

**Architecture:** Five nullable `original_*` columns on `shopping_items`. Pure `item.Model.Substitute` / `RemoveSubstitution` transformations, an `item.Processor` that loads the row scoped by `(id, list_id)`, and `list.Processor` orchestration (archived check, category resolution through the existing recipe/category clients). Two new JSON:API routes. On the frontend, a per-row `⋯` actions menu, a substitute dialog, and a "for: …" line.

**Tech Stack:** Go (GORM, gorilla/mux, api2go, testify, sqlite in-memory tests); React + TypeScript (React Query, react-hook-form + Zod, shadcn/ui, Vitest + Testing Library).

**Spec:** `docs/tasks/task-059-shopping-item-substitution/design.md` (PRD: `prd.md`). Read both. `context.md` lists the key files and gotchas.

## Global Constraints

- All backend changes stay in `services/shopping-service`. Do not change `shared/` or any other service.
- `internal/item` must not import HTTP clients. recipe-service and category-service are reached only from `internal/list` through `recipeclient.LookupIngredient` and `categoryclient.GetCategory`.
- Substituted ⇔ `original_name != nil`. `is_substituted` is derived, never stored.
- Substitute name: trimmed, 1–255 (Go `len`, matching the existing `Builder`). FR-7 comparison: `strings.EqualFold(name, strings.TrimSpace(ref))`.
- New endpoints map `ErrNameRequired`, `ErrNameTooLong`, `ErrSubstituteSameAsOriginal` to **422** `"Validation Failed"` with `err.Error()` as detail. Do not change the existing 400 mapping on create/update.
- Routes: `POST` and `DELETE /shopping/lists/{id}/items/{itemId}/substitution`, named `SubstituteShoppingItem` and `RemoveShoppingItemSubstitution`. Both return `200` with a `shopping-items` resource.
- Request resource type: `shopping-item-substitutions`.
- `CreateRequest` / `UpdateRequest` are not changed.
- Existing `UpdateItem`/`RemoveItem`/`CheckItem` ownership gap is out of scope (design §10). Do not fix it here.
- No Bruno requests: `bruno/` has no shopping collection.
- Frontend display copy: `for: {original_name}` plus ` · {original_quantity}` only when non-null. Swap icon `aria-label="Substituted"`. Menu trigger `aria-label="Actions for {name}"`. Menu items `Substitute…`, `Remove substitution`, `Delete`.
- Done = flagless `tools/verify.sh` exits 0.

## Review Focus

1. **Archived list + foreign item:** returns 409 (archived check runs first), not 404. Pinned in Task 5 handler tests.
2. **Restore after a PATCH that cleared or changed category / quantity:** restore must write the originals back, including NULLs. Pinned in Task 3 (`TestProcessor_RemoveSubstitution_AfterPatch`).
3. **Recipe-service down during substitute:** substitution still succeeds and keeps the current category. Pinned in Task 4 (lookup server returning 500).
4. **Whitespace/case-only substitute** (`"  Red Onion "` for `red onion`): 422, and the recipe-service lookup is not called for a blank name. Pinned in Task 2 and Task 4.
5. **Shopping-mode row a11y after the layout split:** the checkbox button keeps `role="checkbox"`, its accessible name, and `min-h-16`, and the menu trigger is a sibling, not nested. Existing page tests plus a new one in Task 8.

---

### Task 1: Item data plumbing (model, builder, entity, REST attributes)

**Files:**
- Modify: `services/shopping-service/internal/item/model.go`, `builder.go`, `entity.go`, `rest.go`
- Test: `services/shopping-service/internal/item/builder_test.go`, `entity_test.go`, `rest_test.go`

**Interfaces:**
- Produces:
  - `Model` getters `OriginalName() *string`, `OriginalQuantity() *string`, `OriginalCategoryID() *uuid.UUID`, `OriginalCategoryName() *string`, `OriginalCategorySortOrder() *int`, `IsSubstituted() bool`.
  - `Builder` setters `SetOriginalName(*string)`, `SetOriginalQuantity(*string)`, `SetOriginalCategoryID(*uuid.UUID)`, `SetOriginalCategoryName(*string)`, `SetOriginalCategorySortOrder(*int)`, each returning `*Builder`.
  - `CloneModel(m Model) *Builder`, which copies every field, including timestamps.
  - `var ErrOriginalNameEmpty = errors.New("original item name must not be empty when set")` in `builder.go`.
  - `Entity` fields `OriginalName *string \`gorm:"type:varchar(255)"\``, `OriginalQuantity *string \`gorm:"type:varchar(100)"\``, `OriginalCategoryId *uuid.UUID \`gorm:"type:uuid"\``, `OriginalCategoryName *string \`gorm:"type:varchar(100)"\``, `OriginalCategorySortOrder *int`. No indexes.
  - `RestModel` and `NestedRestModel` fields `IsSubstituted bool \`json:"is_substituted"\`` and `OriginalName`, `OriginalQuantity`, `OriginalCategoryId`, `OriginalCategoryName`, `OriginalCategorySortOrder`, tagged `original_name`, `original_quantity`, `original_category_id`, `original_category_name`, `original_category_sort_order`. All are pointer types with **no** `omitempty`.

- [ ] **Step 1: Write failing tests**
  - `builder_test.go`, `TestBuilder_Build` cases:
    - `"rejects empty original name"`: `SetName("x").SetOriginalName(ptr(""))` → `ErrOriginalNameEmpty`.
    - `"nil original name is unsubstituted"`: `IsSubstituted()==false`.
    - `"set original name is substituted"`: `IsSubstituted()==true`.
  - `TestCloneModel`: build a model with every field set (including all five originals, `checked=true`, `position=7`, timestamps), then `CloneModel(m).Build()` → `assert.Equal(t, m, clone)`.
  - `entity_test.go`, `TestMake`/`TestToEntity` cases `"round-trips original fields"`: all five originals survive `Make(m.ToEntity())`. `"nil originals stay nil"`.
  - `rest_test.go`, `TestTransform` and a new `TestTransformNested` case: a substituted model emits `IsSubstituted:true` and the five originals. An unsubstituted model emits `IsSubstituted:false` and nil originals. Add `TestNestedRestModel_JSONNulls`: `json.Marshal(TransformNested(unsubstituted))` contains `"original_name":null` and `"is_substituted":false`.

- [ ] **Step 2: Run and confirm failure**
  Run: `cd services/shopping-service && go test ./internal/item/...`
  Expected: compile errors (undefined getters/setters/`CloneModel`).

- [ ] **Step 3: Implement**
  Add the fields, getters, setters, and `CloneModel`. Add the `ErrOriginalNameEmpty` check to `Build()` after the name checks (`b.originalName != nil && *b.originalName == ""`). Map all five fields in `ToEntity` and `Make` (set them unconditionally, since they are pointers). Update `Transform` and `TransformNested`.

- [ ] **Step 4: Run and confirm pass**
  Run: `cd services/shopping-service && go test ./internal/item/... && go vet ./...`
  Expected: PASS.

- [ ] **Step 5: Commit**
  `git commit -m "feat(shopping): add original_* fields to shopping item model, entity, and rest"`

---

### Task 2: Pure substitution transformations

**Files:**
- Create: `services/shopping-service/internal/item/substitution.go`
- Test: `services/shopping-service/internal/item/substitution_test.go`

**Interfaces:**
- Consumes: Task 1 getters, setters, and `CloneModel`.
- Produces:
  ```go
  var ErrSubstituteSameAsOriginal = errors.New("substitute name must differ from the original name")
  var ErrNotSubstituted = errors.New("shopping item is not substituted")
  type CategoryRef struct { ID *uuid.UUID; Name *string; SortOrder *int }
  func (m Model) Substitute(name string, category *CategoryRef) (Model, error)
  func (m Model) RemoveSubstitution() (Model, error)
  ```

- [ ] **Step 1: Write failing table-driven tests** (`TestModel_Substitute`, `TestModel_RemoveSubstitution`)
  Fixture: `red onion`, qty `"1 cup"`, category `{produceID,"Produce",1}`, `checked=true`, `position=4`.
  - first substitution `("shallots", nil)`: name `shallots`, quantity `"1 cup"`, category unchanged. `OriginalName=="red onion"`, `OriginalQuantity=="1 cup"`, `OriginalCategoryID==produceID`, `OriginalCategoryName=="Produce"`, `OriginalCategorySortOrder==1`. `Checked()` true, `Position()` 4, `Id`/`ListID`/`CreatedAt` unchanged.
  - category supplied `{dairyID,"Dairy",3}`: current category is Dairy. Originals still Produce.
  - category supplied with nil Name/SortOrder: `CategoryID==dairyID`, `CategoryName==nil`, `CategorySortOrder==nil`.
  - re-substitution: substitute to `shallots`, then `("leeks", nil)`. `Name=="leeks"`, `OriginalName=="red onion"`.
  - re-substitute to the current name (`shallots` → `shallots`): no error.
  - FR-7 unsubstituted: `"  Red Onion "` → `ErrSubstituteSameAsOriginal`.
  - FR-7 substituted: after `shallots`, `("RED ONION", nil)` → `ErrSubstituteSameAsOriginal`.
  - `""` and `"   "` → `ErrNameRequired`. `strings.Repeat("a",256)` → `ErrNameTooLong`. `strings.Repeat("a",255)` → OK.
  - trims: `"  shallots  "` → `Name=="shallots"`.
  - fixture with nil quantity and nil category, substitute: originals nil except `OriginalName`.
  - remove: substituted, then edit quantity via `CloneModel(...).SetQuantity("2 cups")`, then remove. Name, qty, and category equal the fixture, all five originals nil, `IsSubstituted()` false, checked/position unchanged.
  - remove on the nil-quantity/nil-category fixture restores nil quantity and category.
  - remove on unsubstituted → `ErrNotSubstituted`.
  - the receiver is unchanged after `Substitute` (immutability): the original `m.Name()` is still `red onion`.

- [ ] **Step 2: Run and confirm failure**
  Run: `cd services/shopping-service && go test ./internal/item/ -run 'TestModel_'`
  Expected: compile failure.

- [ ] **Step 3: Implement** using the rules in design §5.2 (steps 1–5 and the remove rules). Build the result through `CloneModel(m)...Build()`.

- [ ] **Step 4: Run and confirm pass.** Same command. Expected: PASS.

- [ ] **Step 5: Commit**
  `git commit -m "feat(shopping): pure substitute/remove-substitution model transformations"`

---

### Task 3: Item processor and scoped provider

**Files:**
- Modify: `services/shopping-service/internal/item/provider.go`, `processor.go`
- Test: `services/shopping-service/internal/item/processor_test.go`

**Interfaces:**
- Consumes: Task 2 `Substitute`, `RemoveSubstitution`, `CategoryRef`.
- Produces:
  ```go
  func GetByIDInList(listID, id uuid.UUID) database.EntityProvider[Entity] // WHERE id = ? AND list_id = ?
  type SubstituteInput struct { Name string; Category *CategoryRef } // nil = keep current
  func (p *Processor) Substitute(listID, id uuid.UUID, input SubstituteInput) (Model, error)
  func (p *Processor) RemoveSubstitution(listID, id uuid.UUID) (Model, error)
  ```
  A provider miss returns `ErrNotFound`. Transformation errors are returned unwrapped (`errors.Is` must match).

- [ ] **Step 1: Write failing tests** (use the existing `setupTestDB`/`newTestProcessor`)
  - `TestProcessor_Substitute_Persists`: Add `red onion`/`1 cup`, `Substitute(listID, id, {Name:"shallots"})`, then reload through `GetByListID`. Name `shallots`, `OriginalName` `red onion`, `UpdatedAt` is after the pre-substitute `UpdatedAt`.
  - `TestProcessor_Substitute_ForeignList`: item in list A, call with list B → `ErrorIs ErrNotFound`. The row is unchanged.
  - `TestProcessor_Substitute_UnknownItem` → `ErrNotFound`.
  - `TestProcessor_Substitute_ValidationError`: `"RED ONION"` → `ErrSubstituteSameAsOriginal`. Nothing persisted.
  - `TestProcessor_RemoveSubstitution_Persists`: substitute, remove, reload. Fully restored, originals nil.
  - `TestProcessor_RemoveSubstitution_NotSubstituted` → `ErrNotSubstituted`.
  - `TestProcessor_RemoveSubstitution_ForeignList` → `ErrNotFound`.
  - `TestProcessor_Update_PreservesOriginals` (FR-13): substitute, then `Update(id, UpdateInput{Name:ptr("leeks"), Quantity:ptr("2 cups"), ClearCategory:true})`. Reload: `OriginalName=="red onion"`, `OriginalQuantity=="1 cup"`, original category intact, `IsSubstituted()`.
  - `TestProcessor_RemoveSubstitution_AfterPatch` (FR-10): continuing the above, remove → name `red onion`, qty `1 cup`, category Produce restored.

- [ ] **Step 2: Run and confirm failure**
  Run: `cd services/shopping-service && go test ./internal/item/ -run 'TestProcessor_'`

- [ ] **Step 3: Implement.** Load through `GetByIDInList`, then `Make`, the transformation, `ToEntity`, and `updateItem` (one `Save`). Return `Make(e)` of the saved entity. Do not modify `Update`.

- [ ] **Step 4: Run and confirm pass.** `go test ./internal/item/...`

- [ ] **Step 5: Commit**
  `git commit -m "feat(shopping): item processor substitute/remove scoped by list"`

---

### Task 4: List processor orchestration and category resolution

**Files:**
- Modify: `services/shopping-service/internal/list/processor.go`
- Test: `services/shopping-service/internal/list/processor_substitution_test.go` (new file; reuses `setupTestDB`, `testContext`, `createTestList` from `processor_test.go`)

**Interfaces:**
- Consumes: Task 3 `item.Processor.Substitute/RemoveSubstitution`, `item.SubstituteInput`, `item.CategoryRef`.
- Produces:
  ```go
  func (p *Processor) SubstituteItem(listID, itemID uuid.UUID, name string, categoryID *uuid.UUID, accessToken string) (item.Model, error)
  func (p *Processor) RemoveItemSubstitution(listID, itemID uuid.UUID) (item.Model, error)
  func (p *Processor) resolveSubstituteCategory(listID, itemID uuid.UUID, name string, categoryID *uuid.UUID, accessToken string) *item.CategoryRef
  ```
  `resolveSubstituteCategory` rules:
  1. If `categoryID != nil`, use `{ID: categoryID}` and enrich it.
  2. Else, if `name` (trimmed) is non-empty, `p.recipeClient != nil`, and the lookup matches with a `CategoryID`, use `{ID: lookup.CategoryID}` and enrich it.
  3. Else return nil.

  Enrichment uses `p.catClient.GetCategory` when `catClient != nil`. On failure, keep the ID with nil name and sort order, and log at Warn. A lookup error is logged at Warn with fields `list_id`, `item_id`, `item_name`. Both clients may be nil (existing tests construct `NewProcessor(..., nil, nil)`).

- [ ] **Step 1: Write failing tests**
  Use `httptest.NewServer` stubs with the real clients:
  - recipe: `GET /api/v1/ingredients/lookup` → 200 `{"data":{"id":"<uuid>","type":"ingredients","attributes":{"name":"shallot","display_name":"Shallot","category_id":"<produceID>"}}}`, or 404, or 500.
  - category: `GET /api/v1/categories` → `{"data":[{"id":"<produceID>","type":"categories","attributes":{"name":"Produce","sort_order":1}}]}`.

  Construct the processor with `NewProcessor(l, ctx, db, categoryclient.New(catSrv.URL), recipeclient.New(recSrv.URL))`. Seed items with `item.NewProcessor(...).Add` in a list created through `createTestList`.

  Tests:
  - `TestProcessor_SubstituteItem_AutoCategorizeHit`: item in Dairy, substitute `shallots`, lookup hits Produce → category Produce/1. Originals Dairy.
  - `TestProcessor_SubstituteItem_LookupMissKeepsCategory` (404) → category still Dairy.
  - `TestProcessor_SubstituteItem_LookupErrorKeepsCategory` (500) → succeeds, still Dairy.
  - `TestProcessor_SubstituteItem_ExplicitCategoryEnriched`: `categoryID=produceID` → Produce/1, and the recipe stub records **zero** calls.
  - `TestProcessor_SubstituteItem_EnrichFailureKeepsID`: category stub 500 → `CategoryID==produceID`, name/sort nil.
  - `TestProcessor_SubstituteItem_BlankNameSkipsLookup`: name `"   "` → `ErrNameRequired`, and the recipe stub has zero calls.
  - `TestProcessor_SubstituteItem_ArchivedList` and `TestProcessor_RemoveItemSubstitution_ArchivedList` → `ErrArchived` (archive through `p.Archive`).
  - `TestProcessor_SubstituteItem_OtherTenantList` → `ErrNotFound`. Create the list under tenant A, then call with a processor whose ctx is tenant B.
  - `TestProcessor_SubstituteItem_ForeignItem`: item in list A, call through list B (same tenant) → `item.ErrNotFound`.
  - `TestProcessor_RemoveItemSubstitution_Restores` with nil clients.

- [ ] **Step 2: Run and confirm failure**
  `cd services/shopping-service && go test ./internal/list/ -run 'Substitut'`

- [ ] **Step 3: Implement** per design §5.4. `validateListModifiable` runs first. Do not refactor `autoCategorize*`/`enrich*`.

- [ ] **Step 4: Run and confirm pass.** `go test ./internal/list/...`

- [ ] **Step 5: Commit**
  `git commit -m "feat(shopping): list processor substitute/remove with category resolution"`

---

### Task 5: REST endpoints, handler tests, and service docs

**Files:**
- Modify: `services/shopping-service/internal/item/rest.go` (`SubstituteRequest`), `services/shopping-service/internal/list/resource.go`
- Create: `services/shopping-service/internal/list/resource_test.go`
- Modify: `services/shopping-service/docs/domain.md` (Item section: substitution concept, invariant `substituted ⇔ original_name non-null`, FR-3/6/7/9/10/12 rules, the new processor methods), `docs/rest.md` (new attributes on item resources, both endpoints with request/response/error tables after `PATCH …/check`), `docs/storage.md` (the five columns in `shopping_items`)
- Test: `services/shopping-service/internal/item/rest_test.go`

**Interfaces:**
- Consumes: Task 4 `SubstituteItem`, `RemoveItemSubstitution`. Errors: `list.ErrNotFound`, `list.ErrArchived`, `item.ErrNotFound`, `item.ErrNotSubstituted`, `item.ErrNameRequired`, `item.ErrNameTooLong`, `item.ErrSubstituteSameAsOriginal`.
- Produces:
  ```go
  type SubstituteRequest struct {
      Id         uuid.UUID  `json:"-"`
      Name       string     `json:"name"`
      CategoryId *uuid.UUID `json:"category_id,omitempty"`
  }
  // GetName() "shopping-item-substitutions"; GetID(); SetID tolerates "" (copy CreateRequest)
  ```
  Handlers `substituteItemHandler` (`server.InputHandler[item.SubstituteRequest]`) and `removeItemSubstitutionHandler` (`server.GetHandler`), following `updateItemHandler`/`removeItemHandler`. Error→status table: design §5.5. Unknown errors are logged with `list_id`/`item_id`. Success: `server.MarshalResponse[item.RestModel]`, 200.

- [ ] **Step 1: Write failing tests**
  - `item/rest_test.go`: `TestSubstituteRequest_JSONAPIInterface` (name `shopping-item-substitutions`, `SetID("")` returns nil).
  - `list/resource_test.go`: build the fixture like `services/recipe-service/internal/recipeimage/resource_test.go`: mux router, `/api/v1` subrouter, a tenant middleware injecting `tenantctx.New(tenantID, householdID, userID)`, and `InitializeRoutes(db, catSrv.URL, recSrv.URL)(l, server.GetServerInformation(), api)`. The recipe stub returns 404 by default. Seed through `NewProcessor` with the same tenant ctx. Requests use `Content-Type: application/vnd.api+json` and the body `{"data":{"type":"shopping-item-substitutions","attributes":{...}}}`.

  Table `TestSubstituteItemHandler`, expected status per case:

  | case | status |
  |---|---|
  | valid `{name:"shallots"}` → body `data.attributes.is_substituted==true`, `original_name=="red onion"`, `quantity=="1 cup"` | 200 |
  | malformed JSON body | 400 |
  | unknown list id | 404 |
  | unknown item id | 404 |
  | item from another list | 404 |
  | archived list | 409 |
  | archived list + foreign item | 409 |
  | name `""` | 422 |
  | name 256 chars | 422 |
  | name `" RED onion "` | 422 |

  Table `TestRemoveItemSubstitutionHandler`: substituted item → 200 with `is_substituted==false`, `name=="red onion"`, and `original_name` JSON `null`. Not substituted → 409. Unknown list → 404. Unknown/foreign item → 404. Archived → 409.

- [ ] **Step 2: Run and confirm failure**
  `cd services/shopping-service && go test ./internal/list/ -run 'Handler'`

- [ ] **Step 3: Implement** the request type, the two handlers, and route registration (design §5.5 snippet). Then update the three docs files.

- [ ] **Step 4: Run and confirm pass.**
  `cd services/shopping-service && go build ./... && go vet ./... && go test ./...`

- [ ] **Step 5: Commit**
  `git commit -m "feat(shopping): substitution endpoints, handler tests, and service docs"`

---

### Task 6: Frontend data layer (types, service, hooks, schema)

**Files:**
- Modify: `frontend/src/types/models/shopping.ts`, `frontend/src/services/api/shopping.ts`, `frontend/src/lib/hooks/api/use-shopping.ts`, `frontend/src/lib/schemas/shopping.schema.ts`
- Test: `frontend/src/lib/schemas/__tests__/shopping.schema.test.ts` (create; check for an existing `__tests__` convention beside the schemas and follow it), `frontend/src/services/api/__tests__/shopping.test.ts` (create or extend if present)

**Interfaces:**
- Produces:
  - `ShoppingItemAttributes` gains `is_substituted: boolean; original_name: string | null; original_quantity: string | null; original_category_id: string | null; original_category_name: string | null; original_category_sort_order: number | null`.
  - `export interface ShoppingItemSubstituteAttributes { name: string; category_id?: string }`
  - `shoppingService.substituteItem(tenant: Tenant, listId: string, itemId: string, attrs: ShoppingItemSubstituteAttributes): Promise<ApiResponse<ShoppingItem>>`, which calls `setTenant` and then `api.post` to `/shopping/lists/${listId}/items/${itemId}/substitution` with `{ data: { type: "shopping-item-substitutions", attributes: attrs } }`.
  - `shoppingService.removeSubstitution(tenant: Tenant, listId: string, itemId: string): Promise<void>`, which calls `this.remove(tenant, …/substitution)`.
  - `useSubstituteShoppingItem(listId: string)`. Mutation variables are `{ itemId: string; attrs: ShoppingItemSubstituteAttributes }`. `onSuccess` invalidates `shoppingKeys.detail(tenant, household, listId)`. `onError` toasts `"Failed to substitute item"` **only when `!isValidationError(error)`**, because the dialog shows 422s inline.
  - `useRemoveShoppingItemSubstitution(listId: string)`. Variables are `itemId: string`. It invalidates the detail query and toasts `"Failed to remove substitution"` on error.
  - `shoppingItemSubstituteSchema = z.object({ name: z.string().trim().min(1, "Name is required").max(255, "Name must be 255 characters or fewer"), category_id: z.string().optional() })` and `type ShoppingItemSubstituteFormData`.

- [ ] **Step 1: Write failing tests**
  - Schema: `"   "` fails with `"Name is required"`. 255 `a`s pass. 256 fail with `"Name must be 255 characters or fewer"`. `"  shallots "` parses to `"shallots"`.
  - Service (mock `@/lib/api/client`): `substituteItem` posts to the exact URL with the exact envelope. `removeSubstitution` issues a DELETE to `…/items/i1/substitution`.

- [ ] **Step 2: Run and confirm failure.** `cd frontend && npx vitest run src/lib/schemas src/services/api`

- [ ] **Step 3: Implement.** Then fix any TypeScript fixtures that now lack the new required fields: run `cd frontend && npx tsc -b` and add `is_substituted: false` plus null originals to the failing fixtures.

- [ ] **Step 4: Run and confirm pass.** `cd frontend && npx tsc -b && npx vitest run src/lib/schemas src/services/api`

- [ ] **Step 5: Commit**
  `git commit -m "feat(frontend): shopping substitution types, service, hooks, schema"`

---

### Task 7: Substitute dialog component

**Files:**
- Create: `frontend/src/components/features/shopping/substitute-item-dialog.tsx`
- Test: `frontend/src/components/features/shopping/__tests__/substitute-item-dialog.test.tsx`

**Interfaces:**
- Consumes: Task 6 `useSubstituteShoppingItem`, `shoppingItemSubstituteSchema`, and the existing `useIngredientCategories()`. Categories are `data.data[]` with `id` and `attributes.name`.
- Produces:
  ```tsx
  export function SubstituteItemDialog(props: {
    listId: string;
    item: NestedShoppingItem | null; // null = closed
    onOpenChange: (open: boolean) => void;
  }): JSX.Element
  ```
  Behavior (design §6.2):
  - Title `Substitute item`. Helper text: `Replacing: {original_name ?? name}`, plus ` · {original_quantity ?? quantity}` when that value is non-null.
  - Name `Input` labelled `Substitute`. It is prefilled empty and reset each time the dialog opens.
  - Category `Select` labelled `Category`. The first option is `Auto (detect from name)` with value `__auto__`, which is the default. On submit `__auto__` becomes an omitted `category_id`.
  - Submit button `Substitute`. On success, call `onOpenChange(false)`. On `isValidationError(err)`, call `form.setError("name", { message: err.message })`.

- [ ] **Step 1: Write failing tests** (mock `@/lib/hooks/api/use-shopping` and `@/lib/hooks/api/use-ingredient-categories`; `mutateAsync` is a `vi.fn()`)
  - `shows "Replacing: red onion · 1 cup"` for an unsubstituted item `{name:"red onion",quantity:"1 cup"}`.
  - For a substituted item `{name:"shallots", original_name:"red onion", original_quantity:null, quantity:"2"}`, shows `Replacing: red onion` with no `·`.
  - Submitting an empty name shows `Name is required`, and `mutateAsync` is not called.
  - Submitting `shallots` with Auto calls `mutateAsync({ itemId: "i1", attrs: { name: "shallots" } })`, where `attrs` has no `category_id` key, then `onOpenChange(false)`.
  - With a category chosen, `attrs` equals `{ name: "shallots", category_id: "cat-produce" }`.
  - If `mutateAsync` rejects with `{ type: "validation", status: 422, message: "substitute name must differ from the original name" }`, that message renders in the dialog and `onOpenChange` is not called with `false`.

- [ ] **Step 2: Run and confirm failure.** `cd frontend && npx vitest run src/components/features/shopping`

- [ ] **Step 3: Implement.** Follow `components/features/tasks/create-task-dialog.tsx` for Form/Dialog structure.

- [ ] **Step 4: Run and confirm pass.** Same command, plus `npx tsc -b`.

- [ ] **Step 5: Commit**
  `git commit -m "feat(frontend): substitute item dialog"`

---

### Task 8: Row actions menu, substitution display, and page integration

**Files:**
- Create: `frontend/src/components/features/shopping/shopping-item-actions.tsx`
- Modify: `frontend/src/pages/ShoppingListDetailPage.tsx` (item rows, about lines 286–355)
- Test: `frontend/src/pages/__tests__/ShoppingListDetailPage.test.tsx`

**Interfaces:**
- Consumes: Task 6 `useRemoveShoppingItemSubstitution`, Task 7 `SubstituteItemDialog`, and the existing `useRemoveShoppingItem`.
- Produces:
  ```tsx
  export function ShoppingItemActions(props: {
    item: NestedShoppingItem;
    onSubstitute: (item: NestedShoppingItem) => void;
    onRemoveSubstitution: (itemId: string) => void;
    onDelete: (itemId: string) => void;
  }): JSX.Element
  ```
  The component is a `DropdownMenu` with a ghost icon `Button` trigger (`MoreHorizontal`, `size-11`, `aria-label="Actions for {name}"`). It has three items: `Substitute…`, `Remove substitution` (only when `is_substituted`), and `Delete`.

  Page changes:
  - Add `useState<NestedShoppingItem | null>` for the item being substituted. Render one `<SubstituteItemDialog>`.
  - In the interactive (shopping-mode) row, the outer element is `<div className="flex items-center">`. It holds the existing `<button role="checkbox" … className={cn(rowClass, "flex-1")}>` (keep `min-h-16`) and a sibling `<ShoppingItemActions>`.
  - The non-interactive row replaces the Trash `Button` with `<ShoppingItemActions>` when `!isArchived`. The page never renders `ShoppingItemActions` when `isArchived`.
  - Inside `label`: when `item.is_substituted`, put an `ArrowLeftRight` icon with `aria-label="Substituted"` before the name. Below the name, render `<span className="block text-xs text-muted-foreground">for: {original_name}{original_quantity ? ` · ${original_quantity}` : ""}</span>`. It has no `line-through`, and the quantity badge is unchanged.
  - Remove the now-unused `Trash2` import only if nothing else uses it (line 222 still does).

- [ ] **Step 1: Update and add page tests**
  - Add `useSubstituteShoppingItem` and `useRemoveShoppingItemSubstitution` (`mutate: mockRemoveSubMutate`) to the `use-shopping` mock. Mock `use-ingredient-categories` to `{ data: { data: [] } }`.
  - Add `is_substituted:false` and null originals to `ITEMS`, plus a third item `{id:"i3", name:"shallots", quantity:"1 cup", is_substituted:true, original_name:"red onion", original_quantity:"1 cup", checked:true, …}`.
  - Replace `"gives edit-mode remove buttons an accessible name"` with `"gives edit-mode action menus an accessible name"`, which expects the button `Actions for Milk`.
  - `renders "for: red onion · 1 cup" and the Substituted indicator on a checked substituted item`. Assert the "for:" element lacks `line-through`.
  - `offers Remove substitution only for substituted items and calls the mutation`: open `Actions for shallots`, click `Remove substitution`, expect `mockRemoveSubMutate` called with `"i3"`. Open `Actions for Milk` and assert there is no `Remove substitution` item.
  - `opens the substitute dialog from the actions menu` (dialog title `Substitute item` visible).
  - `renders the actions menu in shopping mode without nesting it inside the checkbox`: after `Start Shopping`, `getByRole("button",{name:"Actions for Milk"})` exists, and `within(getByRole("checkbox",{name:/Milk/})).queryByRole("button")` is null.
  - `hides item actions on archived lists`: `queryByRole("button",{name:/Actions for/})` is null.
  - Existing tests (`min-h-16`, keyboard toggle, row tap) must still pass unchanged.

- [ ] **Step 2: Run and confirm failure.** `cd frontend && npx vitest run src/pages/__tests__/ShoppingListDetailPage.test.tsx`

- [ ] **Step 3: Implement** `ShoppingItemActions` and the page changes.

- [ ] **Step 4: Run and confirm pass.** `cd frontend && npx tsc -b && npm run lint && npx vitest run`

- [ ] **Step 5: Commit**
  `git commit -m "feat(frontend): item actions menu, substitution display, and remove substitution"`

---

### Task 9: Full verification gate

**Files:** none expected. Fix-ups go in whatever file the gate names.

- [ ] **Step 1:** Run flagless `tools/verify.sh` from the worktree root, through a `task-verifier` dispatch. Expected: exit 0. The docker leg rebuilds shopping-service and the frontend only, since nothing changed in `shared/`.
- [ ] **Step 2:** On failure, fix the first failing block, commit (`fix(task-059): …`), and re-run until exit 0.
- [ ] **Step 3:** Tick the PRD §10 acceptance criteria that are now evidenced, and commit the `prd.md` update.
