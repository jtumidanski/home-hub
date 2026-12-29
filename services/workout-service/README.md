# workout-service

Workout planner + logger microservice for Home Hub. Owns the `workout.*` Postgres
schema and serves `/api/v1/workouts/...`.

See:
- `docs/domain.md` — domain rules and entities
- `docs/rest.md` — endpoint reference
- `docs/storage.md` — schema and migrations
- Task spec: `docs/tasks/task-027-workout-tracker/`

## Configuration

Membership is checked with `account-service` on every request.

| Variable | Default | Description |
|---|---|---|
| `ACCOUNT_SERVICE_URL` | `http://account-service:8080` | Base URL of `account-service`, used to check membership |
| `INTERNAL_SERVICE_TOKEN` | (required) | Shared token for service-to-service calls; the service exits at startup without it |
