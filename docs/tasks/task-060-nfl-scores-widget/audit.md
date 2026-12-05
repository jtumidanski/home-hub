# Branch-end audit — task-060-nfl-scores-widget

Range: 401225164..33efc1c. Four reviewers ran in parallel; their sections are concatenated below.

---

# Plan Adherence — Tasks 1-6 (sports-service backend)

Range: 401225164fc68cd95d05f90b358080b0de2222b7..HEAD. Build: `go build ./...` PASS. Tests: `go test ./... -count=1` PASS (109 tests, 5 packages). `go vet` clean.

| Task | Status | Evidence |
|---|---|---|
| 1 module + domain model | DONE | go.work:13 adds ./services/sports-service; scoreboard/{state,model,builder,provider}.go; TestGameStateHelpers, TestBuilders |
| 2 Sleeper URL builder | DONE (ledgered DST row correction) | sleeper/{teams,url}.go; TestBoxScoreURL, TestTableCoversAllTeams, TestNewYorkLoadsWithoutSystemZoneinfo |
| 3 LRU cache + TTL | DONE | ttl.go consts match plan (30s/10m/6h/6h/4h/24h/64); TestCache, TestTTLFor |
| 4 Service/Processor | DONE (ledgered: unknown errors pass through) | processor.go: WithoutCancel + 5s timeout (:105,:12), StaleLimit (:95), duration_ms/shared fields (:76-78); go.mod has x/sync v0.24.0, logrus v1.10.2 |
| 5 ESPN adapter | DONE | espn/{types,normalize,client}.go; 6 fixtures in testdata; tests for final/live/malformed/navigation/off-season/time/client |
| 6 REST, config, main | DONE | resource.go:20 route GetNflScoreboard; rest.go:57 "nfl-scoreboards"; bounds season 2000..nowYear+1, seasonType 1-3, week 1-30 (resource.go:56-62); 502 "Scores Unavailable" (:95); cmd/main.go mirrors weather minus DB; go.mod has 0 database/gorm lines |

Completion: 6/6. Skipped: 0. Partial: 0.

Notes (non-blocking):
- Test function names differ slightly from plan (e.g. TestNormalizeWeekFinal etc. rather than one TestNormalize; TestClientRequests/Errors/WeekNotFound rather than TestClient). Coverage is equivalent.
- Task 6 plan lists `tenant` as a direct require; go.mod has it as indirect, which is acceptable because the code does not import it (plan said "plus model only if compiler demands").
- Ledgered parked minors (stale WARN field set, weak DST/test rows) are accepted and not re-raised.
- Did not run `-race` or verify.sh (controller's gate).

---

# Plan Audit (shard: Tasks 7-11) — task-060-nfl-scores-widget

Diff range: 401225164fc68cd95d05f90b358080b0de2222b7..HEAD. Ledgered rulings (T7 docker skip, T9 "LAR"/"SF" labels and aria-disabled) treated as accepted.

## Task completion

| Task | Status | Evidence |
|---|---|---|
| 7 Container/deploy/CI/docs | DONE | services/sports-service/Dockerfile COPYs model/tenant/logging/server/auth, matching go.mod replace list exactly (no database). compose block `hh-sports`, PORT+JWKS_URL only, nginx depends_on + `/api/v1/sports` block (nginx.conf). k8s sports-service.yaml and 2 ingress blocks (ingress.yaml:200,399). Both forgejo workflows have the filter and the matrix row. verify.sh DOCKER_IMAGES row, 13 wording (293, 339). docs/verification.md and CLAUDE.md 12 to 13. architecture.md has the list entry, the routing row and section 3.10a. Docs domain/rest/storage present; storage.md lists the N/A DOM items. certs .gitkeep/.gitignore, build-sports.sh, build-all.sh, test-all.sh, go.work. `bash tools/verify_test.sh` passes (16/0). Step 2 docker build skipped by ruling. |
| 8 Data layer | DONE | types/models/sports.ts, services/api/sports.ts, use-nfl-scoreboard.ts (select, refetchInterval, keepPreviousData, tenant-free keys), nfl-teams.ts, nfl-scoreboard.ts (constants, isLiveish grace boundary, sortGames non-mutating with id tiebreak, formatKickoff RangeError fallback). Three test files present and passing. |
| 9 zod-form array-of-enum | DONE | zod-form.tsx and tests changed. Designer suite passes. Labels and aria-disabled per ledger. |
| 10 Widget components | DONE | team-logo.tsx, nfl-game-card.tsx, nfl-scoreboard-widget.tsx. All exact copy strings present: "Previous week"/"Next week" aria-labels, "This week", "No games this week", "Scores may be delayed", "Bye: ", "Live", "Postponed", "Canceled", "Favorite team", box-score aria-label, "NFL scores unavailable", sr-only away/home. Nav buttons disabled on isPlaceholderData. Error branch also renders "This week" (Review Focus 3). Link has target/rel; non-link card has tabIndex=0. Tests present and passing. |
| 11 Register nfl-scores | DONE | nfl-scores.ts uses `.meta()` before `.default([])`, max 8, dedupe refine, title max 80, sizes 6x4 / 3x3 / 12x8, household scope. Adapter wraps in `@container h-full`. WIDGET_TYPES, registry, Go allowlist, types_test.go updated. Both fixtures byte-identical (`cmp` clean). Schema test passes. |

Completion: 5/5 tasks (100%). Skipped without approval: 0. Partial: 0.

## Build and test (targeted, this shard)

| Check | Result |
|---|---|
| vitest: src/lib/sports, services/api sports, dashboard-designer, features/sports, src/lib/dashboard | PASS, 30 files / 138 tests |
| `npx tsc --noEmit -p .` | PASS, no output |
| shared/go/dashboard `go test ./... -count=1` | PASS |
| services/dashboard-service `go test ./... -count=1` | PASS, 60 tests |
| `bash tools/verify_test.sh` | PASS, 16/0 |
| docker build, flagless verify | Not run, owned by the controller |

## Non-blocking observations

- nfl-scoreboard-widget.tsx: when `!attrs`, not error and not loading but `data` falsy, the skeleton is shown indefinitely. This is already parked from the Task 10 review.
- build-all.sh and test-all.sh follow weather's incomplete coverage. This is already parked from the Task 7 review.
- docs/verification.md still cites the nonexistent `.github/workflows/pr.yml`. This is pre-existing and also parked.

## Assessment

Plan Adherence: FULL for Tasks 7-11. Recommendation: READY_TO_MERGE, pending the controller's flagless verify, which also covers the Task 7 docker build.

---

# Backend Audit — sports-service

- **Service Path:** services/sports-service (+ shared/go/dashboard/types.go:32 allowlist line)
- **Range:** 401225164fc68cd95d05f90b358080b0de2222b7..HEAD
- **Build:** PASS (`go build ./...` clean)
- **Tests:** 109 passed, 0 failed (5 packages)
- **Overall:** PASS (APPROVED_WITH_FINDINGS)

Design context: stateless ESPN proxy, in-memory LRU cache, no GORM/DB/tenant entities by design (docs/tasks/task-060-nfl-scores-widget/design.md). Packages: scoreboard (domain-like; has model.go), espn (support: upstream client/normalizer), sleeper (support: URL/team helpers), config (support).

## Domain: scoreboard (model.go present)

| ID | Status | Evidence |
|----|--------|----------|
| DOM-01 | PASS | internal/scoreboard/builder.go:18,41 NewTeamLineBuilder/NewGameBuilder, fluent setters, Build() validation at :31,:56 |
| DOM-02 | N/A | No persistence; no entity.go by design (docs/storage.md) |
| DOM-03 | N/A | Same |
| DOM-04 | PASS | rest.go:64 Transform |
| DOM-05 | PASS | rest.go:92 TransformSlice defined; handler is single-resource, no inline list loop in resource.go |
| DOM-06 | PASS | processor.go:48 takes logrus.FieldLogger |
| DOM-07 | PASS | resource.go:86 passes d.Logger() |
| DOM-08 | N/A | Only GET route (resource.go:20); no POST/PATCH |
| DOM-09 | PASS | resource.go:103-108 Transform error checked |
| DOM-10 | N/A | No DB |
| DOM-11 | N/A | No DB; provider.go is an upstream interface (:15) |
| DOM-12 | PASS | No os.Getenv in resource.go; only config/config.go:20 |
| DOM-13 | PASS | resource.go:86 calls only scoreboard processor |
| DOM-14 | PASS | Handler calls processor only |
| DOM-15 | PASS | No db.Create/Save/Delete anywhere |
| DOM-16 | N/A | No writes |
| DOM-17 | PASS | resource.go:89-99: invalid->400, not found->404, upstream->502, else 500 (no 409 case applicable) |
| DOM-18 | PASS | rest.go:57-62 GetName/GetID/SetID |
| DOM-19 | N/A | No request models |
| DOM-20 | WARN | Table-driven in builder/state/ttl/espn/sleeper tests; resource_test, processor_test, cache_test, rest_test, config_test have no `tests := []struct` |

## Support packages
- espn: client.go:102 json.NewDecoder decodes upstream response body, not an inbound request (SUB-04 not applicable). No handlers.
- sleeper, config: helpers only.

## Security (service validates JWTs via shared middleware)
- SEC-01 PASS: cmd/main.go:26,33 sharedauth validator (JWKS) + middleware on /api/v1; no ParseUnverified in service.
- SEC-02 N/A: no revocation.
- SEC-03 N/A: no redirects.
- SEC-04 PASS: no hardcoded secrets; config.go:13-15 default URLs only.

## Summary
### Blocking
- none
### Non-Blocking
- DOM-20: resource_test.go, processor_test.go, cache_test.go, rest_test.go, config_test.go lack table-driven structure.

---

# Frontend Audit - task-060-nfl-scores-widget

- Scope: 23 frontend .ts/.tsx files in 401225164..HEAD (sports types/service/hook/lib, zod-form array-of-enum, sports components, nfl-scores widget def/registry/adapter, tests)
- Build: PASS (`npm run build`)
- Tests (targeted: sports, lib/sports, lib/dashboard, dashboard-designer, dashboard-widgets, sports service): 192 passed, 1 failed
- Overall: FAIL (test failure)

## Build & Test
Failing: `src/components/features/dashboard-widgets/__tests__/widget-container.test.tsx` > "nfl-scores title is font-heading and container-scaled" -> `expected 0 to be greater than 0` (line ~92, `querySelectorAll('[data-slot="card-title"]')`). The test iterates every entry in `widgetRegistry`; registering nfl-scores (widget-registry.ts:16,53) added a case. In the initial (loading) render, `nfl-scoreboard-widget.tsx:41-50` returns a Card with only Skeletons and no `CardTitle`, so the title query is empty. Regression introduced by this branch. Fix: render the `CardTitle` (with `font-heading text-lg @xl:text-2xl`) in the loading state, or otherwise satisfy the test.

## Anti-pattern checklist
| ID | Status | Evidence |
|----|--------|----------|
| FE-01 | FAIL (minor) | zod-form.tsx:294 `name={name as any}` (new array branch). Carries eslint-disable and copies 5 pre-existing identical casts (167,194,218,252,343), so non-blocking. No other `any` in scope. |
| FE-02 | PASS | nfl-game-card.tsx:44,89 use `cn()`; no string-concat classNames in grep. |
| FE-03 | PASS | `@/lib/api/client` imported only in services/api/sports.ts:1; no components. |
| FE-04 | PASS | No `z.` in components. Schema lives in lib/dashboard/widgets/nfl-scores.ts:7-16 (widget-definition convention, same as weather-tomorrow.ts/tasks-today.ts). |
| FE-05 | PASS | No `animate-spin`. Loading uses Skeleton (nfl-scoreboard-widget.tsx:44-48). `animate-pulse` live dot (nfl-game-card.tsx:73) is a decorative indicator with motion-reduce. |
| FE-06 | PASS | Only semantic tokens (bg-muted, text-muted-foreground, border-primary, destructive). Note: `text-[10px]` arbitrary size at team-logo.tsx:9 (not a color). |
| FE-07 | PASS | No push/splice/sort in non-test files by grep; sortGames in lib/sports/nfl-scoreboard.ts not flagged by grep. zod-form.tsx:310 builds new Set / filter (immutable). |
| FE-08 | PASS | Named exports only (grep `export default` empty). |
| FE-09 | PASS (justified) | use-nfl-scoreboard.ts:4 comment: data is global, no tenant. design.md:548-550 documents the deliberate omission. No `enabled: !!tenant?.id`. Deviation from the letter of the rule; backend endpoint is not tenant-scoped (design.md:415). |
| FE-10 | PASS (justified) | Same as FE-09; nflKeys has no tenant segment by design. |
| FE-11 | PASS | No `.catch(` in scope; errors via React Query `isError` -> WidgetError (nfl-scoreboard-widget.tsx:29-35). |

## Architecture
| ID | Status | Evidence |
|----|--------|----------|
| FE-12 | PASS | types/models/sports.ts NflScoreboard `{id, type, attributes}`. |
| FE-13 | PASS | sports.ts:5 uses direct-client pattern, same as weather.ts:5 (WeatherService does not extend BaseService). |
| FE-14 | PASS | use-nfl-scoreboard.ts:8-13 all keys `as const`. |
| FE-15 | N/A | No new react-hook-form forms; zod-form.tsx extends existing Controller/form.control pattern (zod-form.tsx:290-293). |
| FE-16 | PASS (convention) | Config schema in widget file with exported `NflScoresConfig` type (nfl-scores.ts:18), manual rather than z.infer; matches widget convention loosely. Non-blocking: manual type can drift from schema. |

## Styling
| ID | Status | Evidence |
|----|--------|----------|
| FE-19 | PASS | Interactive elements are `<a>`/`<Button>`; label at zod-form.tsx:314 has cursor-pointer. nfl-game-card.tsx:104 div has tabIndex but no onClick (non-interactive). |

## Testing
| ID | Status | Evidence |
|----|--------|----------|
| FE-17 | PASS | Tests: team-logo, nfl-game-card, nfl-scoreboard-widget, nfl-scoreboard, nfl-teams, sports service, nfl-scores.schema, zod-form. |
| FE-18 | PASS | No `__mocks__` for services in this repo area changed (services/api/__tests__ only). |

## Summary
Blocking:
- widget-container.test.tsx "nfl-scores title is font-heading and container-scaled" fails because loading state (nfl-scoreboard-widget.tsx:41-50) has no CardTitle.
Non-blocking:
- FE-01 zod-form.tsx:294 `as any` (follows file precedent).
- FE-16 NflScoresConfig hand-written rather than z.infer (nfl-scores.ts:18).
- FE-09/10 tenant omission is deliberate and documented; confirm acceptable.
Not run: full `npm test` (targeted subsets only, per instructions); other repo test failures unverified.

## Follow-up review: 8a289f3..c5eec24

- **Scope:** `git diff 8a289f3..c5eec24 -- frontend` (5 files): nfl-scoreboard-widget.tsx, nfl-scores-adapter.tsx, lib/dashboard/widgets/nfl-scores.ts, and the widget and schema tests.
- **Build:** PASS (`npm run build`).
- **Tests:** 1194 passed, 0 failed (`npm test -- --run`, 185 files). `--watchAll=false` is rejected by vitest, so `--run` was used.
- **Overall:** NEEDS-WORK (1 FAIL).

| ID | Status | Evidence |
|----|--------|----------|
| FE-01 | PASS | No `any` in the 3 source files. |
| FE-02 | FAIL | nfl-scoreboard-widget.tsx:103 builds className with a template string: `` `min-h-0 flex-1 gap-2 overflow-y-auto grid ${COLUMN_CLASSES[columns] ?? ...}` ``. It should use `cn()`, which is already imported in the same directory (nfl-game-card.tsx:41, :90). The file does not import `cn`. |
| FE-03 | PASS | No api/client import in the diff. |
| FE-04 | PASS | The Zod schema is in lib/dashboard/widgets/nfl-scores.ts:15, not in a component. |
| FE-05 | PASS | No `animate-spin`. |
| FE-06 | PASS | No hardcoded colors. |
| FE-07 | PASS | No state mutation. |
| FE-08 | PASS | Named exports only. |
| FE-09/10 | N/A | No hooks changed. |
| FE-11 | N/A | No `.catch` in the diff. |
| FE-12/13/14 | N/A | No types, services or query keys changed. |
| FE-15 | N/A | No form changed. |
| FE-16 | PASS (non-blocking) | `NflScoresConfig.columns` (nfl-scores.ts:21) is hand-written and duplicates the enum literals at :15. This can drift from the schema. Same convention as before. |
| FE-19 | PASS | The only interactive element added or changed is `<Button>` (widget:41). |
| FE-17 | PASS | Widget tests (:112-143) and schema tests (:34-42) cover the changes. |
| FE-18 | N/A | No service changes. |

### Requirement check (bug-this-week-button-and-columns.md)
- Item 1: the success-path condition is `ref !== null && !(attrs?.isCurrent ?? false)` (widget:48). The error branch still shows the button when `ref !== null` (widget:55). PASS.
- Item 2: the adapter defaults a missing `columns` to "auto" (adapter:9). The schema default is "auto" (nfl-scores.ts:15). The class map is static (widget:23-29). The empty-state message uses `col-span-full` (widget:106). Fixed counts collapse to one column below `@md`. PASS.

### Non-blocking
- The new "hides This week" test (test:126) was not run against the pre-fix code, as the implementer noted, so it has not been seen to fail. The `rerender` with a `makeBoard({isCurrent})` fixture does exercise the condition.
- `useNflScoreboard` uses `keepPreviousData` (use-nfl-scoreboard.ts:21). Clicking "Next week" from the current week therefore keeps `isCurrent: true` as placeholder data, so "This week" stays hidden until the new week loads. This is harmless, since navigation is disabled during placeholder data.
- A fixed `"4"` gives 4 columns from `@md` (448px), about 110px per card. That is probably cramped for `NflGameCard`. The thresholds were not checked visually. Consider `@xl` or higher for 3 and 4.
- The `?? COLUMN_CLASSES.auto` fallback (widget:103) is unreachable for the typed enum. It is acceptable as a guard for stored bad values.

### Blocking
- FE-02: nfl-scoreboard-widget.tsx:103, template-string className instead of `cn()`.
