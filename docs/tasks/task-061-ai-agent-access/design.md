# AI Agent Access — Design

Version: v1
Status: Draft
Created: 2026-12-29
PRD: [`prd.md`](prd.md)

---

## 1. Summary

The work has three parts, and they ship in this order:

1. **Authorization foundation.** `shared/go/auth` checks live membership through `account-service` on every request. `account-service` handlers get the missing checks. Household-owned rows are filtered by household as well as tenant.
2. **API keys.** `auth-service` stores keys and exchanges a valid one for a 60-second agent JWT.
3. **MCP server.** A stateless `mcp-service` authenticates each HTTP request through the exchange, then calls the existing REST APIs with that JWT.

```
Claude Code ── Bearer hh_… ──> ingress /mcp ──> mcp-service
                                                  │ 1. POST /internal/api-keys/exchange
                                                  ├──────────────> auth-service ── membership check ──┐
                                                  │ <── agent JWT (≤60 s)                             │
                                                  │ 2. REST call, access_token cookie = agent JWT     v
                                                  └──> recipe / category / shopping ── check ──> account-service
Browser ── session cookie + X-Tenant/X-Household ──> any service ── check ──────────────────────> account-service
```

### Items to confirm when reading this document

The source review found cases the PRD does not fully cover. The design takes these positions:

| # | Decision | Consequence |
|---|---|---|
| D1 | Recipes, meal plans, shopping lists, tasks, reminders and packages become visible only in the household that owns them (section 5). Today several are filtered only by tenant. | Someone who uses two households in one tenant stops seeing both households' rows mixed together. No data is moved or deleted. |
| D2 | `POST /households` and `GET /tenants/{id}` join the identity-only routes, and their handlers do the verification (section 4.3). | Needed for onboarding: a tenant's creator has no membership yet, so PRD rule 4.6.2 would return 403 before the exception in rule 4.6.11 could run. |
| D3 | "Only an owner may grant `owner`" also applies to `PATCH /memberships/{id}` and `POST /invitations`. | Otherwise an admin could bypass the rule on `POST /memberships`. |
| D4 | Services refuse to start without `INTERNAL_SERVICE_TOKEN`. | Local `.env` files need a value. |

## 2. Findings that shaped the design

| Finding | Source | Effect |
|---|---|---|
| Nil-claim JWTs fall back to unverified headers | `shared/go/auth/auth.go` | Section 4 |
| The tenant GORM callback filters `tenant_id` only. Shopping list and plan list/get queries have no household condition | `shared/go/database/tenant_callbacks.go`, `list/provider.go`, `plan/provider.go` | A verified household header alone does not confine a request to that household. Section 5 |
| Shopping items and plan items have no `tenant_id`. Update, check and delete load them by ID alone, and the plan-item update ignores the plan ID | `item/processor.go`, `planitem/processor.go` | A caller can pair their own list or plan with another tenant's item ID. Section 5.3 |
| Ingredient merge and delete update `recipe_ingredients` through `db.Table(...)`, which bypasses the tenant callback | `ingredient/provider.go`, `ingredient/administrator.go` | Cross-tenant writes are possible. Section 5.3 |
| Merging an ingredient into itself deletes it. The target is not checked for existence, and the steps are not in one transaction | `ingredient/resource.go` `reassignHandler` | Fix in the service, not only in the tool |
| Outbound service clients already forward the `access_token` cookie | `categoryclient`, `recipeclient` | The agent JWT travels in the same cookie, so PRD 4.3.4 needs no client change |
| Only `dashboard-service` has `INTERNAL_SERVICE_TOKEN` in k8s. `account-service` does not | `deploy/k8s/` | Section 9 |
| `account.memberships.tenant_id` was written from an unverified header | `membership/resource.go` | The check must also join `households`. Section 4.2 |
| No service other than `account-service` takes a household ID from a path, query or body | Audit in section 5.1 | Rule 4.6.1 needs no further per-handler work |
| `skipTenantHeaders` is declared in the frontend client but never used | `frontend/src/lib/api/client.ts` | Section 8.3 |

## 3. Approaches considered

### 3.1 Where membership is enforced

| Option | For | Against |
|---|---|---|
| **A. Shared middleware calls `account-service` per request (chosen)** | One enforcement point. Removal applies on the next request. No service reads another's tables | Adds a network hop and makes `account-service` a dependency |
| B. Put memberships in the JWT | No extra call | Stale for up to 15 minutes, which fails rule 4.6.5 |
| C. Check at the ingress through `auth_request` | Services stay unchanged | Service-to-service calls bypass it, Compose and k8s need separate implementations, and identity-only rules move into nginx |
| D. Each service queries `account.memberships` | Fast | Breaks service boundaries |

Positive results are never cached or shared between requests.

### 3.2 How `mcp-service` acts for a user

| Option | For | Against |
|---|---|---|
| **A. Exchange the key for a short-lived JWT (chosen)** | Downstream services validate one token type. The API key stops at `mcp-service` | One extra internal call per MCP request |
| B. Accept API keys in the shared middleware | No exchange | Exposes keys on the public API, which the PRD rules out |
| C. Internal token plus "act as" headers | Simple | Anyone holding the internal token could impersonate any user |

### 3.3 MCP library and session model

| Option | For | Against |
|---|---|---|
| **A. Official `github.com/modelcontextprotocol/go-sdk`, stateless (chosen)** | Maintained by the protocol project. Provides typed tools, schema inference, annotations, and stateless Streamable HTTP | A new dependency |
| B. `mark3labs/mcp-go` | Established | Third-party, with no advantage here |
| C. Hand-written JSON-RPC | No dependency | We would own protocol version negotiation |

v1.9.1 was the latest release when this was written. Its API was inspected directly: `StreamableHTTPOptions` has `Stateless` and `JSONResponse`, and stateless connections use the HTTP request's context.

Stateless mode fits because no tool needs server-initiated messages. It also means there is no session that could outlive a revoked key. `GET` and `DELETE` on `/mcp` return 405, which the SDK does in this mode.

### 3.4 Where the rate limit lives

| Option | For | Against |
|---|---|---|
| **A. In memory, one `mcp-service` replica (chosen)** | Exact and simple, with no new infrastructure | Resets on restart, and the service cannot scale out unchanged |
| B. Counter in PostgreSQL through `auth-service` | Works across replicas | A write per tool call, for a household-scale workload |
| C. Add Redis | Standard | A new stateful dependency for one counter |

The limiter sits behind an interface so B can replace it if a second replica is ever needed.

### 3.5 How household isolation is applied

| Option | For | Against |
|---|---|---|
| **A. Opt-in GORM callback, plus explicit fixes for raw queries (chosen)** | New queries are safe by default | Tenant-wide operations must opt out explicitly |
| B. Add `household_id` to every query by hand | Explicit | Dozens of call sites, and one omission is a leak |
| C. Always on in the shared callback | Uniform | Breaks `account-service`, where memberships are legitimately read across households |

## 4. Membership enforcement

### 4.1 Shared middleware (`shared/go/auth`)

```go
type Access struct {
    Allowed     bool
    TenantID    uuid.UUID
    HouseholdID uuid.UUID
    Role        string
}

type MembershipChecker interface {
    // Either ID may be uuid.Nil, but not both.
    Check(ctx context.Context, userID, tenantID, householdID uuid.UUID) (Access, error)
}

func Middleware(l *logrus.Logger, v *Validator, mc MembershipChecker, opts ...Option) func(http.Handler) http.Handler
func IdentityMiddleware(l *logrus.Logger, v *Validator) func(http.Handler) http.Handler
func RequireInternalToken(token string) func(http.Handler) http.Handler
```

The checker is a required argument, so a service cannot compile without choosing one.

`Middleware` does the following:

1. Validate the `access_token` cookie. Failure returns 401.
2. Select the context:
   - **Agent JWT:** tenant and household come from the claims, and headers are ignored. A missing tenant, household, key ID or valid access level returns 401.
   - **Browser JWT:** use the claims when set, otherwise the headers. A malformed UUID returns 403.
3. If neither ID is present, return 403 without calling the checker.
4. Call the checker. An error returns 503, and `Allowed == false` returns 403.
5. Store the tenant context built from the checker's answer, not from the request.

A household sent without a tenant is accepted, and the tenant comes from the check. A `read` agent JWT using a method other than `GET` or `HEAD` returns 403. `WithReadOnlyRoute(method, pathTemplate)` exempts `POST /recipes/parse`, the only read tool backed by a POST. This is a second barrier behind the check in `mcp-service`.

The 403 and 503 bodies are JSON:API errors with codes `context_forbidden` and `membership_unavailable`. They are the same for unknown and forbidden IDs. The middleware logs the reason, user ID and requested IDs.

### 4.2 The check

`GET /internal/memberships/check?user_id=&tenant_id=&household_id=`, with `Authorization: Bearer <internal token>`:

```json
{ "allowed": true, "tenant_id": "<uuid>", "household_id": "<uuid or null>", "role": "owner" }
```

- A denial is `200` with `allowed: false`, so it cannot be confused with a routing or deployment fault. Any status other than 200 becomes 503 for the caller.
- **Household given:** a membership for (household, user) must exist, joined to `households`. The household's tenant must equal the membership's tenant and the named tenant, if one was given.
- **Tenant only:** the same join must find at least one membership in that tenant. `role` is empty.
- The unique index `idx_household_user` already serves the household lookup.

The HTTP client lives in `shared/go/auth` and uses a pooled transport. Each attempt times out after 500 ms. It retries once, only on a connection error, with a one-second overall limit.

`account-service` passes `Middleware` a local checker backed by its membership processor. The endpoint uses the same processor method.

### 4.3 Identity-only routes

`account-service` mounts two subrouters under `/api/v1`. The identity subrouter is registered first, following the pattern `calendar-service` uses for its public routes. Each affected domain exports `InitializeIdentityRoutes` beside `InitializeRoutes`.

| Identity route | How the handler treats tenant and household |
|---|---|
| `GET /contexts/current` | Headers are hints, used only if they match a membership |
| `POST /tenants` | Ignores them |
| `GET /invitations/mine`, accept, decline | Ignores them |
| `POST /households` | Reads the tenant header, then requires owner or eligible creator |
| `GET /tenants/{id}` | Ignores them, then requires member or creator |

`IdentityMiddleware` stores a tenant context with a nil tenant and household. A handler that forgets to verify therefore matches no tenant-scoped rows. `auth.RequestedContext(r)` returns the raw header values and is documented as unverified. After verification, a handler installs the real tenant context before calling its processor.

A path-string allowlist inside the middleware was rejected because a renamed route could silently change its protection. Rejected agent JWTs: `IdentityMiddleware` returns 403 for them, since no tool needs these routes.

### 4.4 `account-service` changes

Path IDs the caller has no membership for return 404. Filters and body IDs return 403. A member with too low a role gets 403.

| Rule | Change |
|---|---|
| 10 | `membership.CreateAuthorized`: the caller must be owner or admin of the target household, and only an owner may grant `owner`. The tenant is taken from the household. D3 extends the owner rule to role updates and invitations |
| 11 | `household.CreateAuthorized`: the caller must be an owner in the tenant, or its creator while it has no households. The tenant row is locked, and household and membership are created in one transaction |
| 12 | Add `tenants.created_by_user_id`. `GET /tenants/{id}` returns 404 unless the caller is a member or the creator |
| 13, 14 | Household list joins the caller's memberships. Household get, members, and the membership and invitation filters require membership |
| 15 | `PATCH /households/{id}` requires owner or admin |
| 16 | Preference updates match on `id` and `user_id`, otherwise 404. A new active household must be one of the caller's in the current tenant. All fields are validated before any is written |
| 17 | Household policy routes check membership in the addressed household before the role check. `GET /retention-runs` is limited to the active household and the caller's own user scope |
| 18 | See below |

**Context resolution.** Load memberships first, in creation order. Use the hinted tenant if the user belongs to it, otherwise the first membership's tenant. Use the saved active household only if it is among the user's memberships in that tenant, otherwise pick the first and save it. The response for a user with no memberships is unchanged, because onboarding depends on it.

**Preferences.** `FindOrCreate` currently looks up by user alone when tenant filtering is off, although rows are unique per tenant and user. It must look up by both. Otherwise a user who moves to another tenant receives a preference that later tenant-scoped updates cannot find.

**Invitations.** `Accept` currently reads the user's tenant from the header for its cross-tenant check. It will use the user's actual memberships instead.

## 5. Household isolation in the other services

### 5.1 Audit result

| Service | Household-owned data | Current state | Action |
|---|---|---|---|
| recipe | recipes, recipe ingredients, plans, images | Only images are fully scoped | Enable the callback and fix raw queries |
| shopping | lists, wish list | Wish list is scoped, lists are not | Enable the callback |
| productivity | tasks, reminders, and their actions | Tenant only | Enable the callback |
| package | packages | Lists are scoped, by-ID access is not | Enable the callback |
| dashboard, weather | dashboards; locations, forecasts | Explicitly scoped | None |
| calendar | connections, sources, events | Lists use household; mutations check the connection owner | None |
| category | none (tenant-wide) | Tenant scoped | None |
| tracker, workout | none (per user) | Tenant scoped; some by-ID paths do not check the user | Out of scope, see section 12 |
| sports | none (global) | Not applicable | None |

### 5.2 The callback

`database.WithHouseholdFilter()` is a new `Connect` option. For query, update and delete, it adds `household_id = ?` when the entity has a `HouseholdId` field and the context has a tenant. The column is qualified with the current table, because several recipe queries use joins.

- `database.WithoutHouseholdFilter(ctx)` opts out. `WithoutTenantFilter` skips both filters, so existing pollers and reapers behave as before.
- Contexts without a tenant, such as background jobs, are unaffected.
- A tenant-only request matches no household-owned rows.

### 5.3 Explicit fixes

GORM callbacks do not cover `db.Table` queries or child tables without owner columns:

- **Shopping items:** update, delete and check use the existing `GetByIDInList`.
- **Plan items:** update and remove look up by item ID and plan ID. Adding an item requires a recipe visible to the caller.
- **Resolve recipe ingredient:** the row must belong to the recipe in the path, and the canonical ingredient to the caller's tenant.
- **Recipe tags** (`getAllTags`) and **ingredient recipes** (`getIngredientRecipes`): filter by tenant and household.
- **Ingredient usage counts, merge and delete:** filter by tenant but **not** household. Ingredients are tenant-wide, so a merge must update every household's recipes. Filtering by household here would leave other households pointing at a deleted ingredient.
- **Merge:** reject equal IDs with 400. Return 404 if either ingredient is outside the tenant. Reassign and delete in one transaction.
- **Alias removal:** the alias must belong to the ingredient in the path.

## 6. API keys in `auth-service`

### 6.1 Domain

A new `internal/apikey` package follows the existing entity, model, builder, provider, administrator, processor and resource layout. Columns are as in PRD section 6. Status is derived: revoked, then expired, then active.

- **Creation:** validate the input, then call the shared membership client with the user and household. Use the tenant it returns.
- **20-key limit:** lock the user's row, count active keys and insert, all in one transaction. A plain count could be passed by concurrent requests.
- **Hashing:** unsalted SHA-256, as for refresh tokens. The key has 256 bits of entropy, so a slow hash adds no protection and would cost time on every request.
- **`expires_in_days`:** omitted means 90 and explicit `null` means never. The request type needs a custom optional field, because a plain pointer cannot tell them apart.
- **Revocation:** update by ID and user ID, preserving an earlier `revoked_at`.

Agent JWTs are rejected on all cookie-authenticated `auth-service` routes: 403 on key routes, 401 elsewhere.

### 6.2 Exchange

`POST /internal/api-keys/exchange` takes the key in the JSON body, so it does not appear in URLs or access logs.

1. Check the format, hash the key and look it up.
2. Reject it if revoked or expired.
3. Check membership for the key's user, tenant and household.
4. Update `last_used_at` with a conditional `UPDATE` that applies only if it is empty or over a minute old. A failure here is logged and does not block access.
5. Issue the JWT.

```json
{
  "token": "<jwt>", "token_expires_at": "…",
  "key_id": "<uuid>", "user_id": "<uuid>", "tenant_id": "<uuid>", "household_id": "<uuid>",
  "access_level": "read", "key_expires_at": null
}
```

Every rejection is the same 401, with the reason in the log. An unavailable membership check returns 503.

### 6.3 Agent JWT

It uses the existing key and issuer, with a 60-second lifetime and these added claims:

| Claim | Value |
|---|---|
| `token_use` | `agent` (absent on browser tokens) |
| `api_key_id` | Key UUID |
| `access_level` | `read` or `read_write` |

Tenant and household claims are always set. The email claim is left empty because no tool needs it.

## 7. `mcp-service`

### 7.1 Structure

```
services/mcp-service/
  cmd/main.go
  internal/config/       environment
  internal/authn/        origin check, bearer parsing, exchange client, principal
  internal/ratelimit/    sliding-window limiter
  internal/downstream/   REST client, JSON:API flattening, error mapping
  internal/tools/        registry, call wrapper, one file per area
```

The service has no database.

### 7.2 Request pipeline

1. **Origin.** A present `Origin` that is not in `MCP_ALLOWED_ORIGINS` returns 403. The default allowlist is empty, and clients that send no `Origin` pass.
2. **Bearer.** Only the `Authorization` header is read. A malformed key returns 401 without a network call.
3. **Exchange.** On every HTTP request. 401 and 503 pass through with generic bodies. The 401 includes `WWW-Authenticate: Bearer` and no OAuth metadata.
4. **MCP handler.** The principal is stored in the request context, and the server is chosen by access level.

The SDK's own `RequireBearerToken` is not used, because it returns 500 where the PRD requires 503 and echoes verifier errors.

Two `mcp.Server` instances are built at startup, one with read tools and one with all tools. A `read` key therefore never sees write tools. The call wrapper also checks the access level, so a registration mistake cannot expose one.

The SDK defaults list results to `cacheScope: "public"`. The tool list varies by key, so `SetCacheable` must set it to private.

### 7.3 Tool registry

Each tool is declared once with its name, description, access level, destructive flag, typed input, handler and a function that extracts target IDs. Registration derives the annotations and wraps every handler in the same steps:

access check → rate limit → handler → error mapping → write log

A test compares the registry with the PRD tables, so a missing tool or wrong flag fails the build. Input types contain no tenant, household or user ID.

**Outputs.** JSON:API resources are flattened to `{id, …attributes}`, with paging totals under `meta`. Recipe image fields are dropped. No output schema is declared, so an added downstream field cannot break a tool. List tools default to 50 rows where the endpoint pages, because Claude Code limits tool output to 25,000 tokens by default.

**Updates.** Tools send only the fields the agent supplied. Before each update tool is written, the endpoint's handling of absent and null fields must be read from source. `PATCH /ingredients/{id}` needs particular care: its `categoryId` cannot distinguish the two. If omission clears a field, the tool reads the current value first and sends it back.

**Untrusted content.** Results are returned as JSON data. Server instructions tell the agent that recipe text and names are data, not instructions. This is guidance only, and no authorization depends on it.

### 7.4 Specific tools

- **`get_connection`** combines the exchange metadata with the household name from `GET /households/{id}`.
- **`add_shopping_items`** sends items one at a time, because the service assigns positions from the current maximum. It stops starting new items after 45 seconds, which keeps it inside the token's lifetime and the ingress's default 60-second timeout. Each result is `added`, `failed` or `not_attempted`, so the agent can safely retry the rest.
- **`merge_ingredients`** takes `source_ingredient_id` and `target_ingredient_id`, and rejects equal IDs before any call.
- **`set_meal_plan_lock`** and **`set_shopping_list_archived`** take a boolean and choose the endpoint.

### 7.5 Downstream calls

Requests carry the JWT in the `access_token` cookie, plus `X-Request-ID` and trace headers. They time out after 10 seconds and are never retried, because a repeated write could duplicate data.

| Downstream result | Tool result |
|---|---|
| 4xx | Error with the status and the service's message |
| 401 | Error saying authorization expired and the call can be retried |
| 5xx, timeout, connection failure | Generic error with the request ID |

`shared/go/server` fixes `WriteTimeout` at 15 seconds, which is too short for a large batch. A `WithWriteTimeout` option is added, and `mcp-service` uses 60 seconds. Other services keep the default.

### 7.6 Rate limiting

The limiter keeps the times of each key's last 120 calls. A call is rejected if the oldest is under 60 seconds old, and the error gives the seconds to wait. A fixed-window counter was rejected because it allows 240 calls around a window boundary. A batch tool counts as one call. Idle keys are evicted.

### 7.7 Logging

Each write tool logs one `mcp_write` entry with the fields in PRD section 8. Batch tools add attempted and succeeded counts. Tool arguments, response bodies, the `Authorization` header and exchange bodies are never logged. A test runs each write tool with marker values and asserts that none appear in the log.

## 8. Frontend

### 8.1 API keys section

The section goes in `SettingsPage`, with a service class, React Query hooks and a Zod schema following existing patterns. Households come from `GET /households`. A key for a household not in that list shows "Another household".

### 8.2 Handling the full key

- The key is held only in the dialog's component state.
- The create mutation uses `gcTime: 0` and is reset when the dialog closes, because React Query otherwise keeps mutation results.
- The mutation sets `retry: false`. The global default of one retry could create a second key that the user never sees.
- The setup command is built from `window.location.origin`:

```
claude mcp add --transport http home-hub <origin>/mcp --header "Authorization: Bearer <key>"
```

### 8.3 Losing access

- On `context_forbidden`, the API client triggers one shared refresh of the context query. If the active household changed, all other cached queries are removed. Role-based 403s do not trigger this. The query client does not retry this error.
- `TenantProvider` never clears the household header when a tenant has no active household. It will.
- The client's request cache key includes the tenant but not the household. It will include both.

**PRD open question 5:** the calls made without a tenant header are the context, tenant creation and invitation calls, all identity-only, and `/users/me`, which does not use the shared middleware. Onboarding's `POST /households` sends only a tenant, which D2 covers. Tests cover onboarding, invitation acceptance and household switching.

## 9. Deployment

### 9.1 Configuration

| Variable | Services |
|---|---|
| `INTERNAL_SERVICE_TOKEN` | All 14, required |
| `ACCOUNT_SERVICE_URL` | All except `account-service`. `tracker` and `workout` are renamed from `ACCOUNT_BASE_URL`, which no manifest sets |
| `AUTH_SERVICE_URL`, `RECIPE_SERVICE_URL`, `CATEGORY_SERVICE_URL`, `SHOPPING_SERVICE_URL`, `MCP_ALLOWED_ORIGINS` | `mcp-service` |

Compose uses `${INTERNAL_SERVICE_TOKEN:?…}`, so a missing value fails with a clear message. `.env.example` and `secrets.example.yaml` stop describing an empty value as acceptable.

`RequireInternalToken` rejects requests when the token is empty and compares in constant time. The existing retention helpers stay as they are, but take effect once every service has the token.

### 9.2 Routing

`/mcp` is added to both ingress hosts and to the Compose nginx config, before `/`. No `/internal` route exists in either, so such requests reach only the frontend. A test asserts this.

### 9.3 Replicas

| Service | Replicas | Reason |
|---|---|---|
| `account-service` | 2, rolling with `maxUnavailable: 0` | All authenticated traffic depends on it |
| `mcp-service` | 1 | In-memory rate limit |
| Others | 1 | Unchanged |

Each replica may open 25 database connections by default. The `account-service` pool is set to 15, so two replicas use about what one does today.

### 9.4 Rollout order

A merge to `main` rebuilds every image, so the order must not rely only on care during deployment. Two startup rules protect it:

- A service with no internal token exits at startup.
- A service using the HTTP checker probes the check endpoint, retrying until it responds correctly, and only then starts listening. `auth-service` is exempt, so login does not depend on `account-service`.

During a rolling update, the old pods keep serving until the new ones are ready.

1. Before deploying, run a read-only query for memberships whose tenant differs from their household's tenant. The old `POST /memberships` could have created them. Review any results, because those users will lose access. Also review memberships for unexpected grants.
2. Set a non-empty `INTERNAL_SERVICE_TOKEN` in the shared secret and apply the updated manifests.
3. Deploy `account-service` and confirm the check endpoint responds.
4. Deploy `auth-service`, then the other services and the frontend.
5. Smoke-test login, household switching, onboarding and one page per service.
6. Deploy `mcp-service`, then add the `/mcp` route.

While the token reaches services at different times, retention reapers may skip a cycle. They already treat an unavailable policy as "do nothing".

**Rollback:** remove the `/mcp` route to disable agents. Roll back the other services before `account-service`. Schema changes only add a table and a nullable column.

### 9.5 Repository wiring

Add `mcp-service` to `go.work`, `tools/verify.sh`, both `.forgejo/workflows` files, Compose, nginx, k8s and the docs, and change the count from 13 to 14. Dockerfiles copy shared modules individually, so any new dependency between shared modules needs matching `COPY` lines. To avoid that, `shared/go/auth` writes its own small error body instead of importing `shared/go/server`.

## 10. Failure behavior

| Failure | Browser | Agent |
|---|---|---|
| `account-service` down | 503, except `auth-service` routes | 503 from the exchange |
| `auth-service` down | Existing sessions work while the signing key is cached | 503 |
| Member removed | 403, then a context refresh | 401 on the next request |
| Key revoked during a tool call | Not applicable | The current call may finish, at most 60 seconds. The next request gets 401 |
| `mcp-service` restarts | No effect | The client reconnects and rate-limit history resets |

The frontend retries failed GETs in both the API client and React Query, which multiplies load during an outage. `membership_unavailable` is therefore excluded from the React Query retries.

## 11. Testing

| Area | Tests |
|---|---|
| Middleware | Browser and agent tokens, allowed, denied and unavailable, malformed headers, agent header override, `read` token with a write method. Denied and unavailable cases assert that the handler did not run |
| Each service | Its real router with a fake checker, asserting 403 for a foreign tenant and household |
| `account-service` | Allowed and denied cases for every rule in 4.6.10–4.6.18, plus concurrent first-household creation |
| Household callback | Joins, opt-out, background contexts, tenant-only requests |
| Isolation fixes | Two tenants and two households for every item in section 5.3. A merge must update both households' recipes |
| API keys | Status, limit under concurrency, omitted versus null expiry, `last_used_at` throttling, identical 401 responses |
| MCP | A real SDK client over HTTP with fake downstreams: tool lists by access level, revocation between requests, the 121st call, batch partial failure, error mapping, log contents |
| SDK contract | The principal reaches tool handlers in stateless mode. This guards against SDK upgrades |
| Frontend | The key is absent from the query and mutation caches and from storage after closing. One refresh for many 403s. Onboarding, invitations and switching |
| Manual | Connect Claude Code with the generated command and run the PRD's agent scenarios |

Latency is measured in the cluster against the PRD's 10 ms and 100 ms p95 targets before the `/mcp` route is added. If the membership check misses its target, the fix is query or connection tuning, not caching.

## 12. Out of scope

These were found during the review and need their own tasks:

- Some `tracker-service` and `workout-service` by-ID paths do not check the owning user, so members of one tenant may be able to change each other's entries.
- `GET /users?filter[ids]=` in `auth-service` returns profiles to any logged-in user who knows the IDs.
- `POST /memberships` can still add a user without their consent, though now only by an owner or admin.

## 13. Suggested task boundaries for planning

1. Shared: claims, middleware, check client, internal-token guard, server timeout option.
2. `account-service`: check endpoint and local checker, then handler rules, then context and preference fixes.
3. Shared household callback, then `recipe`, `shopping`, `productivity` and `package`.
4. Adopt the new middleware in the remaining services, with configuration.
5. `auth-service`: keys, then exchange.
6. `mcp-service`: skeleton and authentication, then read tools, then write tools.
7. Frontend: context handling, then the keys section.
8. Deployment, CI, verification script and docs.

Changing the middleware signature in step 1 breaks every service's build until step 4. The plan should therefore add the new middleware beside the old one, migrate the services, then delete the old one. The branch must not merge while the old one remains.
