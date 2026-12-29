# AI Agent Access — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-12-29
---

## 1. Overview

Home Hub users should be able to hand routine kitchen work to an AI agent such as Claude Code: categorizing ingredients, normalizing recipes, adding recipes, planning meals and building shopping lists. The REST APIs for this work already exist. What is missing is a way for an agent to authenticate, and an interface that describes to the agent what it can do.

This feature adds user-created **API keys** and a **Home Hub MCP server** (`mcp-service`). A user creates a key in settings for one household, chooses read-only or read/write access, and gives it to an agent. The agent connects to the MCP endpoint with that key and calls tools, which act as that user in that household through the existing REST APIs.

The feature also closes an existing authorization gap. `auth-service` issues JWTs with empty tenant and household IDs, and `shared/go/auth` then trusts the `X-Tenant-ID` and `X-Household-ID` headers without checking membership. Any logged-in user who knows another tenant's ID can address its data. This task makes every service verify current membership on every request, for browser sessions and agents alike.

## 2. Goals

Primary goals:
- Users can create, list and revoke API keys without operator help.
- An agent holding a key can read and manage recipes, ingredients, categories, meal plans and shopping lists through MCP tools.
- A key can never act outside its user, its household's tenant and household context, or its access level.
- No authenticated request can read or change data in a tenant or household the user does not currently belong to.
- Agent writes are traceable to a specific key.

Non-goals:
- OAuth, or connectors for clients that cannot send a custom request header.
- Accepting API keys on the public REST API.
- An AI chat interface or built-in LLM inside Home Hub.
- Tools for calendar, packages, trackers, workouts, tasks, reminders, weather, wish list, dashboards or recipe images.
- Letting agents manage keys, users, households, memberships or invitations.
- Per-area permissions, a stored activity history, or an activity screen.
- New role rules inside a household beyond those listed in section 4.6.

## 3. User Stories

- As a household member, I want to create an API key so that my agent can work in Home Hub as me.
- As a household member, I want to limit a key to read-only so that I can let an agent look without changing anything.
- As a household member, I want to see when each key was last used, and revoke it, so that I can shut off access I no longer want.
- As a user of an agent, I want it to find uncategorized ingredients and categorize them in bulk so that shopping lists are organized.
- As a user of an agent, I want it to add a recipe and resolve its ingredients so that I don't enter them by hand.
- As a user of an agent, I want it to merge duplicate ingredients so that my catalog stays clean.
- As a user of an agent, I want it to start a shopping list, by item or from a meal plan.
- As a household owner, I want someone I remove to lose access immediately, including through their agents.
- As a user, I want my data to be unreachable by people outside my household and tenant.

## 4. Functional Requirements

### 4.1 API keys

1. A user can create a key with a name (1–100 characters after trimming), a household, an access level (`read` or `read_write`) and an expiry.
2. The household must be one the user currently belongs to. The key's tenant is derived from the household, never supplied by the client.
3. Expiry options are 30 days, 90 days (default), 1 year and never.
4. A key is `hh_` followed by 32 cryptographically random bytes, encoded as 64 hex characters.
5. The full key is returned only in the creation response. Only its SHA-256 hash is stored, plus the first 8 random characters for display.
6. A user can have at most 20 active keys (neither revoked nor expired).
7. Name, household, access level and expiry cannot be changed after creation.
8. Revoking a key is permanent, takes effect on the next MCP request, and is idempotent.
9. A user can list and revoke only their own keys. Another user's key ID returns 404.
10. `last_used_at` is updated on successful authentication, at most once per minute per key.
11. A key stops working while its user is not a member of its household. If the user rejoins, an unrevoked, unexpired key works again.

### 4.2 MCP endpoint and authentication

1. `mcp-service` serves MCP over Streamable HTTP at `/mcp`, on both existing ingress hosts and in local Compose.
2. Clients authenticate with `Authorization: Bearer <api key>`. Keys in query strings or cookies are not accepted.
3. The key is validated on every HTTP request, including requests that belong to an established MCP session.
4. A missing, malformed, unknown, revoked or expired key, or one whose user is no longer a household member, returns HTTP 401 with one generic message. The specific reason appears only in logs.
5. If `auth-service` or `account-service` cannot be reached, access is denied with HTTP 503.
6. The public REST API does not accept API keys.
7. Requests with an `Origin` header that is not on the configured allowlist return HTTP 403.
8. Each key is limited to 120 tool calls per minute. Calls beyond that return a tool error that says when to retry.

### 4.3 Acting on the user's behalf

1. `mcp-service` exchanges a valid key for a short-lived internal JWT containing the user, tenant, household, key ID and access level.
2. That JWT lives for at most 60 seconds and is never returned to the client or logged.
3. `mcp-service` calls only the public REST endpoints of the owning services. It has no database and does not access another service's tables or internals.
4. Existing service-to-service calls that forward the caller's token, such as `shopping-service` to `recipe-service`, keep working with this JWT.
5. Key-management endpoints reject agent JWTs with 403.

### 4.4 Tools

1. `read` keys see and can call only read tools. `mcp-service` rejects a write tool call from a `read` key before making any downstream call.
2. `read_write` keys can call every tool, including deletes and merges.
3. Every tool has a description, a typed input schema, and MCP annotations that mark it read-only or destructive where applicable.
4. No tool accepts a tenant, household or user ID.
5. List tools expose the downstream endpoint's paging and filters, and return totals where the endpoint provides them.
6. Downstream 4xx errors become tool errors that carry the service's status and message. Downstream 5xx errors become a generic tool error with a request ID.

**Read tools**

| Tool | Backing endpoint(s) |
|---|---|
| `get_connection` | Returns household name, access level and key expiry |
| `list_recipes`, `get_recipe`, `list_recipe_tags` | `GET /recipes`, `/recipes/{id}`, `/recipes/tags` |
| `parse_recipe` | `POST /recipes/parse` (does not save anything) |
| `list_ingredients`, `get_ingredient`, `lookup_ingredient` | `GET /ingredients`, `/ingredients/{id}`, `/ingredients/lookup` |
| `list_ingredient_recipes`, `get_category_summary` | `GET /ingredients/{id}/recipes`, `/ingredients/category-summary` |
| `list_categories` | `GET /categories` |
| `list_meal_plans`, `get_meal_plan`, `get_meal_plan_ingredients` | `GET /meals/plans`, `/meals/plans/{planId}`, `/meals/plans/{planId}/ingredients` |
| `list_shopping_lists`, `get_shopping_list` | `GET /shopping/lists`, `/shopping/lists/{id}` |

**Write tools** (D = destructive)

| Tool | Backing endpoint(s) | D |
|---|---|---|
| `create_recipe`, `update_recipe` | `POST /recipes`, `PATCH /recipes/{id}` | |
| `delete_recipe` | `DELETE /recipes/{id}` | D |
| `restore_recipe` | `POST /recipes/restorations` | |
| `resolve_recipe_ingredient`, `renormalize_recipe` | `POST /recipes/{id}/ingredients/{ingredientId}/resolve`, `/recipes/{id}/renormalize` | |
| `create_ingredient`, `update_ingredient` | `POST /ingredients`, `PATCH /ingredients/{id}` | |
| `categorize_ingredients` | `POST /ingredients/bulk-categorize` (maximum 200) | |
| `add_ingredient_alias` | `POST /ingredients/{id}/aliases` | |
| `remove_ingredient_alias` | `DELETE /ingredients/{id}/aliases/{aliasId}` | D |
| `delete_ingredient` | `DELETE /ingredients/{id}` | D |
| `merge_ingredients` | `POST /ingredients/{id}/reassign` (source is permanently deleted) | D |
| `create_category`, `update_category` | `POST /categories`, `PATCH /categories/{id}` | |
| `delete_category` | `DELETE /categories/{id}` | D |
| `create_meal_plan`, `update_meal_plan`, `duplicate_meal_plan` | `POST /meals/plans`, `PATCH /meals/plans/{planId}`, `POST /meals/plans/{planId}/duplicate` | |
| `set_meal_plan_lock` | `POST /meals/plans/{planId}/lock` or `/unlock` | |
| `add_meal_plan_item`, `update_meal_plan_item` | `POST /meals/plans/{planId}/items`, `PATCH .../items/{itemId}` | |
| `remove_meal_plan_item` | `DELETE /meals/plans/{planId}/items/{itemId}` | D |
| `create_shopping_list`, `rename_shopping_list` | `POST /shopping/lists`, `PATCH /shopping/lists/{id}` | |
| `set_shopping_list_archived` | `POST /shopping/lists/{id}/archive` or `/unarchive` | |
| `delete_shopping_list` | `DELETE /shopping/lists/{id}` | D |
| `add_shopping_items` | `POST /shopping/lists/{id}/items`, once per item | |
| `update_shopping_item`, `check_shopping_item` | `PATCH .../items/{itemId}`, `PATCH .../items/{itemId}/check` | |
| `uncheck_all_shopping_items` | `POST /shopping/lists/{id}/items/uncheck-all` | |
| `remove_shopping_item` | `DELETE /shopping/lists/{id}/items/{itemId}` | D |
| `import_meal_plan_to_shopping_list` | `POST /shopping/lists/{id}/import/meal-plan` | |

7. `add_shopping_items` accepts 1–100 items and returns a result for each one. A failed item does not undo or stop the others.
8. `merge_ingredients` takes explicitly named source and target IDs, rejects equal IDs, and states in its description that the source is permanently deleted.
9. Ingredients and categories are shared by the whole tenant. The descriptions of tools that change them must say that changes affect every household in the tenant.

### 4.5 Settings UI

1. Settings contains an "API keys" section listing the user's keys: name, display prefix, household, access level, created date, expiry, last used, and status (active, expired or revoked).
2. The create form covers the fields in 4.1. Household defaults to the active one, access level to read-only, and expiry to 90 days.
3. Selecting read/write shows a warning that the agent can permanently delete and merge data.
4. After creation, the full key is shown once with a copy button, a notice that it cannot be shown again, and a ready-to-copy Claude Code setup command for the current host.
5. The full key is not written to browser storage or retained in the query cache after the dialog closes.
6. Revoking requires confirmation.
7. The section has loading, empty and error states and works on mobile.

### 4.6 Membership enforcement

These rules apply to every `/api/v1` route behind `shared/go/auth`, for browser and agent JWTs.

1. **Household:** a request naming a household is allowed only if the user currently has a membership in it, and it belongs to the named tenant.
2. **Tenant:** a request naming only a tenant is allowed only if the user currently has at least one membership in that tenant.
3. Otherwise the request returns 403 before the handler runs. The response does not reveal whether the tenant or household exists.
4. For agent JWTs, tenant and household come only from the token. Override headers are ignored.
5. Membership is checked on every request. Positive results must not be reused across requests, so removal takes effect on the next request.
6. If membership cannot be determined, the request is denied with 503.
7. **Identity-only routes** work without a membership: `GET /contexts/current`, `POST /tenants`, `GET /invitations/mine`, and accepting or declining an invitation. They must not use an unverified tenant or household header to select data. `GET /contexts/current` treats an invalid header as absent, so a client with a stale household can recover.
8. All other routes require a verified tenant. A request without one returns 403.
9. Internal endpoints authenticated by the internal service token, and background jobs, are not subject to these checks.

`account-service` handlers need additional rules, because middleware alone does not protect IDs in paths and bodies:

10. `POST /memberships` currently performs no authorization check, so a user could grant themselves access. It must require the caller to be an owner or admin of the target household, and only an owner may grant `owner`.
11. `POST /households` currently creates an owner membership in whatever tenant the header names. It must require the caller to be an owner in that tenant, or the creator of a tenant that has no households yet (the onboarding flow).
12. `GET /tenants/{id}` returns only tenants the caller belongs to or created; otherwise 404.
13. `GET /households` returns only households the caller belongs to.
14. `GET /households/{id}`, `GET /households/{id}/members`, and the household filters on memberships and invitations require membership in that household.
15. `PATCH /households/{id}` requires the caller to be an owner or admin of that household.
16. `PATCH /preferences/{id}` and `PATCH /household-preferences/{id}` (including `kiosk-seeded`) can change only the caller's own record. An active household must be one the caller belongs to.
17. Household retention-policy routes require membership in the household being addressed, in addition to their existing role checks.
18. Context resolution never returns an active household the user no longer belongs to.

The design phase must also audit the other services for handlers that take a household ID from a path, query or body, and apply rule 1 to each.

## 5. API Surface

### 5.1 Public: API keys (`auth-service`)

These use browser session authentication, and the JSON:API type is `api-keys`.

**`GET /api/v1/auth/api-keys`** returns the caller's keys, newest first, including expired and revoked ones.

**`POST /api/v1/auth/api-keys`**

```json
{
  "data": {
    "type": "api-keys",
    "attributes": {
      "name": "Claude Code",
      "household_id": "<uuid>",
      "access_level": "read_write",
      "expires_in_days": 90
    }
  }
}
```

`expires_in_days` accepts `30`, `90`, `365` or `null` (never), and defaults to 90 when omitted.

Response `201 Created`, with `Cache-Control: no-store`:

```json
{
  "data": {
    "type": "api-keys",
    "id": "<uuid>",
    "attributes": {
      "name": "Claude Code",
      "household_id": "<uuid>",
      "access_level": "read_write",
      "key_prefix": "hh_1a2b3c4d",
      "key": "hh_<64 hex characters>",
      "status": "active",
      "expires_at": "2027-03-29T00:00:00Z",
      "last_used_at": null,
      "revoked_at": null,
      "created_at": "2026-12-29T00:00:00Z"
    }
  }
}
```

List responses have the same shape without `key`.

| Status | Condition |
|---|---|
| 400 | Invalid name, access level or expiry |
| 401 | Not logged in |
| 403 | Not a member of the household, or called with an agent JWT |
| 409 | 20 active keys already exist |
| 503 | Membership could not be checked |

**`DELETE /api/v1/auth/api-keys/{id}`** revokes the key and returns 204, including when it is already revoked. It returns 404 for an unknown key or another user's key.

### 5.2 Public: MCP (`mcp-service`)

`/mcp` implements MCP Streamable HTTP, as described in 4.2–4.4.

### 5.3 Internal

Paths may be refined in design; the behavior may not. These endpoints must not be reachable through nginx or the ingress. They require the internal service token and must **reject** requests when that token is not configured, unlike the existing retention helper, which allows them.

| Endpoint | Owner | Behavior |
|---|---|---|
| `POST /internal/api-keys/exchange` | `auth-service` | Validates a key and current membership; returns an internal JWT and key metadata, or 401 |
| `GET /internal/memberships/check` | `account-service` | Given user ID and tenant and/or household ID, returns whether access is allowed, plus tenant ID and role |

### 5.4 Changed behavior

Existing endpoints keep their request and response shapes. They can newly return 403 or 503 as described in 4.6.

## 6. Data Model

### `auth.api_keys` (new)

| Column | Type | Constraints |
|---|---|---|
| `id` | uuid | Primary key |
| `tenant_id` | uuid | Not null, indexed |
| `household_id` | uuid | Not null, indexed |
| `user_id` | uuid | Not null, indexed |
| `name` | varchar(100) | Not null |
| `key_hash` | text | Not null, unique |
| `key_prefix` | varchar(16) | Not null |
| `access_level` | varchar(20) | Not null; `read` or `read_write` |
| `expires_at` | timestamp | Nullable; null means never |
| `last_used_at` | timestamp | Nullable |
| `revoked_at` | timestamp | Nullable |
| `created_at`, `updated_at` | timestamp | Not null |

Key listing is scoped by `user_id` across the user's tenants. Lookup during exchange is by `key_hash`, before any tenant is known.

### `account.tenants` (changed)

Add nullable `created_by_user_id` (uuid), set when a tenant is created. It supports rule 4.6.11. Existing rows stay null. An existing tenant with no households therefore cannot be completed; its user creates a new one through onboarding.

Migrations follow the existing GORM `AutoMigrate` pattern. No backfill is needed.

## 7. Service Impact

| Component | Changes |
|---|---|
| **`mcp-service`** (new) | MCP endpoint, tools, key exchange, rate limiting, write logging. Needs full scaffolding: `go.work`, Dockerfile, Compose, k8s, CI, docs |
| **`auth-service`** | API key domain and endpoints, exchange endpoint, agent JWT issuing, membership check client |
| **`account-service`** | Membership check endpoint, handler authorization fixes, `created_by_user_id`, context resolution fix |
| **`shared/go/auth`** | Agent claims, header rules, membership enforcement, identity-only routes. Affects every service image |
| **All services using the shared middleware** | Configuration for `account-service` URL and internal token; household ID audit |
| **`frontend`** | API keys section; handle 403 after losing membership by refreshing the context |
| **`deploy/`** | `mcp-service` manifests, `/mcp` routing on both hosts, new environment variables and secrets |
| **`tools/`, CI and docs** | Add the 14th service wherever 13 are listed, including `tools/verify.sh`, the PR workflow and `docs/architecture.md` |

`account-service` checks its own memberships through its domain layer, not by calling itself over HTTP.

## 8. Non-Functional Requirements

**Security**
- API keys, internal JWTs and the internal service token never appear in logs, errors or traces.
- Recipe text and other stored content is untrusted. Tools return it as data and never interpret it as instructions.
- Authorization never depends on tool descriptions or annotations.

**Performance**
- The membership check adds at most 10 ms at p95 to a request inside the cluster.
- A single-call tool adds at most 100 ms at p95 on top of its downstream request.

**Availability**
- Checking every request makes `account-service` a dependency of all authenticated traffic. The design must set a short timeout for the check and recommend a replica count.

**Observability**
- Every write tool call logs one structured entry with request ID, key ID, user ID, tenant ID, household ID, tool name, target IDs, outcome and duration. It does not log recipe text or other content.
- Failed authentication, membership denials and rate-limit rejections are logged with a reason. Denials for unknown keys do not log the supplied value.
- Request IDs propagate from `mcp-service` to downstream services.

**Rollout**
- `account-service` must provide the membership check before other services enforce it. The design must define a deployment order that does not lock users out.

## 9. Open Questions

No product questions remain. These are for the design phase:

1. Which Go MCP library to use, and whether the server can be stateless.
2. How the shared middleware reaches `account-service`, and how routes are marked identity-only.
3. Where the per-key rate limit is held if `mcp-service` runs more than one replica.
4. How many `account-service` replicas to run.
5. Whether any existing frontend call depends on sending no tenant header, and would now receive 403.

## 10. Acceptance Criteria

**API keys**
- [ ] A user can create, list and revoke keys in settings, on desktop and mobile.
- [ ] The full key appears only once, and only its hash is stored.
- [ ] Creating a key for a household the user doesn't belong to returns 403.
- [ ] Creating a 21st active key returns 409.
- [ ] Revoked and expired keys return 401 on the next MCP request, including within an open session.

**MCP**
- [ ] Claude Code connects using the setup command shown in settings and lists the tools.
- [ ] An agent can find uncategorized ingredients and categorize them in bulk.
- [ ] An agent can create a recipe, resolve its ingredients and renormalize it.
- [ ] An agent can merge two ingredients, and the source no longer exists.
- [ ] An agent can create a shopping list, add several items in one call and import a meal plan.
- [ ] A read-only key doesn't see write tools, and calling one makes no downstream request.
- [ ] An API key sent to a public REST endpoint returns 401.
- [ ] The 121st tool call within a minute is rejected with a retry time.
- [ ] Each write produces the specified log entry, with no secrets or content.

**Membership enforcement**
- [ ] For each service, a test shows that a user naming another tenant or household in headers receives 403.
- [ ] After a member is removed, their next browser request and next agent request are both denied.
- [ ] A user cannot grant themselves membership through `POST /memberships` or `POST /households`.
- [ ] Each `account-service` rule in 4.6.10–4.6.18 has a test for the allowed and denied cases.
- [ ] When the membership check is unavailable, requests return 503 and no handler runs.
- [ ] New-user onboarding, accepting an invitation and switching households still work.
- [ ] Internal endpoints reject requests when the internal token is missing, wrong or not configured, and are unreachable through nginx and the ingress.

**Delivery**
- [ ] Service docs, `docs/architecture.md` and agent setup instructions are updated.
- [ ] Flagless `tools/verify.sh` exits 0 with `mcp-service` included.
- [ ] Code review is complete before the PR is opened.
