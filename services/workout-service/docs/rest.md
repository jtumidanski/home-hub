# workout-service — REST

All endpoints under `/api/v1/workouts/...`. Tenant + user come from the
verified request context. JSON:API style envelopes throughout. The full request/response
shapes are in `docs/tasks/task-027-workout-tracker/api-contracts.md`.

## Authorization

Every request is checked against `account-service`: the user must belong to the selected tenant and household. The selection comes from the token's claims, or from the `X-Tenant-ID` and `X-Household-ID` headers where a claim is empty. API key (agent) tokens use their claims only, and a read-only one may call only `GET` and `HEAD`.

| Status | Condition |
|--------|-----------|
| 401    | Missing or invalid `access_token` cookie |
| 403    | `context_forbidden`: not a member, no tenant or household selected, malformed context header, or a read-only token used for a write |
| 503    | `membership_unavailable`: the membership check failed |

## Themes

- `GET    /api/v1/workouts/themes`
- `POST   /api/v1/workouts/themes`
- `PATCH  /api/v1/workouts/themes/{id}`
- `DELETE /api/v1/workouts/themes/{id}`

Default themes (`Muscle`, `Cardio`) are installed on first request.

## Regions

- `GET    /api/v1/workouts/regions`
- `POST   /api/v1/workouts/regions`
- `PATCH  /api/v1/workouts/regions/{id}`
- `DELETE /api/v1/workouts/regions/{id}`

Default region list is installed on first request.

## Exercises

- `GET    /api/v1/workouts/exercises?themeId=&regionId=` — `regionId` matches primary OR secondary
- `POST   /api/v1/workouts/exercises`
- `PATCH  /api/v1/workouts/exercises/{id}` — `kind` and `weightType` are immutable (422 if attempted)
- `DELETE /api/v1/workouts/exercises/{id}` — soft delete

## Weeks

- `GET    /api/v1/workouts/weeks/{weekStart}` — 404 if no row exists; lazy create only happens on mutation
- `PATCH  /api/v1/workouts/weeks/{weekStart}` — currently only `restDayFlags` is patchable; lazily creates the week
- `POST   /api/v1/workouts/weeks/{weekStart}/copy` — `mode: planned|actual`. Returns 409 on non-empty target, 404 on no source

`weekStart` is any `YYYY-MM-DD`; the server normalizes to the Monday of the ISO week.

## Planned items

- `POST   /api/v1/workouts/weeks/{weekStart}/items` — single add; defaults from the exercise when omitted
- `POST   /api/v1/workouts/weeks/{weekStart}/items/bulk` — atomic batch
- `PATCH  /api/v1/workouts/weeks/{weekStart}/items/{itemId}`
- `DELETE /api/v1/workouts/weeks/{weekStart}/items/{itemId}`
- `POST   /api/v1/workouts/weeks/{weekStart}/items/reorder` — atomic (day, position) reassignment

## Performances

- `PATCH  /api/v1/workouts/weeks/{weekStart}/items/{itemId}/performance` — summary mode; status state machine per PRD §4.4.1
- `PUT    /api/v1/workouts/weeks/{weekStart}/items/{itemId}/performance/sets` — strength only; switches to per_set mode
- `DELETE /api/v1/workouts/weeks/{weekStart}/items/{itemId}/performance/sets` — collapses sets back to summary

## Composite reads

- `GET    /api/v1/workouts/today?date=YYYY-MM-DD` — the supplied calendar day, with embedded items + performances. The `date` query parameter is required; the server does not infer "today" from a header or its own clock. Returns 400 on missing or malformed `date`.
- `GET    /api/v1/workouts/weeks/{weekStart}/summary` — per-day, per-theme, per-primary-region totals

## Error mapping

| Code | When |
| --- | --- |
| 400 | invalid IDs, validation failures (kind/unit/numeric/shape) |
| 404 | resource not found, no source week for copy |
| 409 | duplicate name; per-set ↔ summary guardrails; non-empty copy target |
| 422 | kind/weightType immutability; planning a soft-deleted exercise; per-set on a non-strength item |
