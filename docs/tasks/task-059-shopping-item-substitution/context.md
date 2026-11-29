# task-059 Shopping Item Substitution — Context

Companion to `plan.md`. Spec: `design.md`. Requirements: `prd.md`.

## Key files

### Backend (`services/shopping-service/internal/`)

| File | Role in this task |
|---|---|
| `item/model.go`, `item/builder.go` | Immutable `Model` and `Builder`. `Build()` validates name (`ErrNameRequired`, `ErrNameTooLong`, using `len` > 255). Gains `original_*` fields, `CloneModel`, and `ErrOriginalNameEmpty`. |
| `item/entity.go` | `Entity` (`shopping_items`), `Migration` = `AutoMigrate`, `Make`, `ToEntity`. New nullable columns are added through AutoMigrate. No hand-written migration. |
| `item/substitution.go` (new) | `CategoryRef`, `Model.Substitute`, `Model.RemoveSubstitution`, `ErrSubstituteSameAsOriginal`, `ErrNotSubstituted`. |
| `item/provider.go` | `GetByID`, `GetByListID`. Gains `GetByIDInList(listID, id)`. |
| `item/administrator.go` | `updateItem` = set `UpdatedAt` + `db.Save`. Reused unchanged. |
| `item/processor.go` | Existing ops mutate the entity in place. New `Substitute` and `RemoveSubstitution` go through the pure model methods. `Update` is untouched; FR-13 holds because `Save` round-trips the loaded entity. |
| `item/rest.go` | `RestModel` (id `json:"-"`), `NestedRestModel` (id `json:"id"`), request types. Gains six attributes and `SubstituteRequest`. |
| `list/processor.go` | `validateListModifiable` (tenant-scoped via list lookup → `ErrNotFound`/`ErrArchived`), `autoCategorize*`/`enrich*` helpers (typed to Add/UpdateInput; **do not refactor**), `tenantHeaders()`. Gains `SubstituteItem`, `RemoveItemSubstitution`, `resolveSubstituteCategory`. |
| `list/resource.go` | `InitializeRoutes(db, categoryServiceURL, recipeServiceURL)`; handler pattern `server.ParseID("id", … ParseID("itemId", …))`, `server.WriteError(w, status, title, detail)`, `server.MarshalResponse[item.RestModel]`. `accessTokenCookie(r)` for forwarding. |
| `categoryclient/client.go` | `GetCategory` = `ListCategories` (`GET /api/v1/categories`) + filter. Response `{"data":[{"id","type","attributes":{"name","sort_order"}}]}`. |
| `recipeclient/client.go` | `LookupIngredient(name, token, tenantID, householdID) (*IngredientLookup, matched bool, err)`. `GET /api/v1/ingredients/lookup?name=`. 404 = clean miss. Blank name short-circuits to a miss. Response `{"data":{"id","type","attributes":{"name","display_name","category_id"}}}`. |
| `docs/domain.md`, `docs/rest.md`, `docs/storage.md` | Service docs updated in Task 5. |

### Frontend (`frontend/src/`)

| File | Role |
|---|---|
| `types/models/shopping.ts` | `ShoppingItemAttributes`. `NestedShoppingItem extends` it. |
| `services/api/shopping.ts` | `ShoppingService`. POST-with-body pattern = `this.setTenant(tenant); api.post(...)` (see `uncheckAll`). `this.remove` returns `Promise<void>`. |
| `lib/hooks/api/use-shopping.ts` | Mutation hooks. Invalidate `shoppingKeys.detail(tenant, household, listId)`. Toast via `getErrorMessage`. |
| `lib/schemas/shopping.schema.ts` | Zod schemas. |
| `lib/api/errors.ts` | Thrown API errors are plain `AppError` objects `{message, status, type}`. 422 → `type: "validation"`. Use `isValidationError(err)` and `err.message` (the server `detail`). |
| `lib/hooks/api/use-ingredient-categories.ts` | `useIngredientCategories()` → `ApiListResponse<IngredientCategory>` (`id`, `attributes.name`, `attributes.sort_order`). |
| `pages/ShoppingListDetailPage.tsx` | Item rows at about lines 286–355. Shopping mode = `<button role="checkbox">` with `min-h-16`. Edit mode = `<div>` + Trash button (`aria-label="Remove {name}"`). `Trash2` is also used at line 222 (list Delete). |
| `pages/__tests__/ShoppingListDetailPage.test.tsx` | Mocks the whole `use-shopping` module. New hooks **must** be added to that mock, or the page will crash in tests. |
| `components/features/tasks/create-task-dialog.tsx` | Reference Dialog + react-hook-form + Zod pattern. |
| `components/ui/{dialog,dropdown-menu,select,form}.tsx` | shadcn primitives available. |

### Test references

- Item and list processor tests: sqlite `:memory:` + `database.RegisterTenantCallbacks`. List tests build ctx with `tenantctx.New(tenantID, householdID, userID)` and `NewProcessor(l, ctx, db, nil, nil)`. All client calls must be nil-safe.
- No `resource_test.go` exists in shopping-service yet. Pattern to copy: `services/recipe-service/internal/recipeimage/resource_test.go` (mux router + `/api/v1` subrouter + tenant-ctx middleware + `InitializeRoutes(...)(l, server.GetServerInformation(), api)`).
- No existing httptest client stubs in shopping-service. Task 4/5 introduce them using the real `categoryclient.New(url)` / `recipeclient.New(url)`.

## Decisions carried from design (do not relitigate)

1. Storage: five nullable columns on `shopping_items`. No new table, no JSONB.
2. API: a sub-resource `POST`/`DELETE …/items/{itemId}/substitution`, not PATCH attributes.
3. Rules are pure `Model` methods, built through `CloneModel`. Existing processors keep their entity-mutation style.
4. `item.Processor` methods take `listID`. Ownership is enforced in the load query (`GetByIDInList`).
5. New endpoints use 422 for validation. The existing 400 mapping is unchanged.
6. One per-row `⋯` menu in edit and shopping modes replaces the trash button. It is not rendered on archived lists.
7. Client remove uses void `api.delete` + invalidation. The server still returns 200 + body.
8. Re-substituting to the current substitute name is allowed. Only equality with the *original* is rejected.
9. Order: the archived check precedes the item lookup, so an archived list with a foreign item → 409.

## Decisions made while planning

- `ErrOriginalNameEmpty` is the name of the Builder invariant error (the design left it unnamed).
- Transformations live in a new `item/substitution.go` rather than growing `model.go`.
- The substitute hook suppresses its toast for validation errors, because the dialog renders them inline.
- No Bruno requests. `bruno/` has no shopping collection (design §9 made this conditional).
- Icon: `ArrowLeftRight`. Menu trigger icon: `MoreHorizontal`.

## Discrepancy to be aware of

- The design says the category picker options come from "category-service `/categories`" via `useIngredientCategories()`. That hook actually calls recipe-service `GET /ingredients/category-summary`. The IDs it returns are expected to be the same category IDs that `categoryclient.GetCategory` resolves, since ingredient categories are owned by category-service. If enrichment of a picked category fails in manual testing, check this first. The plan keeps the design's choice of hook.

## Dependencies between tasks

T1 → T2 → T3 → T4 → T5 (backend chain). T6 → T7 → T8 (frontend chain). The two chains are independent until T9 (gate). The frontend can start once the attribute names in T1/T5 are fixed (they are fixed in this plan).

## Out of scope

- The ownership gap in the existing `UpdateItem`/`RemoveItem`/`CheckItem` (design §10). Follow-up task.
- Recipe provenance, a substitution library, write-back to recipes.
