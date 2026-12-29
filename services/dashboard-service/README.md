# dashboard-service

Go microservice that stores and serves per-user dashboard layouts for the Home Hub UI.

To run locally alongside the rest of the stack, use `scripts/local-up.sh` from the repo root; it handles the `.env` file and Docker Compose build context automatically. Domain model and API surface are documented in `docs/domain.md` (to be written in a later phase).

## Configuration

Membership is checked with `account-service` on every request.

| Variable | Default | Description |
|---|---|---|
| `ACCOUNT_SERVICE_URL` | `http://account-service:8080` | Base URL of `account-service`, used to check membership |
| `INTERNAL_SERVICE_TOKEN` | (required) | Shared token for service-to-service calls; the service exits at startup without it |
