
# Backend Audit — shopping-service (task-059 changed packages: internal/item, internal/list)

- **Date:** 2026-11-29
- **Build:** PASS (`go build ./...` clean)
- **Tests:** PASS (item, list, wishlist ok; `go test ./... -count=1`)
- **Overall:** PASS (no blocking findings; 2 non-blocking warns)

## Checklist (domain packages `item`, `list`; both have model.go)

| ID | Status | Evidence |
|----|--------|----------|
| DOM-01 | PASS | item/builder.go: NewBuilder, setters l.64-78, Build() validation incl. ErrOriginalNameEmpty; CloneModel added |
| DOM-02 | PASS | item/entity.go ToEntity maps all 5 original_* fields |
| DOM-03 | PASS | item/entity.go Make(Entity) (Model, error) sets original_* via builder |
| DOM-04/05 | PASS | item/rest.go Transform, TransformSlice (l.167); new handlers use Transform for single item |
| DOM-06 | PASS | item/processor.go:21 `l logrus.FieldLogger` |
| DOM-07 | PASS | list/resource.go substituteItemHandler/removeItemSubstitutionHandler pass d.Logger() to NewProcessor |
| DOM-08 | PASS | list/resource.go:49 POST substitution via rihItemSubstitute (RegisterInputHandler); DELETE uses rh (no body) |
| DOM-09 | PASS | list/resource.go item.Transform error checked in both new handlers |
| DOM-10 | PASS | item/processor_test.go:23, list/processor_test.go:25 RegisterTenantCallbacks |
| DOM-11 | PASS | item/provider.go GetByIDInList uses database.Query (lazy) |
| DOM-12 | PASS | no os.Getenv in resource.go |
| DOM-13/14/15 | PASS | handlers call only list Processor methods; no providers, no db.Create/Save/Delete in resource.go |
| DOM-16 | PASS | item/processor.go transform -> updateItem (item/administrator.go:18) |
| DOM-17 | PASS (see W1) | list/resource.go writeSubstitutionError: 404/409/422/500 with logged 500 default |
| DOM-18 | PASS | SubstituteRequest GetName/GetID/SetID (item/rest.go); RestModel GetName/GetID/SetID retained |
| DOM-19 | PASS | SubstituteRequest flat (Id, Name, CategoryId) |
| DOM-20 | WARN (W2) | see below |
| SEC | N/A | not an auth service; no ParseUnverified/hardcoded secrets in changed files |

## Non-blocking
- W1 (DOM-17): list/resource.go:407 maps validation errors to 422, not the guideline's 400. This is an explicit PRD/design decision (design.md:60-61, :291), so recorded as a documented deviation, not a failure.
- W2 (DOM-20): item/substitution_test.go uses sequential `t.Run` subtests with per-case setup (l.62-204) rather than `tests := []struct{}` tables (only "name validation" l.128-141 is table-driven). Other new tests (processor_test.go, rest_test.go, resource_test.go) are table-driven.

---

# Plan Adherence — task-059-shopping-item-substitution

**Plan:** docs/tasks/task-059-shopping-item-substitution/plan.md (Tasks 1-9)
**Audit Date:** 2026-11-29
**Branch:** task-059-shopping-item-substitution (merge-base main..HEAD)

## Executive Summary

Tasks 1-8 are DONE with evidence in code and tests; Task 9 is DONE except the flagless verify, which the controller runs concurrently (excluded per ruling). Every test case enumerated in the plan has a matching test. Independent run: shopping-service `go build` clean, `go test ./... -count=1` 200 passed; frontend `tsc -b` clean and 89 tests in the 12 affected files pass. plan.md checkboxes are all still `- [ ]` (0 ticked); progress.md is the completion record, which is cosmetic only.

## Task Completion

| # | Task | Status | Evidence |
|---|------|--------|----------|
| 1 | Item data plumbing | DONE | item/{model,builder,entity,rest}.go + builder_test, entity_test, rest_test changed in diff |
| 2 | Pure transformations | DONE | item/substitution.go (RemoveSubstitution :61-79), substitution_test.go TestModel_Substitute/RemoveSubstitution |
| 3 | Item processor + GetByIDInList | DONE | item/provider.go, processor.go; processor_test.go:295-424 has all 9 plan tests incl. FR-13 and FR-10 |
| 4 | List processor orchestration | DONE | list/processor.go; processor_substitution_test.go has all 11 plan tests |
| 5 | REST endpoints + docs | DONE | list/resource.go:32,49-50 (POST/DELETE per design 5.5), :396-446 error mapping; resource_test.go TestSubstituteItemHandler/TestRemoveItemSubstitutionHandler; docs domain/rest/storage.md changed |
| 6 | Frontend data layer | DONE | types, services/api/shopping.ts, use-shopping.ts, shopping.schema.ts + schema/service tests |
| 7 | Substitute dialog | DONE | substitute-item-dialog.tsx + test (formula ruling settled) |
| 8 | Actions menu + page | DONE | shopping-item-actions.tsx, ShoppingListDetailPage.tsx + test |
| 9 | Verification + PRD tick | PARTIAL (by ruling) | Step 3 in 20e8ca4; only prd.md:350 "flagless verify exits 0" unticked, pending controller gate |

Completion: 8/9 DONE, 1 pending the controller-run gate. Skipped without approval: 0.

## Parked findings: plan/PRD gaps?

- NULL-category restore after PATCH adds a category: NOT a plan gap. Plan Task 3 specifies only the Produce-category AfterPatch case, which exists (processor_test.go:404). The NULL restore is covered at model level by the plan's Task 2 "remove on nil-quantity/nil-category fixture" case; the logic is unconditional setters (substitution.go:66-74). PRD 10 "restores category exactly" is satisfied. A processor-level NULL test would be a nice-to-have only.
- No HTTP-level category-resolution test: NOT a plan gap. Plan Task 5 specifies the recipe stub returns 404 by default and lists no resolution cases; Task 4 covers resolution at processor level.

## Findings

None blocking. Minor: plan.md step checkboxes not ticked (progress.md holds state).

## Build & Test

| Service | Build | Tests |
|---|---|---|
| shopping-service | PASS | PASS (200) |
| frontend (affected files) | PASS (tsc -b) | PASS (89); full-suite/lint left to the flagless gate |

**Plan Adherence:** FULL (pending gate). **Recommendation:** READY_TO_MERGE once flagless tools/verify.sh exits 0.

# Frontend Audit — task-059-shopping-item-substitution

- **Scope:** shopping-item-actions.tsx, substitute-item-dialog.tsx, use-shopping.ts, shopping.schema.ts, ShoppingListDetailPage.tsx, services/api/shopping.ts, types/models/shopping.ts (+ tests)
- **Build:** PASS (`npm run build`). **Tests:** 1137 passed, 0 failed (`npm test -- --run`; `--watchAll` is not a vitest flag).
- **Overall:** PASS (no blocking findings)

| ID | Status | Evidence |
|----|--------|----------|
| FE-01 any | PASS | grep of scoped files: no matches |
| FE-02 class concat | PASS | page uses `cn(rowClass, "flex-1")` (ShoppingListDetailPage.tsx ~l.356) |
| FE-03 api client in components | PASS | no `lib/api/client` import in components/page |
| FE-04 inline zod | PASS | schema in lib/schemas/shopping.schema.ts:9-12 |
| FE-05 spinners | PASS | no animate-spin |
| FE-06 hardcoded colors | PASS | only semantic (`text-muted-foreground`, `text-destructive`) |
| FE-07 mutation | PASS | no push/splice/sort |
| FE-08 default exports | PASS | named exports only |
| FE-09 tenant guard | PASS | use-shopping.ts new mutations use useTenant(); mutations (no `enabled` needed) |
| FE-10 keys | PASS | invalidation via shoppingKeys.detail(tenant, household, listId) |
| FE-11 error handling | PASS | mutation onError uses getErrorMessage + toast; dialog's catch maps validation error to field error (substitute-item-dialog.tsx:53-57) |
| FE-12 JSON:API shape | PASS | types/models/shopping.ts attributes additions |
| FE-13 BaseService | PASS | services/api/shopping.ts: class extends BaseService; substituteItem uses same setTenant+api.post pattern as archive/uncheck-all (l.45-57, 96) |
| FE-14 as const keys | PASS | no key factory changes |
| FE-15 forms | PASS | substitute-item-dialog.tsx:38-41 useForm + zodResolver |
| FE-16 schema type | PASS | shopping.schema.ts:14 z.infer |
| FE-19 cursor-pointer | PASS | interactive elements are Button/DropdownMenuItem (button-based) |
| FE-17 tests | PASS | substitute-item-dialog.test.tsx, ShoppingListDetailPage.test.tsx, shopping.test.ts (service), shopping.schema.test.ts |
| FE-18 mocks | N/A | no `__mocks__` for shopping service changed |

## Non-blocking notes
- shopping-item-actions.tsx has no dedicated test file; covered via page tests (ShoppingListDetailPage.test.tsx). Low risk.
- Page: `item.original_quantity ? ...` while dialog uses `!== null` — empty-string edge only; cosmetic.
- Known-ruled items (Radix polyfills in tests, reset on item.id) not re-raised.
