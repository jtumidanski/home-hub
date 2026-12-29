# Branch-end audit: task-061-ai-agent-access

Six reviews, run in parallel over `main...HEAD` at 7433c6f, and one scoped review of the fix round.

| Review | Verdict | Blocking |
|---|---|---|
| Plan adherence, Tasks 1-7 | PASS | 0 |
| Plan adherence, Tasks 8-14 | PASS | 0 |
| Plan adherence, Tasks 15-22 | PASS | 0 |
| Backend: shared, account, auth, mcp | NEEDS-WORK | 0 |
| Backend: other services | NEEDS-WORK | 0 |
| Frontend | NEEDS-WORK | 0 |
| Fix round 1 (7433c6f..e8ffe11) | APPROVED_WITH_FINDINGS | 0 |

Fix round 1 addressed the empty-theme gap, DOM-10, the button name in the user guide, the image-recording step in the runbook, and Go formatting. Findings that predate the branch were left alone. The full reports follow; machine-readable backend results are in `audit-backend-a.json` and `audit-backend-b.json`.

---

<!-- audit-plan-1-7 -->

# Plan Audit (Tasks 1-7) — task-061-ai-agent-access

**Plan path:** docs/tasks/task-061-ai-agent-access/plan.md
**Audit date:** 2026-12-29
**Branch:** task-061-ai-agent-access (HEAD 7433c6f)
**Base branch:** main

## Executive summary

All seven tasks are implemented. Nothing was skipped or stubbed, and every interface the plan lists for them exists.
One small gap: the preference update does not validate `theme` before writing (Task 6 Step 3). It does not block the PR.
The plan's 39 step checkboxes for Tasks 1-7 are all still unchecked. Status below comes from source, commits and module runs, not from checkboxes or the ledger.
The RED steps ("Expected: FAIL") cannot be verified after the fact.

## Task completion

| # | Task | Status | Evidence |
|---|------|--------|----------|
| 1 | Membership-enforcing middleware | DONE | commits 9beaea5, 99507d8 |
| 2 | Membership HTTP client, write timeout | DONE | commit ba2d230 |
| 3 | Membership check endpoint | DONE | commit adf7f3e |
| 4 | Router split, onboarding, context resolution | DONE | commit 84b1641 |
| 5 | Membership, household, invitation rules | DONE | commit b3b27e4 |
| 6 | Preferences and retention rules | DONE, with one minor gap | commit 7b3bb4d |
| 7 | Household filter | DONE | commit 9f89997 |

**Completion rate:** 7/7. **Skipped without approval:** 0. **Partial:** 0 tasks (one sub-requirement, below).

### Step evidence

**Task 1**
- Step 1: `TestMiddleware` table at `shared/go/auth/middleware_test.go:92-156`; identical denial bodies at `:217`; token never logged at `:232`.
- Step 2: `shared/go/auth/identity_test.go:16,63`; `shared/go/auth/internal_token_test.go:13,44`; `shared/go/auth/authtest/authtest_test.go:57`.
- Step 4: claims in `shared/go/auth/auth.go` (`Claims`, `IsAgent`); `Access` and `MembershipChecker` in `membership.go`; `Middleware`, `WithReadOnlyRoute` and the route-template lookup in `middleware.go`; `IdentityMiddleware` and `RequestedContext` in `identity.go`; SHA-256 plus constant-time compare in `internal_token.go`; error bodies in `errors.go`; `shared/go/auth/authtest/authtest.go`.
- Step 5: `mux v1.8.1` in `shared/go/auth/go.mod`. The temporary `LegacyMiddleware` rename was later removed by Task 12; no Go reference remains.
- `shared/go/auth` does not import `shared/go/server`.
- Commit subject matches the plan. The trailer names Sonnet 5.6 (ruling under Task 1 in the ledger).

**Task 2**
- `shared/go/auth/http_checker.go`: 500 ms attempt and 1 s overall, retry only on a connection error, redirects disabled, `MaxIdleConnsPerHost: 32`, `WaitReady` warns on the first and every tenth failure.
- `shared/go/server/server.go`: `WithWriteTimeout`, `httpServer()`, default 15 s.
- Tests: `shared/go/auth/http_checker_test.go:45-331` covers each listed case; `shared/go/server/server_test.go:10`.

**Task 3**
- `services/account-service/internal/access/access.go` (join on household ID and equal tenant IDs under `WithoutTenantFilter`) and `resource.go` (single route wrapped in `RequireInternalToken`, no `/internal` subrouter).
- `services/account-service/cmd/main.go`: `MustHaveInternalToken` runs before `database.Connect`; endpoint mounted.
- Tests: check table at `internal/access/access_test.go:90-109`; ambient tenant at `:140`; creation order at `:168`; endpoint token, bad request and body tests at `internal/access/resource_test.go:38-112`.

**Task 4**
- `services/account-service/cmd/api.go`: identity subrouter registered first, with exactly the seven identity routes.
- `cmd/api_test.go`: `TestMainRoutesGuarded` and `TestSplitPathsUseTheIntendedMiddleware` (Review Focus 2).
- `tenant/entity.go` `CreatedByUserId`; `household/processor.go` `CreateAuthorized` (one transaction, tenant row lock); `preference/processor.go` `FindOrCreate` returns non-not-found errors; `appcontext/context.go` treats the hint as unverified and persists the replacement household.
- Tests: `household/authorized_test.go:52-175` (rule table, atomicity, 10 concurrent creates), `tenant` `TestLockTenantSQL` and `visibility_test.go:23`, `appcontext/resolve_test.go:85-152`, `preference/processor_test.go:139,167`, `invitation/processor_test.go:235-290`, `invitation/resource_test.go`.
- Deviation, same goal: the tenant get/create and invitation accept/decline handlers do not call `tenantctx.WithContext`. They use explicit predicates or `WithoutTenantFilter` (`invitation/processor.go` `Accept`, `Decline`).

**Task 5**
- `membership/processor.go`: `CreateAuthorized`, `UpdateRoleAuthorized`, `ByHouseholdAuthorized`, `ErrOnlyOwnerGrantsOwner`, checks in the processor.
- `household/processor.go`: `ByUserProvider`, `AuthorizeMember`; tenant condition in the raw SQL in `household/member.go`.
- `invitation/processor.go`: owner-only grant of `owner`, non-member revoke is not found.
- Tests cover the plan's table: `membership/authorized_test.go:90-292`, `household/access_test.go:60-156`, `invitation/authorized_test.go:82-175`.

**Task 6**
- `preference/processor.go` `Update` (own row, household checked before any write) and `preference/rest.go` `SetToOneReferenceID` (relationship form).
- `householdpreference/administrator.go` matches `id` and `user_id` for both PATCH routes.
- `retention/resource.go` (purge: 403 with no active household or a viewer) and `retention/fanout.go` (`RunScope`, per-service `limit=100`, filter before limit, cap 100, `url.Values` escaping).
- Tests: `preference/resource_test.go:103-160`, `householdpreference/rest_test.go:298`, `retention/resource_test.go:63,106`, `retention/fanout_test.go:74-153`.
- Ruled: the retention category patch can still write partially (ledger ruling under Task 6).

**Task 7**
- `shared/go/database/household_callbacks.go` (`clause.CurrentTable` qualification, opt-outs, opt-in); `database.go` and `tenant_callbacks.go` updated.
- Tests: `shared/go/database/household_callbacks_test.go:116-214` covers each listed case.

## Gaps

1. **Minor, does not block.** Task 6 Step 3 says "validate every field before writing any", and the ledger ruling binds that to the preference update. `services/account-service/internal/preference/processor.go` `Update` never validates `theme`. `{"theme":""}`, with or without a valid household, is written by `updateOwn` (`administrator.go`), then `Make` fails on `ErrThemeRequired` (`builder.go:69`), so the request returns 500 with the row already changed. Later `FindOrCreate` calls for that user, including `/contexts/current`, then fail until a valid theme is patched. The same empty-theme write exists on main, and it only affects the caller's own row. This finding comes from reading the source; it was not reproduced by a test.

Deferred minors for Tasks 1-7 that are already in the ledger were not re-reported.

## Build and test results

Commands: `GOWORK=off go build ./... && GOWORK=off go test ./... -count=1` per module.

| Module | Build | Tests | Notes |
|--------|-------|-------|-------|
| shared/go/auth | PASS | PASS | |
| shared/go/server | PASS | PASS | |
| shared/go/database | PASS in workspace mode | PASS in workspace mode | `GOWORK=off` fails with missing `go.sum` entries. An export of the merge base fails the same way, and the branch does not touch this module's `go.mod` or `go.sum`. |
| services/account-service | PASS | PASS | |

The repo gate (`tools/verify.sh`), Docker and kubectl were not run, as instructed.

## Overall assessment

- **Plan adherence (Tasks 1-7):** FULL, apart from the minor validation gap.
- **Recommendation:** READY_TO_MERGE for this shard, subject to the flagless gate and the other shards.

## Action items

1. Optional: reject an empty `theme` with 400 in `preference.Processor.Update` before `updateOwn`, and add a test row in `preference/resource_test.go`.

---

<!-- audit-plan-8-14 -->

# Plan Audit (shard: Tasks 8-14) — task-061-ai-agent-access

**Plan Path:** docs/tasks/task-061-ai-agent-access/plan.md
**Audit Date:** 2026-12-29
**Branch:** task-061-ai-agent-access (HEAD 7433c6f)
**Base Branch:** main

## Executive Summary

PASS. All seven tasks (36 steps) are implemented; nothing in this shard is skipped, deferred without record, or stubbed, and nothing blocks the PR. `GOWORK=off go build ./... && go test ./... -count=1` passed in all 12 services this shard touches, plus `account-service` and `shared/go/auth`. `tools/verify.sh`, docker and Postgres were not run by this review.

## Task Completion

| # | Task | Status | Evidence |
|---|------|--------|----------|
| 8 | recipe-service middleware, recipes, plans | DONE | a7d131c |
| 9 | ingredients and normalization | DONE | da6c428 |
| 10 | shopping-service | DONE | ebac8f1 |
| 11 | productivity and package | DONE | ae69359 |
| 12 | remaining services, remove old middleware | DONE | 818b3d5 |
| 13 | API key domain and endpoints | DONE | 6b0f579 |
| 14 | key exchange and agent JWT | DONE | d298d2c |

**Completion Rate:** 7/7 tasks (100%). Skipped without approval: 0. Partial: 0.

Paths below are relative to `services/`.

### Task 8

- Step 1 (tests): `recipe-service/cmd/api_test.go:33` (routes guarded), `:38` (read agent may parse); `recipe-service/internal/recipe/processor_integration_test.go:171` (H2/H3 isolation, all list sorts including usage), `:250` (`TestListTags_Scoped`); `recipe-service/internal/plan/processor_integration_test.go:149`, `:203`; `recipe-service/internal/planitem/processor_integration_test.go:89`.
- Step 3: `recipe-service/cmd/api.go:32-38` (`mountAPI`, read-only parse route); `recipe-service/cmd/main.go:35`, `:38`, `:58` (token, household filter, `WaitReady`); `recipe-service/internal/plan/resource.go:30`, `:55` (context passed, model query replaces `db.Table`); `recipe-service/internal/planitem/provider.go:10` (lookup by item and plan); `recipe-service/internal/recipe/provider.go:228-233` (tags scoped). `RegisterHouseholdCallbacks` is in the module's test database helpers.

### Task 9

- Step 1: `recipe-service/internal/ingredient/isolation_test.go:24` and `resource_test.go` (merge 400/404/rollback, delete scope and abort, aliases, list usage, recipe list scope); `processor_integration_test.go:216` (suggestion ordering, checked by dry-run SQL because sqlite lacks `ILIKE`); `recipe-service/internal/normalization/processor_integration_test.go:163` and `resource_test.go` (resolve cases, `saveAsAlias`).
- Step 3: `recipe-service/internal/ingredient/processor.go:185`, `:204` (`Delete`, `Merge`, one transaction each), `:262` (`RemoveAlias`); `provider.go:95`, `:113`, `:134` (explicit tenant conditions, with the required comment); `recipe-service/internal/normalization/processor.go:217`.
- The renormalize audit change from the ledger ruling is present in the same package.

### Task 10

- Step 1: `shopping-service/cmd/api_test.go`; `shopping-service/internal/list/processor_test.go:492`, `:540`; wishlist tests register the household callback.
- Step 3: `shopping-service/internal/item/processor.go:28`, `:104`, `:142`, `:149` (`listID` first; the unscoped `GetByID` is deleted); `shopping-service/internal/config/config.go:33-34`; `cmd/api.go` and `cmd/main.go` follow the adoption pattern.

### Task 11

- Step 1: `cmd/api_test.go` in both services; `TestHouseholdIsolation` in the six productivity packages the plan names and at `package-service/internal/tracking/processor_test.go:383`; `package-service/internal/poller/poller_test.go:72` (`TestPollersSeeAllHouseholds`).
- Step 3: `productivity-service/cmd/main.go:28`, `:31`, `:47`; `package-service/cmd/main.go:27`, `:30`, `:62`.

### Task 12

- Step 1: `cmd/api_test.go` in all seven; calendar exempts only the OAuth callback by method and template (`calendar-service/cmd/api_test.go:24`); `TestLoad_AccountServiceURL` in the tracker and workout `internal/config/config_test.go`.
- Step 3: `mountAPI` plus token check and `WaitReady` in all seven; none enables the household filter; calendar registers its public subrouter first (`calendar-service/cmd/api.go`).
- Step 4: `grep -rn LegacyMiddleware --include='*.go' .` returns nothing. `ACCOUNT_BASE_URL` remains only in the two tests asserting it is ignored and in `tools/routing_test.sh`.

### Task 13

- Step 1: `auth-service/internal/apikey/{builder,processor,resource,optional}_test.go`, `internal/jwt/issuer_test.go`, `internal/user/provider_test.go` (`TestLockUserSQL`), `internal/user/resource_test.go` (`TestAgentTokenRejected`), `internal/resource/logout_test.go`.
- Step 3: `auth-service/internal/apikey/processor.go:64`, `:161`, `:167`, `:191`, `:196`; `internal/jwt/issuer.go:24`; `cmd/main.go:28`, `:52` (no `WaitReady`, as the plan requires). The `api_keys` columns match PRD section 6 and the response fields match PRD 5.1. `go.mod` has both `replace` lines and the Dockerfile copies `tenant` and `auth`.

### Task 14

- Step 1: `auth-service/internal/apikey/exchange_test.go` (success and 60 s claims, identical 401s with distinct reasons, 503, internal token, 1 KiB limit, `last_used_at` at 30 s and 61 s, rejoin, `TestAgentTokenAcceptedBySharedMiddleware`).
- Step 3: `auth-service/internal/apikey/exchange.go:69` (checks user, tenant and household), `:122`; `administrator.go:30` (single conditional update); `internal/jwt/issuer.go:91`.
- The plan's file list names `cmd/api.go` as modified; only `cmd/main.go:57` changed, because the internal route is mounted outside the public API. Same result, not a gap.

## Skipped / Deferred Tasks

None in this shard.

## Notes (none blocking)

- All step checkboxes in plan.md for Tasks 8-14 remain unchecked (from `plan.md:327`); completion is recorded only in `progress.md`.
- The "expected: FAIL" runs (Step 2 of each task) cannot be verified from the commit history, since each task is one commit holding tests and code.
- Commit trailers name Sonnet 5.6 instead of the plan's Opus 5.6, under the Task 1 ruling in `progress.md`.
- The deferred minors recorded in `progress.md` for Tasks 8-14 are test-coverage or hardening items, not missing plan steps. None were re-graded as blockers.

## Build & Test Results

| Module | Build | Tests |
|---|---|---|
| recipe-service | PASS | PASS |
| shopping-service | PASS | PASS |
| productivity-service | PASS | PASS |
| package-service | PASS | PASS |
| category-service | PASS | PASS |
| calendar-service | PASS | PASS |
| dashboard-service | PASS | PASS |
| weather-service | PASS | PASS |
| tracker-service | PASS | PASS |
| workout-service | PASS | PASS |
| sports-service | PASS | PASS |
| auth-service | PASS | PASS |
| account-service | PASS | PASS |
| shared/go/auth | PASS | PASS |

## Overall Assessment

- **Plan Adherence:** FULL (for Tasks 8-14)
- **Recommendation:** READY_TO_MERGE for this shard, subject to the flagless `tools/verify.sh` run and the other shards.

## Action Items

None.

---

<!-- audit-plan-15-22 -->

# Plan Audit, Tasks 15-22: task-061-ai-agent-access

**Plan Path:** docs/tasks/task-061-ai-agent-access/plan.md
**Audit Date:** 2026-12-29
**Branch:** task-061-ai-agent-access (HEAD 7433c6f)
**Base Branch:** main

## Executive Summary

All eight tasks (15-22) are implemented. I found nothing skipped, stubbed or deferred without a ruling. There is one minor documentation inaccuracy, which does not block the PR. The builds and tests in scope pass. The flagless `tools/verify.sh`, the docker builds, the Compose check and the Kubernetes dry run were outside this audit's limits.

## Task Completion

Paths under `mcp/` mean `services/mcp-service/`.

| Task | Step | Status | Evidence / Notes |
|---|---|---|---|
| 15 | 1 tests | DONE | `mcp/internal/authn/middleware_test.go:105-285`, `exchange_test.go:82-204`, `ratelimit/ratelimit_test.go:33-85`, `cmd/api_test.go:130-248`, `config/config_test.go:20` |
| 15 | 3 implement | DONE | `mcp/internal/authn/{principal,exchange,middleware}.go`; `ratelimit/ratelimit.go`; `cmd/api.go:20-38` (Stateless, JSONResponse, 1 MiB); `internal/tools/registry.go:115` (private cache scope, moved here from cmd); `cmd/main.go` (60 s write timeout); `Dockerfile` copies the five shared modules; `go.work` |
| 15 | 4 build | DONE | build and tests rerun; `-race` and docker build per progress.md, not rerun |
| 15 | 5 commit | DONE | d8bf369, fix 5dc97a2 |
| 16 | 1 tests | DONE | `mcp/internal/downstream/client_test.go:56-275`, `tools/call_test.go:171-382`, `read_test.go:54-335`, `registry_test.go:19-89`, `tools/toolstest/toolstest.go:61-225` |
| 16 | 3 implement | DONE | `downstream/client.go`, `errors.go`; `tools/{registry,call,args}.go`; the 16 read tools match the plan table (`connection.go`, `recipes_read.go`, `ingredients_read.go`, `categories_read.go`, `plans_read.go`, `shopping_read.go`); page limits 100/200/100 |
| 16 | 4-5 | DONE | tests pass; edb91ea |
| 17 | 1 tests | DONE | `tools/catalog_write_test.go:191-410`, `writelog_test.go:82-189` |
| 17 | 3 implement | DONE | `writelog.go`, `recipes_write.go` (planner merge at :211-219), `ingredients_write.go`, `categories_write.go`; fixed descriptions at `ingredients_write.go:312,425-426` |
| 17 | 4-5 | DONE | 0e4f6a8, fix 78c87b4 |
| 18 | 1 tests | DONE | `tools/plans_shopping_write_test.go:160-569`, `contract_test.go:46-136` |
| 18 | 3 implement | DONE | `plans_write.go`, `shopping_write.go`; 45 s budget and 401 stop in `addShoppingItems`; 33 write and 8 destructive tools pinned by the contract test |
| 18 | 4-5 | DONE | cb870ec; ruled description fixes in dd0f10d. `update_meal_plan_item` takes no `recipe_id` (ruled) |
| 19 | 1 tests | DONE | `frontend/src/lib/api/__tests__/client.test.ts:285-494`, `errors.test.ts:175-193`, `context/__tests__/tenant-context.test.tsx:197-256`, `context-recovery.test.tsx:180-260`. The flow tests are in the new `context-recovery.test.tsx`; `OnboardingPage.test.tsx` was not modified |
| 19 | 3 implement | DONE | `lib/api/client.ts` (`clearHousehold`, `onContextForbidden`, household in dedupe key, no 503 retry), `errors.ts`, `context/tenant-context.tsx`, `components/providers/query-provider.tsx` |
| 19 | 4-5 | DONE | vitest, `tsc -b` and eslint pass; 48c1824, fix 44542b8 |
| 20 | 1 tests | DONE | `components/features/api-keys/__tests__/api-keys-section.test.tsx:60-141`, `create-api-key-dialog.test.tsx:86-252` (includes `TestKeyIsNotRetained` and the single-POST case), `lib/schemas/__tests__/api-key.schema.test.ts:8-35` |
| 20 | 3 implement | DONE | `types/models/api-key.ts`, `services/api/api-keys.ts`, `lib/schemas/api-key.schema.ts`, `lib/hooks/api/use-api-keys.ts` (`gcTime: 0`, `retry: false`), the two components, `pages/SettingsPage.tsx` |
| 20 | 4-5 | DONE | ffcf168 |
| 21 | 1 test | DONE | `tools/routing_test.sh` covers every listed assertion |
| 21 | 3 implement | DONE | `deploy/k8s/mcp-service.yaml` (1 replica, Recreate); `account-service.yaml` (2 replicas, RollingUpdate); `MaxOpenConns: 15`; startup probe on all 11 waiting services (`auth-service` does not wait); ingress on both hosts; `nginx.conf` `/mcp`; Compose; `.env.example`; `secrets.example.yaml`; both workflows; `verify.sh` 14; `build-mcp.sh`, `build-all.sh`, `test-all.sh` |
| 21 | 4 checks | DONE (partly rerun) | `routing_test.sh`: 333 passed, 0 failed. Compose and `kubectl` checks passed per the implementer report, not rerun. `verify_test.sh` not rerun |
| 21 | 5 commit | DONE | 064ad63 |
| 22 | 1 user doc | DONE | `docs/agent-access.md` covers all listed topics; one wrong button label (below) |
| 22 | 2 runbook | DONE | `docs/tasks/task-061-ai-agent-access/rollout.md`: query, six steps, rollback order, both latency measurements, agent scenarios |
| 22 | 3 architecture | DONE | `docs/architecture.md:38,77,80,362` |
| 22 | 4 greps | DONE | first grep empty; `ACCOUNT_BASE_URL` has three ruled hits |
| 22 | 5 commit | DONE | 15afbe5, fix 2afdc18 |

Step 2 of each of Tasks 15-21 (run the tests and see them fail) leaves no trace in history, so I could not verify it.

**Completion Rate:** 8/8 tasks (100%)
**Skipped without approval:** 0
**Partial implementations:** 0

## Skipped / Deferred Tasks

None. The minor deferrals recorded in progress.md for Tasks 15-22 are review findings, not omitted plan steps. The items deferred to Task 22 that I checked are done: the `services/mcp-service/README.md:7` wording, the shopping README variables and the preference 403/404 rows in the account-service `docs/rest.md`.

## Gaps

1. `docs/agent-access.md:8` says "Choose **Create key**", but the button that opens the form is "Create API key" (`frontend/src/components/features/api-keys/api-keys-section.tsx:143`); "Create key" is the submit button. Does not block the PR.
2. `docs/tasks/task-061-ai-agent-access/plan.md`: none of its step checkboxes is ticked (0 ticked). Completion is tracked in progress.md. Does not block the PR.

## Build & Test Results

| Area | Build | Tests | Notes |
|---|---|---|---|
| services/mcp-service | PASS | PASS | `GOWORK=off`, `-count=1`, without `-race` |
| deployment wiring | n/a | PASS | `tools/routing_test.sh`, 333/0 |
| frontend (targeted) | PASS (`tsc -b`) | PASS | 18 files, 216 tests; eslint 0 errors, 2 warnings in dashboard-designer files |

## Overall Assessment

- **Plan Adherence:** FULL (Tasks 15-22)
- **Recommendation:** READY_TO_MERGE for this shard, subject to the flagless `tools/verify.sh` run and the other shards

## Action Items

1. Optional: change "Create key" to "Create API key" at `docs/agent-access.md:8`.

---

<!-- audit-backend-a -->

# Backend Audit — shard A (shared, account-service, auth-service, mcp-service)

- **Range:** `main...HEAD` (7433c6f), changed non-test Go files
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-12-29
- **Build:** PASS
- **Tests:** 30 packages passed, 0 failed
- **Overall (rubric):** FAIL, caused only by SEC-03, which predates the branch
- **Branch verdict:** NEEDS-WORK, nothing blocks the PR (2 introduced checklist failures, both non-blocking)

## Build & Test Results

`GOWORK=off go build ./... && go test ./... -count=1` passed in shared/go/auth, shared/go/server, account-service, auth-service and mcp-service. shared/go/database fails setup under `GOWORK=off` on missing go.sum entries (its go.mod/go.sum are untouched by the branch); `go test ./shared/go/database/...` in workspace mode passes. tools/verify.sh, docker and kubectl were not run.

## Cross-service security checks (design review)

| Concern | Result | Evidence |
|---|---|---|
| Membership on every account-service route | PASS | services/account-service/cmd/api.go:36-50; identity routes listed in design 4.3; services/account-service/cmd/api_test.go walks the router |
| Client tenant/household headers | PASS | shared/go/auth/middleware.go:71 stores only the checker answer; agent tokens ignore headers (middleware.go:52-61). Header hints are verified in appcontext/context.go:37 and household/processor.go CreateAuthorized |
| Membership check scoping | PASS | services/account-service/internal/access/access.go:43, join requires membership tenant = household tenant |
| Internal endpoints reachable from outside | PASS | deploy/k8s/ingress.yaml routes only /api/v1/*, /mcp and / on both hosts; nginx.conf likewise. New internal routes guarded: access/resource.go:24, apikey/exchange.go:125 |
| Internal token comparison | PASS | shared/go/auth/internal_token.go:20, constant time, empty token rejects |
| Agent tokens on identity and auth-service routes | PASS | shared/go/auth/identity.go IdentityMiddleware; services/auth-service/internal/jwt/issuer.go:152 |
| Raw key, key hash and JWT in logs/errors/traces | PASS | authn/middleware.go:67 strips Authorization; apikey/provider.go:25 silences GORM; shared/go/server/middleware.go:31-34 logs method and path only; downstream errors keep no cause |
| Read-only keys | PASS | shared/go/auth/middleware.go:56-59 and services/mcp-service/internal/tools/call.go wrap |
| Tool arguments in downstream URL paths | PASS | IDs pass parseID (tools/args.go) and url.PathEscape |

Pre-existing, outside the checklist: services/account-service/internal/retention/resource.go:52 lets requests through when the token is empty (now unreachable because cmd/main.go requires the token); userlifecycle/resource.go:51 compares the token with `!=`.

## Domain and Sub-Domain Checklist Results

### services/auth-service/internal/apikey (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/auth-service/internal/apikey/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/auth-service/internal/apikey/model.go:62 |
| DOM-03 | Make function | PASS | services/auth-service/internal/apikey/entity.go:37 |
| DOM-04 | Transform function | PASS | services/auth-service/internal/apikey/rest.go:38 |
| DOM-05 | TransformSlice function | PASS | services/auth-service/internal/apikey/rest.go:54 |
| DOM-06 | Processor takes FieldLogger | PASS | services/auth-service/internal/apikey/processor.go:1 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/auth-service/internal/apikey/resource.go:24: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | FAIL | services/auth-service/internal/apikey/exchange.go:124: internal POST exchange uses router.Handle, not RegisterInputHandler (introduced; plain JSON body required by design 6.2) |
| DOM-09 | Transform errors handled | PASS | services/auth-service/internal/apikey/resource.go:24: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | FAIL | services/auth-service/internal/apikey/processor_test.go:28: setupTestDB never calls database.RegisterTenantCallbacks (introduced) |
| DOM-11 | Lazy providers | PASS | services/auth-service/internal/apikey/provider.go:14 |
| DOM-12 | No os.Getenv in handlers | PASS | services/auth-service/internal/apikey/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/auth-service/internal/apikey/resource.go:24 |
| DOM-14 | Handlers do not call providers | PASS | services/auth-service/internal/apikey/resource.go:24 |
| DOM-15 | No entity writes in handlers | PASS | services/auth-service/internal/apikey/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/auth-service/internal/apikey/administrator.go:10 |
| DOM-17 | Domain error to HTTP status | PASS | services/auth-service/internal/apikey/resource.go:24 |
| DOM-18 | JSON:API interface | PASS | services/auth-service/internal/apikey/rest.go:32 |
| DOM-19 | Flat request models | PASS | services/auth-service/internal/apikey/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/auth-service/internal/apikey/exchange_test.go:212 |

### services/auth-service/internal/user (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/auth-service/internal/user/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/auth-service/internal/user/model.go:33 |
| DOM-03 | Make function | PASS | services/auth-service/internal/user/entity.go:44 |
| DOM-04 | Transform function | PASS | services/auth-service/internal/user/rest.go:36 |
| DOM-05 | TransformSlice function | PASS | services/auth-service/internal/user/rest.go:71 |
| DOM-06 | Processor takes FieldLogger | PASS | services/auth-service/internal/user/processor.go:1 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/auth-service/internal/user/resource.go:24: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/auth-service/internal/user/resource.go:24 |
| DOM-09 | Transform errors handled | PASS | services/auth-service/internal/user/resource.go:24: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/auth-service/internal/user/resource_test.go:1 |
| DOM-11 | Lazy providers | PASS | services/auth-service/internal/user/provider.go:13 |
| DOM-12 | No os.Getenv in handlers | PASS | services/auth-service/internal/user/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/auth-service/internal/user/resource.go:24 |
| DOM-14 | Handlers do not call providers | PASS | services/auth-service/internal/user/resource.go:24 |
| DOM-15 | No entity writes in handlers | PASS | services/auth-service/internal/user/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/auth-service/internal/user/administrator.go:1 |
| DOM-17 | Domain error to HTTP status | PASS | services/auth-service/internal/user/resource.go:24 |
| DOM-18 | JSON:API interface | PASS | services/auth-service/internal/user/rest.go:24 |
| DOM-19 | Flat request models | PASS | services/auth-service/internal/user/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/auth-service/internal/user/resource_test.go:1 |

### services/account-service/internal/household (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/household/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/household/entity.go:27 |
| DOM-03 | Make function | PASS | services/account-service/internal/household/entity.go:42 |
| DOM-04 | Transform function | PASS | services/account-service/internal/household/rest.go:29 |
| DOM-05 | TransformSlice function | PASS | services/account-service/internal/household/rest.go:37 |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/household/processor.go:29 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/household/resource.go:38: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/account-service/internal/household/resource.go:38 |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/household/resource.go:38: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/household/processor_test.go:17 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/household/provider.go:11 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/household/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/household/resource.go:38 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/household/resource.go:38 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/household/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/household/administrator.go:1 |
| DOM-17 | Domain error to HTTP status | PASS | services/account-service/internal/household/resource.go:38 |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/household/rest.go:20 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/household/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/household/processor_test.go:17 |

### services/account-service/internal/membership (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/membership/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/membership/entity.go:24 |
| DOM-03 | Make function | PASS | services/account-service/internal/membership/entity.go:36 |
| DOM-04 | Transform function | PASS | services/account-service/internal/membership/rest.go:43 |
| DOM-05 | TransformSlice function | PASS | services/account-service/internal/membership/rest.go:54 |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/membership/processor.go:36 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/membership/resource.go:24: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/account-service/internal/membership/resource.go:24 |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/membership/resource.go:24: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/membership/processor_test.go:15 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/membership/provider.go:11 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/membership/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/membership/resource.go:24 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/membership/resource.go:24 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/membership/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/membership/administrator.go:1 |
| DOM-17 | Domain error to HTTP status | FAIL | services/account-service/internal/membership/resource.go:117: duplicate membership falls through to 500, not 409 (predates branch) |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/membership/rest.go:30 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/membership/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/membership/processor_test.go:15 |

### services/account-service/internal/invitation (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/invitation/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/invitation/entity.go:38 |
| DOM-03 | Make function | PASS | services/account-service/internal/invitation/entity.go:53 |
| DOM-04 | Transform function | PASS | services/account-service/internal/invitation/rest.go:47 |
| DOM-05 | TransformSlice function | PASS | services/account-service/internal/invitation/rest.go:61 |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/invitation/processor.go:42 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/invitation/resource.go:25: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | FAIL | services/account-service/internal/invitation/resource.go:38: bodyless accept/decline POST use RegisterHandler (predates branch) |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/invitation/resource.go:25: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/invitation/processor_test.go:20 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/invitation/provider.go:13 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/invitation/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/invitation/resource.go:25 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/invitation/resource.go:25 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/invitation/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/invitation/administrator.go:1 |
| DOM-17 | Domain error to HTTP status | PASS | services/account-service/internal/invitation/resource.go:25 |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/invitation/rest.go:30 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/invitation/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/invitation/processor_test.go:20 |

### services/account-service/internal/preference (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/preference/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/preference/entity.go:24 |
| DOM-03 | Make function | PASS | services/account-service/internal/preference/entity.go:36 |
| DOM-04 | Transform function | PASS | services/account-service/internal/preference/rest.go:25 |
| DOM-05 | TransformSlice function | PASS | services/account-service/internal/preference/rest.go:29 |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/preference/processor.go:25 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/preference/resource.go:23: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/account-service/internal/preference/resource.go:23 |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/preference/resource.go:23: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/preference/processor_test.go:16 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/preference/provider.go:25 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/preference/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/preference/resource.go:23 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/preference/resource.go:23 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/preference/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/preference/administrator.go:28 |
| DOM-17 | Domain error to HTTP status | PASS | services/account-service/internal/preference/resource.go:23 |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/preference/rest.go:20 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/preference/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/preference/processor_test.go:16 |

### services/account-service/internal/householdpreference (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/householdpreference/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/householdpreference/entity.go:25 |
| DOM-03 | Make function | PASS | services/account-service/internal/householdpreference/entity.go:38 |
| DOM-04 | Transform function | PASS | services/account-service/internal/householdpreference/rest.go:25 |
| DOM-05 | TransformSlice function | FAIL | services/account-service/internal/householdpreference/rest.go:25: only Transform, no TransformSlice (predates branch) |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/householdpreference/processor.go:20 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/householdpreference/resource.go:24: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | FAIL | services/account-service/internal/householdpreference/resource.go:25: kiosk-seeded PATCH uses RegisterHandler (predates branch) |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/householdpreference/resource.go:24: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/householdpreference/rest_test.go:29 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/householdpreference/provider.go:13 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/householdpreference/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/householdpreference/resource.go:24 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/householdpreference/resource.go:24 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/householdpreference/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/householdpreference/administrator.go:28 |
| DOM-17 | Domain error to HTTP status | PASS | services/account-service/internal/householdpreference/resource.go:24 |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/householdpreference/rest.go:17 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/householdpreference/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/householdpreference/rest_test.go:29 |

### services/account-service/internal/tenant (domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/account-service/internal/tenant/builder.go:1 |
| DOM-02 | ToEntity method | PASS | services/account-service/internal/tenant/entity.go:23 |
| DOM-03 | Make function | PASS | services/account-service/internal/tenant/entity.go:33 |
| DOM-04 | Transform function | PASS | services/account-service/internal/tenant/rest.go:24 |
| DOM-05 | TransformSlice function | PASS | services/account-service/internal/tenant/rest.go:28 |
| DOM-06 | Processor takes FieldLogger | PASS | services/account-service/internal/tenant/processor.go:20 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/account-service/internal/tenant/resource.go:32: NewProcessor calls pass d.Logger() |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/account-service/internal/tenant/resource.go:32 |
| DOM-09 | Transform errors handled | PASS | services/account-service/internal/tenant/resource.go:32: every Transform error checked |
| DOM-10 | Test DB has tenant callbacks | PASS | services/account-service/internal/tenant/processor_test.go:15 |
| DOM-11 | Lazy providers | PASS | services/account-service/internal/tenant/provider.go:12 |
| DOM-12 | No os.Getenv in handlers | PASS | services/account-service/internal/tenant/resource.go: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/account-service/internal/tenant/resource.go:32 |
| DOM-14 | Handlers do not call providers | PASS | services/account-service/internal/tenant/resource.go:32 |
| DOM-15 | No entity writes in handlers | PASS | services/account-service/internal/tenant/resource.go: no db.Create/Save/Delete match |
| DOM-16 | administrator.go for writes | PASS | services/account-service/internal/tenant/administrator.go:10 |
| DOM-17 | Domain error to HTTP status | PASS | services/account-service/internal/tenant/resource.go:32 |
| DOM-18 | JSON:API interface | PASS | services/account-service/internal/tenant/rest.go:18 |
| DOM-19 | Flat request models | PASS | services/account-service/internal/tenant/rest.go: no nested Data/Type/Attributes |
| DOM-20 | Table-driven tests | PASS | services/account-service/internal/tenant/processor_test.go:15 |

### services/account-service/internal/access (sub-domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| SUB-01 | Processor holds logic | PASS | services/account-service/internal/access/access.go:43 |
| SUB-02 | Writes through administrator | PASS | services/account-service/internal/access/resource.go: read only |
| SUB-03 | RegisterInputHandler for POST | PASS | services/account-service/internal/access/resource.go:23: GET only |
| SUB-04 | No manual JSON parsing | PASS | services/account-service/internal/access/resource.go: query parsing and response encoding only |

### services/account-service/internal/appcontext (sub-domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| SUB-01 | Processor holds logic | PASS | services/account-service/internal/appcontext/context.go:37 |
| SUB-02 | Writes through administrator | PASS | services/account-service/internal/appcontext/resource.go: writes go through preference processor |
| SUB-03 | RegisterInputHandler for POST | PASS | services/account-service/internal/appcontext/resource.go: GET only |
| SUB-04 | No manual JSON parsing | PASS | services/account-service/internal/appcontext/resource.go: no match |

### services/account-service/internal/retention (sub-domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| SUB-01 | Processor holds logic | PASS | services/account-service/internal/retention/processor.go:154 |
| SUB-02 | Writes through administrator | PASS | services/account-service/internal/retention/resource.go: no db writes |
| SUB-03 | RegisterInputHandler for POST | PASS | services/account-service/internal/retention/resource.go:36 |
| SUB-04 | No manual JSON parsing | PASS | services/account-service/internal/retention/resource.go: no match |

### services/account-service/internal/userlifecycle (sub-domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| SUB-01 | Processor holds logic | FAIL | services/account-service/internal/userlifecycle/resource.go:49: business logic in handler (predates branch) |
| SUB-02 | Writes through administrator | FAIL | services/account-service/internal/userlifecycle/resource.go:75: Delete in resource.go (predates branch) |
| SUB-03 | RegisterInputHandler for POST | PASS | services/account-service/internal/userlifecycle/resource.go:45: bodyless POST |
| SUB-04 | No manual JSON parsing | PASS | services/account-service/internal/userlifecycle/resource.go: no match |

### services/auth-service/internal/resource (sub-domain)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| SUB-01 | Processor holds logic | PASS | services/auth-service/internal/resource/resource.go:162: authflow processor |
| SUB-02 | Writes through administrator | PASS | services/auth-service/internal/resource/resource.go: no db writes |
| SUB-03 | RegisterInputHandler for POST | FAIL | services/auth-service/internal/resource/resource.go:33-34: bodyless refresh/logout POST use RegisterHandler (predates branch) |
| SUB-04 | No manual JSON parsing | PASS | services/auth-service/internal/resource/resource.go: encode only |

Support packages (checklist not applied): shared/go/{auth,database,server}; auth-service jwt, config, cmd; account-service config, cmd; mcp-service (all packages, no model.go or resource.go).

## Security Review

| ID | Status | Evidence |
|----|--------|----------|
| SEC-01 | PASS | shared/go/auth/auth.go:69; services/auth-service/internal/jwt/issuer.go:136-153; no ParseUnverified |
| SEC-02 | PASS | services/auth-service/internal/resource/resource.go:154-161: logout revokes only from validated claims and refuses agent tokens |
| SEC-03 | FAIL | services/auth-service/internal/resource/resource.go:230: sanitizeRedirect accepts /\host, which browsers read as protocol-relative (predates branch) |
| SEC-04 | PASS | deploy/compose/docker-compose.yml uses ${INTERNAL_SERVICE_TOKEN:?...}; deploy/k8s/secrets.example.yaml value empty; .env.example:41 empty |

SEC-03 exploitability is limited: the callback also needs a matching oauth_state cookie and a valid code.

## Known deferred minors

Reviewed against progress.md. None is judged blocking: the HTTPChecker and AssertRoutesGuarded items fail closed or are test-only, and the free-form role on PATCH /memberships grants no privilege.

## Summary

### Blocking (must fix)

- None.

### Non-Blocking (should fix)

Introduced by this branch:

- DOM-08: services/auth-service/internal/apikey/exchange.go:124 (design-mandated plain JSON internal route).
- DOM-10: services/auth-service/internal/apikey/processor_test.go:28 (add RegisterTenantCallbacks; api_keys has tenant_id and production registers the callbacks).

Predates the branch:

- services/account-service/internal/membership/resource.go:117: duplicate membership falls through to 500, not 409 (predates branch) [DOM-17]
- services/account-service/internal/invitation/resource.go:38: bodyless accept/decline POST use RegisterHandler (predates branch) [DOM-08]
- services/account-service/internal/householdpreference/rest.go:25: only Transform, no TransformSlice (predates branch) [DOM-05]
- services/account-service/internal/householdpreference/resource.go:25: kiosk-seeded PATCH uses RegisterHandler (predates branch) [DOM-08]
- services/account-service/internal/userlifecycle/resource.go:49: business logic in handler (predates branch) [SUB-01]
- services/account-service/internal/userlifecycle/resource.go:75: Delete in resource.go (predates branch) [SUB-02]
- services/auth-service/internal/resource/resource.go:33-34: bodyless refresh/logout POST use RegisterHandler (predates branch) [SUB-03]
- services/auth-service/internal/resource/resource.go:230: sanitizeRedirect accepts /\host, which browsers read as protocol-relative (predates branch) [SEC-03]

---

<!-- audit-backend-b -->

# Backend Audit — shard B

- **Service Path:** services/ except account-service, auth-service, mcp-service
- **Range:** main...HEAD (7433c6f)
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-12-29
- **Build:** PASS
- **Tests:** 79 packages passed, 0 failed
- **Overall:** NEEDS-WORK on the checklist (pre-existing items only). No finding introduced by this branch; nothing blocks the PR.

## Build & Test Results

`GOWORK=off go build ./... && go test ./... -count=1` per module. Packages ok: calendar 9, category 2, dashboard 4, package 5, productivity 8, recipe 14, shopping 4, sports 5, tracker 8, weather 7, workout 13. `tools/verify.sh` was not run here.

## Household isolation

No gap introduced by this branch was found.

| Area | Result | Evidence |
|---|---|---|
| Callback scope and opt-out | covered for query, update, delete | shared/go/database/household_callbacks.go:57-75 |
| Filter enabled in the four services | yes | services/recipe-service/cmd/main.go:38, services/shopping-service/cmd/main.go:28, services/productivity-service/cmd/main.go:31, services/package-service/cmd/main.go:30 |
| Public routes behind the membership middleware | all eleven services mount through cmd/api.go; only the calendar OAuth callback is public, as before | services/calendar-service/cmd/api.go:35-41 |
| Child tables without owner columns | loaded through the parent | services/shopping-service/internal/item/processor.go:28, services/recipe-service/internal/planitem/processor.go:160, services/recipe-service/internal/recipe/provider.go:233 |
| Table/join/Exec reads and writes in recipe | explicit tenant, and household where rows are household data | services/recipe-service/internal/ingredient/provider.go:99, :116, services/recipe-service/internal/recipe/provider.go:141, :209, services/recipe-service/internal/retention/handlers.go:54 |
| Tenant-wide ingredient merge and delete | tenant only, per design 5.3 | services/recipe-service/internal/ingredient/administrator.go:38, services/recipe-service/internal/ingredient/provider.go:135 |
| Save calls | each follows a filtered read, or runs in the poller with filters off | services/package-service/internal/tracking/processor.go (pollEntity), services/productivity-service/internal/task/administrator.go:56 |
| Snooze, dismissal, restoration parents | parent update or read is filtered and fails on 0 rows | services/productivity-service/internal/reminder/administrator.go (dismiss, snooze), task/processor.go (Restore) |
| Background jobs | carry no tenant, or opt out explicitly | services/package-service/internal/poller/poller.go:50, poller/cleanup.go:41, */internal/retention/handlers.go |
| Internal retention routes | outside the membership middleware by design, token guarded; empty token now stops the process | shared/go/retention/internal_http.go:21-49, shared/go/auth/internal_token.go:29 |

## Domain Checklist Results

Scope: packages with non-test domain changes. Other changed files are cmd wiring, config and tests.

### recipe-service/ingredient

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/recipe-service/internal/ingredient/builder.go:29 |
| DOM-02 | ToEntity() method | PASS | services/recipe-service/internal/ingredient/entity.go:50 |
| DOM-03 | Make(Entity) function | PASS | services/recipe-service/internal/ingredient/entity.go:70 |
| DOM-04 | Transform function | PASS | services/recipe-service/internal/ingredient/rest.go:181 |
| DOM-05 | TransformSlice function | PASS | services/recipe-service/internal/ingredient/rest.go:173 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/recipe-service/internal/ingredient/processor.go:30 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/recipe-service/internal/ingredient/resource.go:53 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/recipe-service/internal/ingredient/resource.go:32 |
| DOM-09 | Transform errors handled | PASS | services/recipe-service/internal/ingredient/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/recipe-service/internal/ingredient/processor_integration_test.go:25 |
| DOM-11 | Providers use lazy evaluation | PASS | services/recipe-service/internal/ingredient/provider.go:15 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/recipe-service/internal/ingredient: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/recipe-service/internal/ingredient/resource.go:53 |
| DOM-14 | Handlers do not call providers | PASS | services/recipe-service/internal/ingredient/resource.go:53 |
| DOM-15 | No direct entity writes in handlers | PASS | services/recipe-service/internal/ingredient: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | FAIL | services/recipe-service/internal/ingredient/provider.go:134 reassignCanonical is a write defined in provider.go; pre-existing (branch added the tenant argument) |
| DOM-17 | Domain error to HTTP status mapping | PASS | services/recipe-service/internal/ingredient/resource.go:180 |
| DOM-18 | JSON:API interface on REST models | PASS | services/recipe-service/internal/ingredient/rest.go:21 |
| DOM-19 | Flat request models | PASS | services/recipe-service/internal/ingredient/rest.go:93 |
| DOM-20 | Table-driven tests | PASS | services/recipe-service/internal/ingredient/builder_test.go:82 |

### recipe-service/normalization

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/recipe-service/internal/normalization/builder.go:28 |
| DOM-02 | ToEntity() method | PASS | services/recipe-service/internal/normalization/entity.go:32 |
| DOM-03 | Make(Entity) function | PASS | services/recipe-service/internal/normalization/entity.go:55 |
| DOM-04 | Transform function | PASS | services/recipe-service/internal/normalization/rest.go:45 |
| DOM-05 | TransformSlice function | PASS | services/recipe-service/internal/normalization/rest.go:79 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/recipe-service/internal/normalization/processor.go:35 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/recipe-service/internal/normalization/resource.go:45 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/recipe-service/internal/normalization/resource.go:23 |
| DOM-09 | Transform errors handled | PASS | services/recipe-service/internal/normalization/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/recipe-service/internal/normalization/processor_integration_test.go:27 |
| DOM-11 | Providers use lazy evaluation | PASS | services/recipe-service/internal/normalization/provider.go:11 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/recipe-service/internal/normalization: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/recipe-service/internal/normalization/resource.go:45 |
| DOM-14 | Handlers do not call providers | PASS | services/recipe-service/internal/normalization/resource.go:45 |
| DOM-15 | No direct entity writes in handlers | PASS | services/recipe-service/internal/normalization: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/recipe-service/internal/normalization/administrator.go:10 |
| DOM-17 | Domain error to HTTP status mapping | PASS | services/recipe-service/internal/normalization/resource.go:49 |
| DOM-18 | JSON:API interface on REST models | PASS | services/recipe-service/internal/normalization/rest.go:20 |
| DOM-19 | Flat request models | PASS | services/recipe-service/internal/normalization/rest.go:28 |
| DOM-20 | Table-driven tests | PASS | services/recipe-service/internal/normalization/processor_integration_test.go:36 |

### recipe-service/plan

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/recipe-service/internal/plan/builder.go:25 |
| DOM-02 | ToEntity() method | PASS | services/recipe-service/internal/plan/entity.go:42 |
| DOM-03 | Make(Entity) function | PASS | services/recipe-service/internal/plan/entity.go:28 |
| DOM-04 | Transform function | PASS | services/recipe-service/internal/plan/rest.go:60 |
| DOM-05 | TransformSlice function | PASS | services/recipe-service/internal/plan/rest.go:88 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/recipe-service/internal/plan/processor.go:37 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/recipe-service/internal/plan/resource.go:101 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/recipe-service/internal/plan/resource.go:76 |
| DOM-09 | Transform errors handled | PASS | services/recipe-service/internal/plan/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/recipe-service/internal/plan/processor_integration_test.go:34 |
| DOM-11 | Providers use lazy evaluation | PASS | services/recipe-service/internal/plan/provider.go:13 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/recipe-service/internal/plan: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | FAIL | services/recipe-service/internal/plan/resource.go:308 and :321 handler orchestrates Duplicate then CopyItems (cross-domain into planitem) and drops the copy error; pre-existing |
| DOM-14 | Handlers do not call providers | FAIL | services/recipe-service/internal/plan/resource.go:31 calls provider getByID; :55 queries GORM directly from resource.go; pre-existing (lines edited for context) |
| DOM-15 | No direct entity writes in handlers | PASS | services/recipe-service/internal/plan: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/recipe-service/internal/plan/administrator.go:10 |
| DOM-17 | Domain error to HTTP status mapping | FAIL | services/recipe-service/internal/plan/resource.go:361 every ConsolidateIngredients error returns 404; pre-existing |
| DOM-18 | JSON:API interface on REST models | PASS | services/recipe-service/internal/plan/rest.go:20 |
| DOM-19 | Flat request models | PASS | services/recipe-service/internal/plan/rest.go:97 |
| DOM-20 | Table-driven tests | PASS | services/recipe-service/internal/plan/builder_test.go:20 |

### recipe-service/planitem

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/recipe-service/internal/planitem/builder.go:31 |
| DOM-02 | ToEntity() method | PASS | services/recipe-service/internal/planitem/entity.go:46 |
| DOM-03 | Make(Entity) function | PASS | services/recipe-service/internal/planitem/entity.go:30 |
| DOM-04 | Transform function | FAIL | services/recipe-service/internal/planitem/resource.go:27 Transform is in resource.go, not rest.go (handlers live in rest.go:35); pre-existing |
| DOM-05 | TransformSlice function | FAIL | services/recipe-service/internal/planitem/resource.go:42 TransformSlice is in resource.go, not rest.go; pre-existing |
| DOM-06 | Processor accepts FieldLogger | PASS | services/recipe-service/internal/planitem/processor.go:24 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/recipe-service/internal/planitem/rest.go:67 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/recipe-service/internal/planitem/rest.go:172 |
| DOM-09 | Transform errors handled | PASS | services/recipe-service/internal/planitem/rest.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/recipe-service/internal/planitem/processor_integration_test.go:25 |
| DOM-11 | Providers use lazy evaluation | PASS | services/recipe-service/internal/planitem/provider.go:11 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/recipe-service/internal/planitem: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/recipe-service/internal/planitem/rest.go:67 |
| DOM-14 | Handlers do not call providers | PASS | services/recipe-service/internal/planitem/rest.go:67 |
| DOM-15 | No direct entity writes in handlers | PASS | services/recipe-service/internal/planitem: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/recipe-service/internal/planitem/administrator.go:10 |
| DOM-17 | Domain error to HTTP status mapping | FAIL | services/recipe-service/internal/planitem/rest.go:41 any GetPlan error returns 404, including database faults; pre-existing |
| DOM-18 | JSON:API interface on REST models | PASS | services/recipe-service/internal/planitem/resource.go:23 |
| DOM-19 | Flat request models | PASS | services/recipe-service/internal/planitem/resource.go:51 |
| DOM-20 | Table-driven tests | PASS | services/recipe-service/internal/planitem/builder_test.go:13 |

### recipe-service/recipe

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/recipe-service/internal/recipe/builder.go:32 |
| DOM-02 | ToEntity() method | PASS | services/recipe-service/internal/recipe/entity.go:50 |
| DOM-03 | Make(Entity) function | PASS | services/recipe-service/internal/recipe/entity.go:72 |
| DOM-04 | Transform function | PASS | services/recipe-service/internal/recipe/rest.go:94 |
| DOM-05 | TransformSlice function | PASS | services/recipe-service/internal/recipe/rest.go:111 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/recipe-service/internal/recipe/processor.go:58 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/recipe-service/internal/recipe/resource.go:50 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/recipe-service/internal/recipe/resource.go:30 |
| DOM-09 | Transform errors handled | PASS | services/recipe-service/internal/recipe/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/recipe-service/internal/recipe/processor_integration_test.go:28 |
| DOM-11 | Providers use lazy evaluation | PASS | services/recipe-service/internal/recipe/provider.go:14 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/recipe-service/internal/recipe: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/recipe-service/internal/recipe/resource.go:50 |
| DOM-14 | Handlers do not call providers | PASS | services/recipe-service/internal/recipe/resource.go:50 |
| DOM-15 | No direct entity writes in handlers | PASS | services/recipe-service/internal/recipe: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/recipe-service/internal/recipe/administrator.go:11 |
| DOM-17 | Domain error to HTTP status mapping | PASS | services/recipe-service/internal/recipe/resource.go:224 |
| DOM-18 | JSON:API interface on REST models | PASS | services/recipe-service/internal/recipe/rest.go:33 |
| DOM-19 | Flat request models | PASS | services/recipe-service/internal/recipe/rest.go:179 |
| DOM-20 | Table-driven tests | PASS | services/recipe-service/internal/recipe/builder_test.go:20 |

### shopping-service/item

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/shopping-service/internal/item/builder.go:37 |
| DOM-02 | ToEntity() method | PASS | services/shopping-service/internal/item/entity.go:36 |
| DOM-03 | Make(Entity) function | PASS | services/shopping-service/internal/item/entity.go:58 |
| DOM-04 | Transform function | PASS | services/shopping-service/internal/item/rest.go:115 |
| DOM-05 | TransformSlice function | PASS | services/shopping-service/internal/item/rest.go:167 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/shopping-service/internal/item/processor.go:21 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/shopping-service/internal/list/resource.go:71 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/shopping-service/internal/list/resource.go:45 |
| DOM-09 | Transform errors handled | PASS | services/shopping-service/internal/list/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/shopping-service/internal/item/processor_test.go:23 |
| DOM-11 | Providers use lazy evaluation | PASS | services/shopping-service/internal/item/provider.go:11 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/shopping-service/internal/item: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/shopping-service/internal/list/resource.go:328 |
| DOM-14 | Handlers do not call providers | PASS | services/shopping-service/internal/list/resource.go:71 |
| DOM-15 | No direct entity writes in handlers | PASS | services/shopping-service/internal/item: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/shopping-service/internal/item/administrator.go:10 |
| DOM-17 | Domain error to HTTP status mapping | PASS | services/shopping-service/internal/list/resource.go:338 |
| DOM-18 | JSON:API interface on REST models | PASS | services/shopping-service/internal/item/rest.go:29 |
| DOM-19 | Flat request models | PASS | services/shopping-service/internal/item/rest.go:58 |
| DOM-20 | Table-driven tests | PASS | services/shopping-service/internal/item/builder_test.go:19 |

### shopping-service/list

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| DOM-01 | builder.go exists | PASS | services/shopping-service/internal/list/builder.go:27 |
| DOM-02 | ToEntity() method | PASS | services/shopping-service/internal/list/entity.go:28 |
| DOM-03 | Make(Entity) function | PASS | services/shopping-service/internal/list/entity.go:42 |
| DOM-04 | Transform function | PASS | services/shopping-service/internal/list/rest.go:114 |
| DOM-05 | TransformSlice function | PASS | services/shopping-service/internal/list/rest.go:145 |
| DOM-06 | Processor accepts FieldLogger | PASS | services/shopping-service/internal/list/processor.go:34 |
| DOM-07 | Handlers pass d.Logger() | PASS | services/shopping-service/internal/list/resource.go:71 |
| DOM-08 | POST/PATCH use RegisterInputHandler | PASS | services/shopping-service/internal/list/resource.go:38 |
| DOM-09 | Transform errors handled | PASS | services/shopping-service/internal/list/resource.go: no discarded Transform error (grep) |
| DOM-10 | Test DB has tenant callbacks | PASS | services/shopping-service/internal/list/processor_test.go:29 |
| DOM-11 | Providers use lazy evaluation | PASS | services/shopping-service/internal/list/provider.go:11 |
| DOM-12 | No os.Getenv() in handlers | PASS | services/shopping-service/internal/list: no os.Getenv match |
| DOM-13 | No cross-domain logic in handlers | PASS | services/shopping-service/internal/list/resource.go:71 |
| DOM-14 | Handlers do not call providers | PASS | services/shopping-service/internal/list/resource.go:71 |
| DOM-15 | No direct entity writes in handlers | PASS | services/shopping-service/internal/list: no db.Create/Save/Delete in handlers (grep) |
| DOM-16 | administrator.go holds writes | PASS | services/shopping-service/internal/list/administrator.go:10 |
| DOM-17 | Domain error to HTTP status mapping | PASS | services/shopping-service/internal/list/resource.go:131 |
| DOM-18 | JSON:API interface on REST models | PASS | services/shopping-service/internal/list/rest.go:24 |
| DOM-19 | Flat request models | PASS | services/shopping-service/internal/list/rest.go:28 |
| DOM-20 | Table-driven tests | PASS | services/shopping-service/internal/list/builder_test.go:13 |

## Sub-Domain Checklist Results

No sub-domain package has non-test changes in this shard.

## Security Review

Not applicable: no auth-related service is in this shard (auth-service and shared/ are covered by another reviewer).

## Summary

### Blocking (must fix)

- None.

### Pre-existing checklist failures (not blocking this PR)

- DOM-16 recipe-service/ingredient: services/recipe-service/internal/ingredient/provider.go:134 reassignCanonical is a write defined in provider.go; pre-existing (branch added the tenant argument)
- DOM-13 recipe-service/plan: services/recipe-service/internal/plan/resource.go:308 and :321 handler orchestrates Duplicate then CopyItems (cross-domain into planitem) and drops the copy error; pre-existing
- DOM-14 recipe-service/plan: services/recipe-service/internal/plan/resource.go:31 calls provider getByID; :55 queries GORM directly from resource.go; pre-existing (lines edited for context)
- DOM-17 recipe-service/plan: services/recipe-service/internal/plan/resource.go:361 every ConsolidateIngredients error returns 404; pre-existing
- DOM-04 recipe-service/planitem: services/recipe-service/internal/planitem/resource.go:27 Transform is in resource.go, not rest.go (handlers live in rest.go:35); pre-existing
- DOM-05 recipe-service/planitem: services/recipe-service/internal/planitem/resource.go:42 TransformSlice is in resource.go, not rest.go; pre-existing
- DOM-17 recipe-service/planitem: services/recipe-service/internal/planitem/rest.go:41 any GetPlan error returns 404, including database faults; pre-existing

### Non-Blocking (should fix)

- services/shopping-service/internal/list/provider.go:33 getItemCounts uses Table().Scan(), which no callback covers. Safe today: list IDs come from filtered queries (list/processor.go:55-64, :102 after findList).
- services/recipe-service/internal/planner/provider.go:10 planner configs carry no owner columns. Writes follow a visible-recipe check (recipe/resource.go:202, :293); the read on a legacy foreign plan item is the Task 8 deferred minor, not blocking.
- No test fails if database.WithHouseholdFilter() is removed from a service database.Connect call (services/recipe-service/cmd/main.go:38). Task 8 deferred minor, not blocking.
- services/recipe-service/internal/ingredient/provider.go:22: manual tenant_id conditions are required (no-tenant context must not widen; db.Table is not filtered); not counted as a violation.
- A browser request naming a tenant but no household matches no household rows on read, yet create handlers still write a nil household_id (e.g. services/productivity-service/internal/task/resource.go:75). Pre-existing, not a cross-household leak.

---

<!-- audit-frontend -->

# Frontend Audit — task-061-ai-agent-access

- **Audit Scope:** `git diff main...HEAD -- frontend/` (23 files, HEAD 7433c6f)
- **Guidelines Source:** frontend-dev-guidelines skill
- **Date:** 2026-12-29
- **Build:** `npx tsc -b` PASS; `npm run build` not run (left to `tools/verify.sh`)
- **Tests:** targeted run, 165 passed, 0 failed (12 files); full suite not run (left to `tools/verify.sh`)
- **Overall:** NEEDS-WORK (one non-blocking FAIL; nothing blocks the PR). Valid only if `tools/verify.sh` exits 0.

## Build & Test Results

- `npx tsc -b`: no errors.
- `npm test -- --run src/components/features/api-keys src/context src/lib/api src/lib/schemas/__tests__/api-key src/pages/__tests__/SettingsPage src/services/api/__tests__`: `Test Files 12 passed (12)`, `Tests 165 passed (165)`.

## File Inventory

All paths are under `frontend/src/`.

- Page: `pages/SettingsPage.tsx`
- Component: `components/features/api-keys/api-keys-section.tsx`, `components/features/api-keys/create-api-key-dialog.tsx`, `components/providers/query-provider.tsx`
- Hook: `lib/hooks/api/use-api-keys.ts`
- Service: `services/api/api-keys.ts`, `services/api/index.ts`
- Schema: `lib/schemas/api-key.schema.ts`
- Type: `types/models/api-key.ts`
- Other: `context/tenant-context.tsx`, `lib/api/client.ts`, `lib/api/errors.ts`
- Tests: the other 11 changed files (`__tests__/`)

## Anti-Pattern Checklist

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-01 | No `any` type | PASS | grep for `: any` / `as any` over all changed files: no matches |
| FE-02 | No manual class concatenation | PASS | no `className={` concatenation; changed `className` values in `api-keys-section.tsx` and `create-api-key-dialog.tsx` are literals |
| FE-03 | No direct API client in components | PASS | `api-keys-section.tsx:3-4` and `create-api-key-dialog.tsx:4-7` import hooks, not `@/lib/api/client` |
| FE-04 | No inline Zod schemas | PASS | `create-api-key-dialog.tsx:80` uses the schema from `lib/schemas/api-key.schema.ts:3` |
| FE-05 | No spinners for content | PASS | only `animate-spin` is on the submit button, `create-api-key-dialog.tsx:255`; list loading uses Skeleton, `api-keys-section.tsx:93-94` |
| FE-06 | No hardcoded colors | PASS | only semantic classes, e.g. `bg-muted`, `text-muted-foreground` in the two new components |
| FE-07 | No state mutation | PASS | no `push`/`splice`/`sort` in changed source |
| FE-08 | No default exports | PASS | `api-keys-section.tsx:76` and `CreateApiKeyDialog` are named exports |
| FE-09 | Tenant guard in hooks | PASS | `use-api-keys.ts` is user-scoped by design (comment above the key factory, plan Task 20 Step 3); backend lists by `user_id` only (`services/auth-service/internal/apikey/provider.go:30`). `use-households.ts` (unchanged) guards on tenant |
| FE-10 | Tenant ID in query keys | PASS | `use-api-keys.ts:12-13`; keys span tenants, so the list is not tenant-scoped |
| FE-11 | `createErrorFromUnknown` in catches | PASS | `use-api-keys.ts:50-51` goes through `getErrorMessage` (`errors.ts` wrapper of `createErrorFromUnknown`) and toasts. `create-api-key-dialog.tsx:109-112` reads the already transformed `AppError` through type guards and shows error state, as Task 20's ruling allows. `create-api-key-dialog.tsx:42` shows a copy-failed state. `client.ts:166` swallows the recovery handler's failure by design (stated in the comment above `notifyContextForbidden`; a later denial reruns it) |

## Architecture Checklist

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-12 | JSON:API model shape | PASS | `types/models/api-key.ts:16-20` (`id`, `type`, `attributes`) |
| FE-13 | Service pattern | PASS | `services/api/api-keys.ts` uses the direct-client pattern; identity-only routes, so no tenant parameter |
| FE-14 | Key factory `as const` | PASS | `use-api-keys.ts:12-13` |
| FE-15 | `react-hook-form` + `zodResolver` | PASS | `create-api-key-dialog.tsx:79-80` |
| FE-16 | Schema with inferred type | PASS | `api-key.schema.ts:3`, `:14` |

## Styling Checklist

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-19 | `cursor-pointer` on interactive elements | PASS | all triggers are shared primitives: `components/ui/button.tsx:9`, `components/ui/select.tsx:42` and `:118`, `components/ui/radio-group.tsx` (label and input) |

## Testing Checklist

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-17 | Tests for changed components | PASS | `api-keys/__tests__/api-keys-section.test.tsx`, `create-api-key-dialog.test.tsx`, `context/__tests__/context-recovery.test.tsx`, `pages/__tests__/SettingsPage.test.tsx` |
| FE-18 | Mocks updated | PASS | no `__mocks__/` directory; inline mock carries the new client methods, `context/__tests__/tenant-context.test.tsx:19-21` |

## Other Guideline Rules

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| CASE | Title case for button labels and dialog titles (`patterns-components.md`, "Text Casing Rules") | FAIL (introduced, non-blocking) | `create-api-key-dialog.tsx:123` ("Create API key", "API key created"), `:129`, `:132`, `:256` ("Create key"); `api-keys-section.tsx:154`, `:156` |

## Summary

### Blocking (must fix)

- None.

### Non-Blocking (should fix)

- CASE: sentence-case labels in the new API keys UI. The app already mixes both styles (for example "Delete dashboard?"), and the tests match the current strings, so a fix must update them too.

### Deferred minors (Tasks 19 and 20 in `progress.md`)

None is judged blocking. The guideline checklist does not fail on any of them.

### Predates this branch (not blocking)

- No pre-existing violation is raised.

---

<!-- audit-fix1 -->

# Audit: branch-end fix round 1 (7433c6f..e8ffe11)

Verdict: APPROVED_WITH_FINDINGS (0 blocking, 3 non-blocking)

Brief: `.superpowers/sdd/plan/branch-end-fix1-brief.md`. Paths are repo-relative;
`P` = `services/account-service/internal/preference`.

## Items

1. Empty theme: ADDRESSED.
   - `P/processor.go:63-67` returns `ErrThemeRequired` before the household check and before `updateOwn` (`:83`).
   - `P/resource.go:65-66` maps it to 400.
   - 404 before 400: `getOwn` at `P/processor.go:59` runs first; the case "empty theme on another user's row" asserts 404.
   - `P/resource_test.go` has four new cases; status, stored theme and active household are asserted, including with a valid household by attribute and by relationship.
   - No fixed theme list. `services/account-service/docs/rest.md:423` documents the 400.
   - RED output is the implementer's claim; I did not revert the fix to rerun it. The code path supports it (`updateOwn` would write `""`, then `Make` fails at `P/builder.go:69`).
2. Formatting: ADDRESSED.
   - `golangci-lint-v2.14.0 fmt --diff` over every Go file in `main...HEAD`, per module (17 modules): rc 0 and no diff in each.
   - Behavior: the four reformatted test files are identical before and after once whitespace and trailing commas are removed.
3. DOM-10: ADDRESSED. `services/auth-service/internal/apikey/processor_test.go:42-43` calls `RegisterTenantCallbacks`, as `shared/go/database/database.go:108` does; tests pass.
4. agent-access.md: ADDRESSED. `docs/agent-access.md:8` matches `frontend/src/components/features/api-keys/api-keys-section.tsx:143`.
5. rollout.md: ADDRESSED. The text says run once before the merge. The snippet was extracted and run under bash and zsh with a stub `kubectl` and a temporary `HOME`: the second run refused and left the file byte-identical in both.

## Other paths that could store an empty theme

- HTTP: `PATCH /preferences/{id}` is the only route that takes a theme. `create` writes `"light"` (`P/administrator.go:16`); `SetActiveHousehold` and `ClearActiveHousehold` re-save the stored theme.
- In-process: see finding 2.

## Non-blocking findings

1. `docs/tasks/task-061-ai-agent-access/rollout.md:61-64`: if `kubectl` fails on the first run, the redirection still leaves an empty file (size 0 in both shells), the snippet exits 0, and the next run refuses to overwrite it. The 14-line check catches it, and `:54` says to delete and rerun, so recovery is documented.
2. `P/processor.go:89`: `UpdateTheme` still writes `""` and only then fails in `Make`. No production caller exists (only `P/processor_test.go:108`), so nothing reaches it today.
3. A preference row already stored with an empty theme stays unreadable through `GET` and `/contexts/current` (`Make` fails); this fix only prevents new ones. A `PATCH` with a non-empty theme repairs it, since `Update` does not build a Model from the old row (`P/processor.go:59`). Whether any such row exists was not checked.

## Commits and tests

- Two commits with the requested subjects. `progress.md` and `audit*` files are not in them.
- `GOWORK=off go build ./...` and `go test -count=1 ./...` pass in account-service, auth-service and mcp-service; `go test ./...` passes in `shared/go/auth`.

## Not evaluable

- None within scope. `tools/verify.sh`, docker and kubectl were excluded by instruction.
