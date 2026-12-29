# Domain

mcp-service stores nothing. Its domains are held in memory or exist for one request.

## Authentication (`internal/authn`)

### Responsibility

Turns the API key on a request into the principal it acts for.

### Core Models

`Principal`: agent token, key ID, user ID, tenant ID, household ID, access level (`read` or `read_write`), key expiry (optional). The token is omitted from every printed or serialized form.

### Invariants

- A key has the form `hh_` followed by 64 lowercase hex characters, and arrives in a single `Authorization: Bearer` header.
- The key is exchanged with `auth-service` on every request. Nothing is cached, and the exchange is not retried.
- The exchange has a 2 second timeout. An answer that is incomplete, or any status other than 200 or 401, counts as unavailable.
- The `Authorization` header is removed before the request reaches the MCP handler.
- A request with an `Origin` header must match an allowed origin exactly.

### Processors

`Middleware` checks the origin, reads the key, calls the `Exchanger` and stores the principal in the context. `HTTPExchanger` calls `auth-service`.

## Tools (`internal/tools`)

### Responsibility

Declares the MCP tools and builds two servers: one with the 16 read tools, for `read` keys, and one with all 49 tools, for `read_write` keys.

### Core Models

`Def`: name, description, whether it writes, whether it is destructive, and its handler. `Targets`: the IDs a write acted on.

### Invariants

- No tool accepts a tenant, household or user ID. The agent token carries them.
- Every call passes, in order: the access check, the rate limit, the handler, error mapping and, for a write, the write log.
- Every write call that passes the access check and rate limit logs one `mcp_write` entry: request ID, key ID, user ID, tenant ID, household ID, tool, target IDs, outcome (`ok`, `error` or `partial`) and duration. Arguments and response bodies are never logged.
- A downstream 4xx reaches the agent with the service's message. Other failures give a generic message with the request ID.
- `add_shopping_items` adds 1 to 100 items one at a time and reports each.
- Tool lists are marked private for caching.

## Downstream (`internal/downstream`)

### Responsibility

Calls the public REST endpoints of the other services as the agent, with the agent token in the `access_token` cookie.

### Invariants

- Each call is made exactly once, with a 10 second timeout. Redirects are not followed.
- Responses are flattened from JSON:API: attributes plus `id`. `image` keys are removed.
- A response larger than 8 MiB is an error.

## Rate Limit (`internal/ratelimit`)

### Responsibility

Limits the tool calls of each key.

### Invariants

- At most 120 calls per key in any rolling 60 seconds. Refused calls are not recorded.
- The window is held in memory, so a restart clears it and the service runs as one replica.
