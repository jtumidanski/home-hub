# AI Agent Access — Implementation Context

Companion to [`plan.md`](plan.md). It records what was read from source during planning, so implementers do not need to rediscover it.

## Task dependencies

```
1 → 2 → 3 → 4 → 5 → 6
    2 → 7 → 8 → 9
        8 → 10, 11, 12        (12 last: it deletes LegacyMiddleware)
    2 → 13 → 14 → 15 → 16 → 17 → 18
    4, 13 → 19 → 20
all → 21 → 22
```

Tasks 10 and 11 touch different modules and could run in parallel. Task 12 needs every other service migrated first.

## Planning decisions

| Decision | Reason |
|---|---|
| The old middleware is renamed `LegacyMiddleware`, and the new one takes the final name | Every module builds after every task, and each call site is edited into its final form once |
| `internal/access` is a new leaf package in `account-service` | `membership` imports `preference`, so `preference` cannot import `membership`. This is a small deviation from §4.2, which put the check in the membership processor. The endpoint, the middleware and the handlers still share one implementation |
| Route registration moves from `cmd/main.go` to `mountAPI` in `cmd/api.go` | §11 asks for tests on each service's real router. `authtest.AssertRoutesGuarded` walks it, so a route added later is covered automatically |
| `shared/go/auth` gains a direct dependency on `gorilla/mux` | `WithReadOnlyRoute` needs the matched template. All services already use mux v1.8.1 |
| Household callback tests use GORM's own `DummyDialector` | No new dependency in `shared/go/database`, and so no `go.sum` changes in 13 services |
| MCP results are JSON text without structured content | The SDK would otherwise send every payload twice, against a 25,000-token client limit |
| A no-membership context request ignores the tenant hint entirely | §4.3 allows hints only when they match a membership. Onboarding sends no tenant header at that point |

## Where things are

**Shared**
- `shared/go/auth/auth.go`: `Validator`, `Claims`, header fallback. No tests existed.
- `shared/go/database/tenant_callbacks.go`: reflection cache; it sees only top-level fields, so structs that embed an entity rely on `Statement.Model`.
- `shared/go/server/server.go`: fixed 15 s write timeout. `middleware.go` accepts an inbound `X-Request-ID` and stores it as log field `request_id`.
- `shared/go/retention/internal_http.go`: allows an empty token, which stays as is. Run listing defaults to 20 rows and caps at 100.

**account-service**
- Import graph: `membership → preference`; `household → membership`; `invitation → household, membership, preference`; `retention → membership`; `appcontext → all`.
- `/internal` already hosts retention and `/internal/users/{id}/deleted`.
- `appcontext.Resolve` returns an error (a 500) for a nil tenant with no memberships. Onboarding depends on that response.
- `household.CreateWithOwner` and `invitation.Accept` are not transactional today.
- With mux 1.8.1, a method mismatch on the first subrouter falls through to the second. That is what makes the split paths work.

**recipe-service**
- `plan/resource.go` `GetPlan` and `RecipeExists` use `db` without the request context, so no tenant filter applies at all today.
- `ingredient/provider.go` and `administrator.go` use `db.Table("recipe_ingredients")`, which bypasses callbacks. The table has both `tenant_id` and `household_id`.
- `ingredient.Delete` logs and ignores failures when clearing references.
- Old plans that reference another household's recipe will show it as deleted. This follows from D1.

**Service config**

| State today | Services |
|---|---|
| Has `AccountServiceURL` and `InternalToken` | recipe, dashboard, productivity, package, calendar |
| Uses `AccountBaseURL` / `ACCOUNT_BASE_URL` | tracker, workout |
| Has neither | shopping, category, weather, sports, auth |
| Has `InternalToken` only | account |

**auth-service**
- `ExtractClaimsFromCookie` is the only cookie check, used by `internal/user` and `internal/resource`.
- It has its own `Claims` struct, separate from `shared/go/auth`. Task 14 has a test that keeps them compatible.

## REST behavior the MCP tools depend on

- Every PATCH body needs `data.id`. POST bodies do not.
- Action endpoints (archive, unarchive, uncheck-all, renormalize) need a JSON:API body with a type. Plan lock and unlock take none.
- Page sizes over the maximum fall back to the default without an error. Maximums: ingredients 200; recipes, plans and ingredient recipes 100. Shopping lists are not paged.

| Endpoint | Absent, null or empty fields |
|---|---|
| `PATCH /recipes/{id}` | Absent or `""` means unchanged. `tags` is ignored when `source` is sent. `plannerConfig` is replaced whole |
| `PATCH /ingredients/{id}` | Absent or null means unchanged. `categoryId: ""` clears it. `displayName` and `unitFamily` cannot be cleared |
| `PATCH /categories/{id}` | Empty `name` means unchanged |
| `PATCH` plan item, shopping item | Null means unchanged. Renaming a shopping item re-categorizes it |
| `POST /ingredients/bulk-categorize` | 204 with no counts; unknown IDs are ignored |
| `DELETE /recipes/{id}` | 204 even when the recipe does not exist |

## MCP SDK behavior, checked against v1.9.1

- A `uuid.UUID` input field produces a 16-integer array schema, and the SDK then rejects normal ID strings. Use `string`.
- Unknown arguments are rejected by the generated schema before the handler runs.
- An unknown tool returns JSON-RPC error `-32602`.
- A handler error becomes `isError: true` with the error text.
- With an `any` output type, returning a `CallToolResult` and a nil output adds no structured content.
- Values set on the HTTP request context reach tool handlers in stateless mode.
- `DestructiveHint` defaults to true when unset.
- `jsonschema` tags carry only descriptions, so enums are validated in handlers.

## Frontend

- `api/client.ts` drops error codes today and keys its cache by tenant only.
- Both the client (3 retries on 5xx) and React Query retry GETs.
- `tenant-context.tsx` sets API headers during render and has no branch for a missing household.

## Still open, for the user

- `rollout.md` step 1 is a production query, and `INTERNAL_SERVICE_TOKEN` must be set in the cluster secret before deployment.
- Latency targets and the live Claude Code check can only be verified in the cluster.
