# REST API

All endpoints are prefixed with `/api/v1`. Auth endpoints do not require JWT authentication. The `/users` and `/auth/api-keys` endpoints read claims from the `access_token` cookie. None of them accepts an agent token.

## Endpoints

### GET /api/v1/auth/providers

Returns the list of enabled OIDC providers.

**Parameters:** None

**Response:** JSON:API array of `auth-providers` resources.

| Attribute   | Type   |
|-------------|--------|
| slug        | string |
| displayName | string |

Provider list is currently derived from the `OIDC_CLIENT_ID` environment variable. If set, a Google provider entry is returned.

**Error Conditions:** None

---

### GET /api/v1/auth/login/{provider}

Initiates the OIDC authorization code flow. Sets an `oauth_state` cookie and redirects to the provider's authorization endpoint.

**Parameters:**

| Name     | In   | Type   | Required |
|----------|------|--------|----------|
| provider | path | string | yes      |

Supported values: `google`

**Response:** 302 redirect to provider authorization URL.

**Cookies Set:**

| Name        | MaxAge | HttpOnly | Secure | SameSite |
|-------------|--------|----------|--------|----------|
| oauth_state | 300s   | true     | true   | Lax      |

**Error Conditions:**

| Status | Condition              |
|--------|------------------------|
| 400    | Unknown provider       |
| 500    | OIDC discovery failed  |

---

### GET /api/v1/auth/callback/{provider}

OIDC callback endpoint. Validates state, exchanges authorization code for tokens, creates or finds the user, links external identity, issues JWT and refresh token, and redirects.

**Parameters:**

| Name     | In    | Type   | Required |
|----------|-------|--------|----------|
| provider | path  | string | yes      |
| code     | query | string | yes      |
| state    | query | string | yes      |
| redirect | query | string | no       |

**Response:** 302 redirect to `/app` (or the `redirect` query parameter if provided).

**Cookies Set:**

| Name          | MaxAge  | Path          | HttpOnly | Secure | SameSite |
|---------------|---------|---------------|----------|--------|----------|
| access_token  | 900s    | /             | true     | true   | Strict   |
| refresh_token | 604800s | /api/v1/auth  | true     | true   | Strict   |

The `oauth_state` cookie is cleared after callback.

**Error Conditions:**

| Status | Condition              |
|--------|------------------------|
| 400    | State mismatch         |
| 400    | Missing code           |
| 500    | OIDC discovery failed  |
| 500    | Code exchange failed   |
| 500    | UserInfo fetch failed  |
| 500    | User creation failed   |
| 500    | JWT issuance failed    |
| 500    | Refresh token failed   |

---

### POST /api/v1/auth/token/refresh

Rotates the refresh token. Validates the existing refresh token from the cookie, revokes it, issues a new refresh token and a new JWT access token.

**Parameters:** None

**Cookies Required:**

| Name          | Description       |
|---------------|-------------------|
| refresh_token | Current raw token |

**Response:** 204 No Content.

**Cookies Set:**

| Name          | MaxAge  | Path          | HttpOnly | Secure | SameSite |
|---------------|---------|---------------|----------|--------|----------|
| access_token  | 900s    | /             | true     | true   | Strict   |
| refresh_token | 604800s | /api/v1/auth  | true     | true   | Strict   |

**Error Conditions:**

| Status | Condition                    |
|--------|------------------------------|
| 401    | Missing refresh token cookie |
| 401    | Invalid or expired token     |
| 500    | JWT issuance failed          |

---

### POST /api/v1/auth/logout

Clears auth cookies. Attempts a best-effort revocation of refresh tokens.

**Parameters:** None

**Response:** 204 No Content.

**Cookies Cleared:** `access_token`, `refresh_token`

**Error Conditions:**

| Status | Condition |
|--------|-----------|
| 401    | The cookie holds an agent token; nothing is revoked or cleared |

---

### GET /api/v1/auth/.well-known/jwks.json

Returns the JSON Web Key Set containing the service's RSA public key for JWT verification.

**Parameters:** None

**Response:** `application/json`

```json
{
  "keys": [
    {
      "kty": "RSA",
      "use": "sig",
      "kid": "<key-id>",
      "alg": "RS256",
      "n": "<base64url-modulus>",
      "e": "<base64url-exponent>"
    }
  ]
}
```

**Headers:**
- `Cache-Control: public, max-age=3600`

**Error Conditions:** None

---

### GET /api/v1/users/me

Returns the authenticated user's profile. Extracts user ID from the `access_token` cookie claims.

**Parameters:** None

**Cookies Required:**

| Name         | Description |
|--------------|-------------|
| access_token | JWT         |

**Response:** JSON:API `users` resource.

| Attribute         | Type   |
|-------------------|--------|
| email             | string |
| displayName       | string |
| givenName         | string |
| familyName        | string |
| avatarUrl         | string |
| providerAvatarUrl | string |
| createdAt         | string |
| updatedAt         | string |

`avatarUrl` contains the user-selected avatar descriptor (`dicebear:{style}:{seed}`) or empty string. `providerAvatarUrl` contains the OIDC provider's picture URL or empty string.

**Error Conditions:**

| Status | Condition                    |
|--------|------------------------------|
| 401    | Missing or invalid token, or an agent token |
| 404    | User not found               |

---

### PATCH /api/v1/users/me

Updates the authenticated user's avatar. Extracts user ID from the `access_token` cookie claims.

**Parameters:** None

**Cookies Required:**

| Name         | Description |
|--------------|-------------|
| access_token | JWT         |

**Request Model:** JSON:API `users` resource.

| Attribute | Type   | Description                                      |
|-----------|--------|--------------------------------------------------|
| avatarUrl | string | `dicebear:{style}:{seed}` or `""` to clear       |

Allowed styles: `adventurer`, `bottts`, `fun-emoji`. Seed must be 1–64 alphanumeric characters.

**Response:** JSON:API `users` resource (same shape as GET `/api/v1/users/me`).

**Error Conditions:**

| Status | Condition                    |
|--------|------------------------------|
| 401    | Missing or invalid token, or an agent token |
| 422    | Invalid avatar format        |

---

### GET /api/v1/users

Returns users by ID. Requires authentication.

**Parameters:**

| Name        | In    | Type   | Required |
|-------------|-------|--------|----------|
| filter[ids] | query | string | yes      |

Comma-separated list of UUIDs. Maximum 50 IDs per request.

**Cookies Required:**

| Name         | Description |
|--------------|-------------|
| access_token | JWT         |

**Response:** JSON:API array of `users` resources (same attributes as GET `/api/v1/users/me`).

Returns empty array if no matching users are found.

**Error Conditions:**

| Status | Condition                    |
|--------|------------------------------|
| 400    | Missing filter[ids]          |
| 400    | More than 50 IDs             |
| 400    | Invalid UUID in list         |
| 401    | Missing or invalid token, or an agent token |

---

### GET /api/v1/auth/api-keys

Lists the user's API keys, newest first, including expired and revoked ones.

**Response:** JSON:API array of `api-keys` resources.

| Attribute    | Type        | Description |
|--------------|-------------|-------------|
| name         | string      | |
| household_id | string      | Household the key acts for |
| access_level | string      | `read` or `read_write` |
| key_prefix   | string      | `hh_` and the first 8 characters of the secret |
| status       | string      | `active`, `expired` or `revoked` |
| expires_at   | string/null | null means never |
| last_used_at | string/null | Written at most once a minute |
| revoked_at   | string/null | |
| created_at   | string      | |

**Error Conditions:**

| Status | Condition |
|--------|-----------|
| 401    | Missing or invalid token |
| 403    | Agent token |
| 500    | Query failed |

---

### POST /api/v1/auth/api-keys

Creates an API key.

**Request Model:** JSON:API `api-keys` resource.

| Attribute       | Type     | Required | Description |
|-----------------|----------|----------|-------------|
| name            | string   | yes      | 1 to 100 characters after trimming |
| household_id    | string   | yes      | A household the user belongs to |
| access_level    | string   | yes      | `read` or `read_write` |
| expires_in_days | int/null | no       | 30, 90 or 365; null means never; omitted means 90 |

**Response:** 201 with the `api-keys` resource, plus `key`, the full key. This is the only response that contains it. `Cache-Control: no-store`.

**Error Conditions:**

| Status | Condition |
|--------|-----------|
| 400    | Invalid name, access level or expiry |
| 401    | Missing or invalid token |
| 403    | Agent token |
| 403    | `context_forbidden`: not a member of the household |
| 409    | The user already has 20 active keys |
| 503    | `membership_unavailable` |
| 500    | Creation failed |

---

### DELETE /api/v1/auth/api-keys/{id}

Revokes one of the user's keys. Revoking a revoked key succeeds and changes nothing.

**Response:** 204 No Content.

**Error Conditions:**

| Status | Condition |
|--------|-----------|
| 400    | Invalid ID |
| 401    | Missing or invalid token |
| 403    | Agent token |
| 404    | No such key of this user |
| 500    | Revoke failed |

---

### POST /internal/api-keys/exchange

Exchanges an API key for an agent token. For `mcp-service` only: the path is not routed by the ingress or nginx. Plain JSON, not JSON:API.

**Headers:** `Authorization: Bearer <INTERNAL_SERVICE_TOKEN>`

**Request:** `{"key": "<api key>"}`, at most 1024 bytes.

**Response:** 200 with `token`, `token_expires_at`, `key_id`, `user_id`, `tenant_id`, `household_id`, `access_level`, `key_expires_at`. `Cache-Control: no-store`.

**Error Conditions:**

| Status | Condition |
|--------|-----------|
| 401    | Missing or wrong internal token |
| 401    | Key malformed, unknown, revoked, expired, or its user is no longer a member; also an unreadable or oversized body. The response does not say which |
| 503    | `membership_unavailable` |
| 500    | Lookup or signing failed |
