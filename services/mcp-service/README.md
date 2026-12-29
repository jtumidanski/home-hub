# MCP Service

Serves the Model Context Protocol over Streamable HTTP so that an AI agent can act for a Home Hub user with that user's API key. No tools are registered yet. The service has no database.

## Endpoint

`POST /mcp`. The server is stateless: `GET` and `DELETE` answer 405, and responses are plain JSON. A request body over 1 MiB is refused.

## Authentication

Every request carries `Authorization: Bearer <api key>`. Keys in query strings or cookies are not read. The key is exchanged with `auth-service` on every request, so revoking it takes effect at once. The API key's access level chooses between the read-only server and the full one.

| Status | Cause |
|--------|-------|
| 401 | Missing, malformed or refused key |
| 403 | An `Origin` header that is not in `MCP_ALLOWED_ORIGINS` |
| 503 | The key could not be checked |

A request without an `Origin` header passes the origin check.

The MCP SDK also answers 403 to a request that arrives on a loopback address with a `Host` that is not loopback.

## External Dependencies

- **Auth Service** — exchanges an API key for a short-lived agent token

## Configuration

| Variable               | Default                        | Description |
|------------------------|--------------------------------|-------------|
| PORT                   | 8080                           | HTTP listen port |
| INTERNAL_SERVICE_TOKEN | none, required                 | Authenticates the key exchange. A value that differs from `auth-service`'s makes every key look invalid |
| AUTH_SERVICE_URL       | http://auth-service:8080       | Base URL of `auth-service` |
| ACCOUNT_SERVICE_URL    | http://account-service:8080    | Base URL of `account-service`, not called yet |
| RECIPE_SERVICE_URL     | http://recipe-service:8080     | Base URL of `recipe-service`, not called yet |
| CATEGORY_SERVICE_URL   | http://category-service:8080   | Base URL of `category-service`, not called yet |
| SHOPPING_SERVICE_URL   | http://shopping-service:8080   | Base URL of `shopping-service`, not called yet |
| MCP_ALLOWED_ORIGINS    | empty                          | Comma-separated origins allowed to call `/mcp`, compared exactly. `*` is not a wildcard |
