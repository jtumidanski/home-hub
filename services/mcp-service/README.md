# MCP Service

Serves the Model Context Protocol over Streamable HTTP so that an AI agent can act for a Home Hub user with that user's API key. The service has no database.

## Endpoint

`POST /mcp`. The server is stateless: `GET` and `DELETE` answer 405, and responses are plain JSON, except that `subscriptions/listen` answers as an event stream that completes at once. A request body over 1 MiB is refused.

## Authentication

Every request carries `Authorization: Bearer <api key>`. Keys in query strings or cookies are not read. The key is exchanged with `auth-service` on every request, so revoking it takes effect at once. The API key's access level chooses between the read-only server and the full one.

| Status | Cause |
|--------|-------|
| 401 | Missing, malformed or refused key |
| 403 | An `Origin` header that is not in `MCP_ALLOWED_ORIGINS` |
| 503 | The key could not be checked |

A request without an `Origin` header passes the origin check.

The MCP SDK also answers 403 to a request that arrives on a loopback address with a `Host` that is not loopback.

## Tools

A `read` key gets 16 read tools covering the connection, recipes, ingredients, categories, meal plans and shopping lists. A `read_write` key also gets 33 write tools for recipes, ingredients, categories, meal plans and shopping lists. A tool calls the other services' public REST endpoints with the agent token, once and with a 10 second timeout.

## Rate limit

Each key may make 120 tool calls in any 60 seconds. A further call answers with a tool error that says how long to wait.

## External Dependencies

- **Auth Service** — exchanges an API key for a short-lived agent token
- **Account, Recipe, Category and Shopping Services** — answer the tools

## Configuration

| Variable               | Default                        | Description |
|------------------------|--------------------------------|-------------|
| PORT                   | 8080                           | HTTP listen port |
| INTERNAL_SERVICE_TOKEN | none, required                 | Authenticates the key exchange. A value that differs from `auth-service`'s makes every key look invalid |
| AUTH_SERVICE_URL       | http://auth-service:8080       | Base URL of `auth-service` |
| ACCOUNT_SERVICE_URL    | http://account-service:8080    | Base URL of `account-service` |
| RECIPE_SERVICE_URL     | http://recipe-service:8080     | Base URL of `recipe-service` |
| CATEGORY_SERVICE_URL   | http://category-service:8080   | Base URL of `category-service` |
| SHOPPING_SERVICE_URL   | http://shopping-service:8080   | Base URL of `shopping-service` |
| MCP_ALLOWED_ORIGINS    | empty                          | Comma-separated origins allowed to call `/mcp`, compared exactly. `*` is not a wildcard |

## Documentation

- [Domain](docs/domain.md)
- [REST](docs/rest.md)
- [Storage](docs/storage.md)
- [Agent access, for users](../../docs/agent-access.md)
