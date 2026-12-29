# Shopping Domain

## List

### Responsibility

Represents a named shopping list scoped to a tenant and household. Lists track their status and aggregate item counts.

### Core Models

**Model** (`internal/list/model.go`)

| Field | Type | Description |
|---|---|---|
| id | UUID | Unique identifier |
| tenantID | UUID | Owning tenant |
| householdID | UUID | Owning household |
| name | string | List name |
| status | string | `active` or `archived` |
| archivedAt | *time.Time | Timestamp when archived, nil if active |
| createdBy | UUID | User who created the list |
| itemCount | int | Total items in the list (computed) |
| checkedCount | int | Checked items in the list (computed) |
| createdAt | time.Time | Creation timestamp |
| updatedAt | time.Time | Last update timestamp |

The model is immutable. Fields are private with getter methods. `WithCounts` returns a new model with updated item and checked counts.

### Invariants

- Name is required
- Name must not exceed 255 characters
- Default status is `active`
- `IsArchived()` returns true when status is `archived`

### State Transitions

- **active -> archived**: Sets status to `archived` and records `archivedAt` timestamp
- **archived -> active**: Sets status to `active` and clears `archivedAt`
- Archiving an already-archived list returns `ErrAlreadyArchived`
- Unarchiving a non-archived list returns `ErrNotArchived`
- Updating an archived list returns `ErrArchived`

### Processors

**Processor** (`internal/list/processor.go`)

| Method | Description |
|---|---|
| List(status) | Returns lists filtered by status (defaults to `active`), with item counts |
| Get(id) | Returns a single list with item counts |
| Create(tenantID, householdID, userID, name) | Creates a new active list |
| Update(id, name) | Updates list name; rejects if archived |
| Delete(id) | Hard-deletes a list |
| Archive(id) | Transitions list from active to archived |
| Unarchive(id) | Transitions list from archived to active |
| GetWithItems(id) | Returns a list with all its items |
| AddItem(listID, input, accessToken) | Validates list is not archived; if no category was supplied, asks recipe-service to resolve the item name to a canonical ingredient and adopts its category; enriches category name/sort order via category-service; creates item |
| UpdateItem(listID, itemID, input, accessToken) | Validates list is not archived; on a name change with no explicit category, applies the same auto-categorize lookup; enriches category from category-service; updates item |
| RemoveItem(listID, itemID) | Validates list is not archived, deletes item |
| CheckItem(listID, itemID, checked) | Validates list is not archived, sets item checked state |
| UncheckAllItems(listID) | Validates list is not archived, unchecks all items in list |
| SubstituteItem(listID, itemID, name, categoryID, accessToken) | Validates list is not archived, resolves the substitute's category, applies the substitution |
| RemoveItemSubstitution(listID, itemID) | Validates list is not archived, restores the original item |
| ImportFromMealPlan(listID, planID, accessToken) | Validates list is not archived, fetches ingredients from recipe service, resolves categories, creates items |

> Cross-service calls forward the caller's `access_token` cookie rather than an `Authorization` header — recipe-service and category-service both authenticate via the cookie set by auth-service.

---

## Item

### Responsibility

Represents a single item on a shopping list. Items have optional quantity, category association, checked state, and sort position.

### Core Models

**Model** (`internal/item/model.go`)

| Field | Type | Description |
|---|---|---|
| id | UUID | Unique identifier |
| listID | UUID | Parent shopping list |
| name | string | Item name |
| quantity | *string | Optional quantity description |
| categoryID | *UUID | Optional category reference |
| categoryName | *string | Denormalized category name |
| categorySortOrder | *int | Denormalized category sort order |
| checked | bool | Whether the item is checked off |
| position | int | Sort position within the list |
| createdAt | time.Time | Creation timestamp |
| updatedAt | time.Time | Last update timestamp |
| originalName | *string | Name before the first substitution; nil when not substituted |
| originalQuantity | *string | Quantity snapshot taken at first substitution |
| originalCategoryID | *UUID | Category reference snapshot taken at first substitution |
| originalCategoryName | *string | Category name snapshot taken at first substitution |
| originalCategorySortOrder | *int | Category sort order snapshot taken at first substitution |

The model is immutable with private fields and getter methods. `IsSubstituted()` is derived from `originalName`.

### Invariants

- Name is required
- Name must not exceed 255 characters
- `substituted <=> original_name is non-null`; an empty `original_name` is never persisted

### Substitution

A shopper can swap an item for a substitute at the store and later undo the swap.

- The first substitution snapshots the current name, quantity, and category into the `original_*` fields. Repeated substitutions replace the name but keep the original snapshot.
- A substitute name is trimmed, required, and at most 255 characters. It must differ (case-insensitive, trimmed) from the original name, or `ErrSubstituteSameAsOriginal` is returned.
- Quantity is unchanged by a substitution.
- Category: an explicit `category_id` is resolved through category-service. Otherwise the substitute name is looked up in recipe-service (ingredient lookup) and its category used. If neither yields a category, the item keeps its current category.
- Removing a substitution restores the original name, quantity, and category and clears all `original_*` fields. Removing on a non-substituted item returns `ErrNotSubstituted`.
- Both operations require the list to be modifiable (not archived), and the item must belong to the list in the path.

### Processors

**Processor** (`internal/item/processor.go`)

| Method | Description |
|---|---|
| GetByListID(listID) | Returns all items for a list, ordered by category sort order (nulls last), position, created_at |
| Add(input) | Creates a new unchecked item; auto-assigns position if not provided |
| Update(listID, id, input) | Updates item fields; supports clearing category via `ClearCategory` flag |
| Delete(listID, id) | Hard-deletes an item |
| Check(listID, id, checked) | Sets the checked state of an item |
| UncheckAll(listID) | Bulk-unchecks all items for a list |
| Substitute(listID, id, input) | Applies a substitution to an item scoped by list; snapshots originals on first substitution |
| RemoveSubstitution(listID, id) | Restores the original name, quantity, and category of a substituted item |

---

## Access Control

### Invariants

- Every public request passes the shared membership check before any processor runs.
- Database queries, updates and deletes on entities with a household column are restricted to the request's household, as well as its tenant. A list of another household is not found.
- An item is read, changed or deleted only through the list that holds it.
