# REST API

## Endpoints

### POST /mcp

Model Context Protocol over Streamable HTTP, stateless. This is JSON-RPC, not JSON:API. The route has no `/api/v1` prefix.

**Headers:**

| Header        | Required | Description |
|---------------|----------|-------------|
| Authorization | yes      | `Bearer <api key>` |
| Origin        | no       | When present, must be in `MCP_ALLOWED_ORIGINS` |

**Request:** an MCP JSON-RPC message, at most 1 MiB.

**Response:** `application/json`. `subscriptions/listen` answers as an event stream (`text/event-stream`) that completes at once, because the server advertises no change notifications.

The tools offered depend on the key's access level. A tool failure is a successful HTTP response carrying a tool error.

**Error Conditions:**

| Status | Body | Condition |
|--------|------|-----------|
| 401    | `{"error":"unauthorized"}`        | Missing, malformed or refused key. Carries `WWW-Authenticate: Bearer` |
| 403    | `{"error":"forbidden"}`           | Origin not allowed |
| 503    | `{"error":"service_unavailable"}` | The key could not be checked |

The MCP SDK also answers 403 to a request that arrives on a loopback address with a `Host` that is not loopback.

---

### GET /mcp, DELETE /mcp

405 for an authenticated request; the error conditions above apply first.

---

### GET /healthz, GET /readyz

Health endpoints of the shared server. No authentication.
