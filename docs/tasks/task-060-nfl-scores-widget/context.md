# task-060-nfl-scores-widget — Context

Companion to `plan.md`. Read this, then the one task brief you are executing.
`design.md` is the authority on *why*; `prd.md` on *what*.

## What is being built

- **`services/sports-service`** (new, 13th service): stateless Go service, no
  database, serving `GET /api/v1/sports/nfl/scoreboard` as one JSON:API
  `nfl-scoreboards` resource per NFL week. Read-through in-memory LRU (64) +
  singleflight over ESPN's undocumented scoreboard feed, with stale-on-error
  for 24 h.
- **`nfl-scores` dashboard widget**: week view with prev/next navigation,
  favorites pinned and starred, live polling, Sleeper box-score links.
- **Generic designer improvement**: `zod-form.tsx` renders
  `z.array(z.enum([...]))` as a checkbox group.

## Package dependency direction (backend)

```
cmd/main.go ──► config, espn, scoreboard, shared/go/{auth,logging,server}
espn ──► scoreboard (model, Provider, errors), sleeper
sleeper ──► stdlib only (+ time/tzdata)
scoreboard ──► stdlib, x/sync/singleflight, logrus, shared/go/server (REST only)
```

`scoreboard` must never import `espn` or `sleeper`.

## Key files to pattern-match against

| Need | Look at |
|---|---|
| Service wiring, auth subrouter | `services/weather-service/cmd/main.go` |
| Config env helper | `services/weather-service/internal/config/config.go` |
| Route registration, `server.WriteError`, `MarshalResponse` | `services/weather-service/internal/forecast/resource.go` |
| RestModel / Transform shape | `services/weather-service/internal/forecast/rest.go` |
| Handler test harness (mux router + null logger) | `services/account-service/internal/preference/resource_test.go` |
| Server helpers | `shared/go/server/{handler.go,response.go}` |
| Dockerfile | `services/weather-service/Dockerfile` |
| Deploy blocks | `deploy/compose/docker-compose.yml` (~88), `deploy/compose/nginx.conf` (~261), `deploy/k8s/weather-service.yaml`, `deploy/k8s/ingress.yaml` (~193, ~385) |
| CI matrix | `.forgejo/workflows/{pr-validation,main-build}.yml` (~62, ~102) |
| Widget definition + schema test | `frontend/src/lib/dashboard/widgets/weather.ts`, `frontend/src/lib/dashboard/__tests__/widgets/tasks-today.schema.test.ts` |
| Adapter with `@container` | `frontend/src/components/features/dashboard-widgets/weather-adapter.tsx` |
| API client / hook / types | `frontend/src/services/api/weather.ts`, `frontend/src/lib/hooks/api/use-weather.ts`, `frontend/src/types/models/weather.ts` |
| Widget test with mocked hook + tenant | `frontend/src/components/features/weather/__tests__/weather-widget.test.tsx` |
| Household timezone source | `frontend/src/components/features/calendar/calendar-grid.tsx:39-40` |
| Config form | `frontend/src/pages/dashboard-designer/zod-form.tsx` + `__tests__/zod-form.test.tsx` |

## Facts verified during planning (2026-12-05)

- **Zod 4.4.3 `.meta()`**: metadata is only readable from the exact schema it
  was attached to. `.meta()` after `.default()` lands on the default wrapper,
  which `unwrap()` discards. The widget schema must call `.meta()` on the array
  **before** `.default([])`. An array `.max(n)` is a `max_length` check, so
  `getStringMaxLength` already reads it. The array element is `_def.element`.
  `.refine()` adds a `custom` check and leaves `_def.type === "array"`.
- **Two widget-type fixtures** exist as independent copies:
  `shared/go/dashboard/fixtures/widget-types.json` (Go parity test) and
  `frontend/src/lib/dashboard/fixtures/widget-types.json` (TS parity test).
  Update both identically. `widget-registry.test.ts` also requires a registry
  entry for every `WIDGET_TYPES` member, so the type and the definition land
  in the same commit (plan Task 11).
- **`tools/verify.sh`** discovers Go modules by `find services shared/go -name go.mod`
  (no list to edit). It hard-codes `DOCKER_IMAGES` (~line 298) and the strings
  "12 services" / "all 12 service images" (~293, ~338). `tools/verify_test.sh`
  does not assert the count.
- "12 service(s)" also appears in `CLAUDE.md` (lines 3, 69) and
  `docs/verification.md` (~70, ~110, ~117).
- **UI primitives exist**: `components/ui/checkbox.tsx` (`onCheckedChange`,
  `aria-checked`), `components/ui/skeleton.tsx`, `components/ui/button.tsx`,
  `WidgetError({ message })`.
- **Versions**: Go `1.27.4`; `golang.org/x/sync v0.24.0` (indirect in every
  service today); `logrus v1.10.2`; `gorilla/mux v1.8.1`; `api2go v1.0.4`;
  React Query `^5.95`; Vitest `^5.1`.
- The worktree has **no `frontend/node_modules`**. Run `npm ci` in `frontend/`
  before the first frontend test (the verify.sh frontend leg runs it itself).

## Decisions locked in by the design (do not re-litigate)

1. Packages are `scoreboard` / `espn` / `sleeper`, not the PRD's `internal/nfl`.
2. `boxScoreUrl` is nullable. Unknown teams get no link, and the card renders as a `<div>`.
3. Not-found weeks are negatively cached for 6 h.
4. A syntactic bound (`week` 1..30, `seasonType` 1..3, `season` 2000..nowYear+1) gives 400. Absence from the calendar gives 404.
5. `fetchedAt`, `stale` and `isCurrent` live on `Result`, not on the cached model.
6. `isCurrent` for an explicit week comes from a peek at the cached current entry, with a calendar date-range fallback. It never triggers an upstream call.
7. `favoriteTeams` is `z.enum` over the 32 ESPN abbreviations.
8. The multi-select is generic, in `zod-form.tsx`.
9. The "This week" button keys off local nav state (`ref !== null`).
10. `time/tzdata` is embedded, because the alpine image has no zoneinfo.
11. TTLs are code constants.
12. The ESPN client has no throttle.
13. The frontend query key has no tenant or household segment, because the data is global.

## Decisions added by the plan

- **Off-season fallback (Review Focus 1).** When ESPN's echoed week is not in
  the flattened calendar, `Current()` still succeeds. It returns the block
  label (or `"Week N"`), prev/next nil, and empty games. `Week()` still
  returns 404 through its echo/calendar check.
- **Negative entry + upstream failure gives 404**, never stale-200 or 502
  (Review Focus 4).
- **Nav buttons are disabled while `isPlaceholderData`**, and "This week"
  survives the error state (Review Focus 2, 3).
- **`formatKickoff` survives an invalid IANA zone** by retrying without
  `timeZone` (Review Focus 5).
- **Header label:** `weekLabel`, with ` · {seasonTypeLabel}` appended only
  for seasonType 1 or 3.
- **Team list order** in the multi-select follows display name (Arizona …
  Washington).
- **Log fields:** a fetch logs `key`, `status` (`ok|not_found|error`),
  `duration_ms`, `cache` (`hit|miss|stale`) and `shared`. A skipped event logs
  `event_id` and `reason`, plus one `skipped` count per normalization.
- **ESPN client constructor:** `NewClient(baseURL, *http.Client, FieldLogger)`.
  A nil client means a 5 s timeout. Tests inject a short timeout.

## Gates

- Per task, run module-local `go build ./... && go test ./...` or the task's
  `npx vitest run …`.
- Branch: flagless `tools/verify.sh` must exit 0. The `shared/go/dashboard`
  change fans out to every image. Then run the three-reviewer code-review
  gate. Reviewers should see design §4.12 for the N/A DOM items.
