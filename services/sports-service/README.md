# Sports Service

Serves the NFL scoreboard for the Home Hub scores widget. Data is fetched from the ESPN public scoreboard API, normalized, and held in an in-memory LRU cache. The service has no database.

## External Dependencies

- **ESPN scoreboard API** — upstream provider for schedule, scores and the season calendar
- **Auth Service** — JWKS endpoint for JWT validation
- **Account Service** — membership check on every request

## Configuration

| Variable              | Default                                                                          | Description                  |
|-----------------------|----------------------------------------------------------------------------------|------------------------------|
| PORT                  | 8080                                                                             | HTTP listen port             |
| JWKS_URL              | http://auth-service:8080/api/v1/auth/.well-known/jwks.json                       | JWKS endpoint for JWT auth   |
| NFL_PROVIDER_BASE_URL | https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard            | ESPN scoreboard endpoint     |
| ACCOUNT_SERVICE_URL | http://account-service:8080 | Base URL of `account-service`, used to check membership |
| INTERNAL_SERVICE_TOKEN | (required) | Shared token for service-to-service calls; the service exits at startup without it |

## Documentation

- [Domain](docs/domain.md)
- [REST API](docs/rest.md)
- [Storage](docs/storage.md)
