# NFL Scores Dashboard Widget Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a stateless `sports-service` that serves one JSON:API `nfl-scoreboards` resource per NFL week (read-through cache over ESPN), and an `nfl-scores` dashboard widget that renders it with favorites, week navigation and Sleeper box-score links.

**Architecture:** `internal/scoreboard` owns the immutable domain model, the consumer-defined `Provider` interface, an in-memory LRU + singleflight `Service`, the per-request `Processor`, and the REST layer. `internal/espn` implements `scoreboard.Provider`; `internal/sleeper` is a pure URL builder. The frontend gets a generic array-of-enum branch in `zod-form.tsx`, a React Query hook with a state-dependent `refetchInterval`, and a widget registered in both the TS and Go allowlists.

**Tech Stack:** Go 1.27.4, gorilla/mux, jtumidanski/api2go, logrus, golang.org/x/sync/singleflight, `time/tzdata`; React + TypeScript, TanStack React Query v5, Zod v4 (4.4.3 installed), react-hook-form, Vitest + Testing Library, Tailwind container queries.

**Spec:** `docs/tasks/task-060-nfl-scores-widget/design.md` (PRD: `prd.md`). Section refs below (§4.6 etc.) point into design.md; FR-n into prd.md. Read `context.md` in the same folder first.

## Global Constraints

- New module path: `github.com/jtumidanski/home-hub/services/sports-service`, `go 1.27.4`, added to `go.work`.
- sports-service must NOT require `shared/go/database` or GORM. No `DB_*` env vars. No migrations.
- `golang.org/x/sync` is a direct dependency at exactly `v0.24.0`.
- Upstream: `http.Client{Timeout: 5 * time.Second}`, header `User-Agent: home-hub/1.0`, default base URL `https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard`, env `NFL_PROVIDER_BASE_URL`. Query params `seasontype`, `week`, `dates` built from ints only.
- Cache capacity 64. TTLs: live 30 s, upcoming/current 10 min, settled 6 h, not-found 6 h, kickoff grace 4 h, stale limit 24 h. Code constants, not env.
- Route `GET /api/v1/sports/nfl/scoreboard`; resource type `nfl-scoreboards`; id `{season}-{seasonType}-{week}`.
- Nullable REST fields are pointers WITHOUT `omitempty` (serialize as `null`); `games` and `teamsOnBye` always serialize as `[]`.
- Widget: type `nfl-scores`, displayName `NFL Scores`, description `This week's NFL games and scores`, defaultSize `{w: 6, h: 4}`, minSize `{w: 3, h: 3}`, maxSize `{w: 12, h: 8}`, `dataScope: "household"`.
- Query key has no tenant/household segment: `["sports", "nfl", "scoreboard", season?, seasonType?, week?]` (design §5.2 — deliberate).
- Frontend refetch: 60 000 ms when live-ish, else 600 000 ms.
- No absolute home paths under `docs/`.
- The worktree has no `frontend/node_modules`; run `cd frontend && npm ci` once before the first frontend task.
- Go tests are table-driven (DOM-20). Processors take `logrus.FieldLogger` (DOM-06) and are built per request (DOM-07).

## Review Focus

1. **Off-season current week** — between the Super Bowl and preseason, ESPN's default scoreboard reports a season type/week with no matching calendar entry (e.g. type 4 "Off Season"). Expected: 200 with `games: []`, a sensible label, `previous`/`next` null — not a 502 or a builder error. Test in Task 5.
2. **Rapid prev/next clicks during `keepPreviousData`** — while the next week loads, `data.next` still belongs to the old week, so a second click would skip or repeat a week. Expected: prev/next are disabled while `isPlaceholderData` is true. Test in Task 10.
3. **Navigated week fails to load** — an error with no data renders `WidgetError`; the user must still be able to get back. Expected: the "This week" button is rendered alongside the error when `ref !== null`. Test in Task 10.
4. **Upstream failure when the only cache entry is a negative (not-found) entry** — Expected: 404 `ErrWeekNotFound`, never a stale 200 with an empty scoreboard and never a 502. Test in Task 4.
5. **Invalid or missing household timezone** — `Intl.DateTimeFormat` throws `RangeError` on an unknown IANA zone. Expected: `formatKickoff` falls back to the browser zone rather than crashing the widget. Test in Task 8.

---

## File Structure

```
services/sports-service/
  go.mod, go.sum, Dockerfile, README.md, certs/.gitkeep, certs/.gitignore
  cmd/main.go                                  (Task 6)
  internal/config/config.go                    (Task 6)
  internal/scoreboard/state.go, model.go, builder.go, provider.go   (Task 1)
  internal/scoreboard/cache.go, ttl.go         (Task 3)
  internal/scoreboard/processor.go             (Task 4)
  internal/scoreboard/rest.go, resource.go     (Task 6)
  internal/sleeper/teams.go, url.go            (Task 2)
  internal/espn/types.go, normalize.go, client.go, testdata/*.json  (Task 5)
  docs/domain.md, docs/rest.md, docs/storage.md (Task 7)
frontend/src/
  types/models/sports.ts, services/api/sports.ts, lib/hooks/api/use-nfl-scoreboard.ts,
  lib/sports/nfl-teams.ts, lib/sports/nfl-scoreboard.ts         (Task 8)
  pages/dashboard-designer/zod-form.tsx                          (Task 9)
  components/features/sports/{team-logo,nfl-game-card,nfl-scoreboard-widget}.tsx (Task 10)
  lib/dashboard/widgets/nfl-scores.ts, components/features/dashboard-widgets/nfl-scores-adapter.tsx,
  lib/dashboard/{widget-types,widget-registry}.ts, lib/dashboard/fixtures/widget-types.json (Task 11)
shared/go/dashboard/{types.go,types_test.go,fixtures/widget-types.json}  (Task 11)
deploy/, .forgejo/, scripts/, tools/verify.sh, docs/, CLAUDE.md          (Task 7)
```

Backend order: 1 → 2 → 3 → 4 → 5 → 6 → 7. Frontend order: 8 → 9 → 10 → 11. The two tracks are independent; Task 11 is the only one that touches `shared/`.

---

### Task 1: sports-service module + scoreboard domain model

**Files:**
- Create: `services/sports-service/go.mod`, `services/sports-service/internal/scoreboard/{state.go,model.go,builder.go,provider.go}`
- Test: `services/sports-service/internal/scoreboard/{state_test.go,builder_test.go}`
- Modify: `go.work` (add `./services/sports-service` in sorted position, after `shopping-service`)

**Interfaces:**
- Produces (package `scoreboard`):
  - `type GameState string` with consts `StateScheduled="scheduled"`, `StateInProgress="in_progress"`, `StateHalftime="halftime"`, `StateDelayed="delayed"`, `StateFinal="final"`, `StatePostponed="postponed"`, `StateCanceled="canceled"`; methods `IsLive() bool`, `IsSettled() bool`.
  - `type WeekRef struct{ Season, SeasonType, Week int }` (exported fields, comparable); `func (r WeekRef) IsZero() bool`; `func (r WeekRef) String() string` → `"2026-2-13"`.
  - `type CalendarWeek struct{ Ref WeekRef; Label, SeasonTypeLabel string; Start, End time.Time }`.
  - `TeamLine` accessors: `Abbreviation() string, Name() string, DisplayName() string, LogoURL() *string, Record() *string, Score() *int, Winner() *bool`.
  - `Game` accessors: `Id() string, Kickoff() time.Time, State() GameState, StatusDetail() string, Period() *int, DisplayClock() *string, Away() TeamLine, Home() TeamLine, Venue() *string, Broadcast() *string, BoxScoreURL() *string, ESPNURL() *string`.
  - `Scoreboard` accessors: `Week() CalendarWeek, Previous() *WeekRef, Next() *WeekRef, TeamsOnBye() []string, Games() []Game, Calendar() []CalendarWeek` (slice accessors return copies).
  - Builders, fluent, each `Build() (T, error)`:
    - `NewTeamLineBuilder()` — `SetAbbreviation, SetName, SetDisplayName, SetLogoURL(*string), SetRecord(*string), SetScore(*int), SetWinner(*bool)`.
    - `NewGameBuilder()` — `SetId, SetKickoff, SetState, SetStatusDetail, SetPeriod(*int), SetDisplayClock(*string), SetAway(TeamLine), SetHome(TeamLine), SetVenue, SetBroadcast, SetBoxScoreURL, SetESPNURL` (all `*string`).
    - `NewBuilder()` (scoreboard) — `SetWeek(CalendarWeek), SetPrevious(*WeekRef), SetNext(*WeekRef), SetTeamsOnBye([]string), SetGames([]Game), SetCalendar([]CalendarWeek)`.
  - Sentinel build errors: `ErrInvalidWeek`, `ErrMissingGameID`, `ErrMissingKickoff`, `ErrMissingTeam`.
  - `provider.go`: `type Provider interface { Current(ctx context.Context) (Scoreboard, error); Week(ctx context.Context, ref WeekRef) (Scoreboard, error) }` and `ErrInvalidRequest`, `ErrWeekNotFound`, `ErrUpstream` with the messages in design §4.3.

- [ ] **Step 1: Write the failing tests**

`state_test.go` — `TestGameStateHelpers`, table over all 7 states: `IsLive` true exactly for in_progress/halftime/delayed; `IsSettled` true exactly for final/postponed/canceled; scheduled is neither.

`builder_test.go` — `TestBuilders`, table:
- scoreboard with zero `WeekRef` → `ErrInvalidWeek`; with `WeekRef{0,2,13}` → `ErrInvalidWeek`.
- game with empty id → `ErrMissingGameID`; zero kickoff → `ErrMissingKickoff`; zero-value away or home `TeamLine` (empty abbreviation) → `ErrMissingTeam`.
- team line with empty abbreviation → `ErrMissingTeam`.
- valid scoreboard with nil `teamsOnBye`/`games` → `TeamsOnBye()` and `Games()` return non-nil empty slices.
- mutation safety: appending to the slice returned by `Games()` does not change a second `Games()` call's length.

- [ ] **Step 2: Run to verify they fail**

Run: `cd services/sports-service && go test ./internal/scoreboard/ -v`
Expected: FAIL (package/symbols undefined).

- [ ] **Step 3: Implement**

`go.mod` starts with module path + `go 1.27.4` and no requires; let `GOWORK=off go mod tidy` fill them in as later tasks import things (this task needs only stdlib). Model fields are unexported (design §4.2); builders copy slices on `Build()`.

- [ ] **Step 4: Run to verify they pass**

Run: `cd services/sports-service && go test ./internal/scoreboard/ -v && go vet ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go.work services/sports-service
git commit -m "feat(sports-service): module scaffold and scoreboard domain model"
```

---

### Task 2: Sleeper box-score URL builder

**Files:**
- Create: `services/sports-service/internal/sleeper/{teams.go,url.go}`
- Test: `services/sports-service/internal/sleeper/url_test.go`

**Interfaces:**
- Produces (package `sleeper`):
  - `type TeamRef struct{ ESPNAbbr, Nickname string }`
  - `func BoxScoreURL(away, home TeamRef, kickoff time.Time) (string, bool)` — returns `("", false)` when either abbreviation is not in the table.
  - unexported `var espnToSleeper map[string]string` — 32 ESPN abbreviations lowercased (`ARI ATL BAL BUF CAR CHI CIN CLE DAL DEN DET GB HOU IND JAX KC LAC LAR LV MIA MIN NE NO NYG NYJ PHI PIT SEA SF TB TEN` → lowercase) plus `"WSH": "was"` plus defensive `"WAS": "was"`. Explicit literal map, not computed.

- [ ] **Step 1: Write the failing test** — `TestBoxScoreURL`, table:

| case | away | home | kickoff (UTC) | want |
|---|---|---|---|---|
| PRD acceptance | `{KC, Chiefs}` | `{LAR, Rams}` | `2026-12-04T01:15:00Z` | `https://sleeper.com/nfl/scores/kc-chiefs-lar-rams-2026-12-03`, true |
| WSH override | `{WSH, Commanders}` | `{DAL, Cowboys}` | `2026-11-29T18:00:00Z` | `.../was-commanders-dal-cowboys-2026-11-29`, true |
| digits nickname | `{SF, 49ers}` | `{SEA, Seahawks}` | `2026-10-04T20:25:00Z` | `.../sf-49ers-sea-seahawks-2026-10-04`, true |
| multi-word + junk | `{NYG, " Big  Blue! "}` | `{NE, Patriots}` | `2026-10-04T17:00:00Z` | `.../nyg-big-blue-ne-patriots-2026-10-04`, true |
| unknown team | `{AFC, AFC}` | `{NFC, NFC}` | any | `""`, false |
| DST end (Nov 1 2026 06:00 UTC = Nov 1 01:00 EST) | `{KC, Chiefs}` | `{DEN, Broncos}` | `2026-11-01T04:30:00Z` | date `2026-10-31` |

Plus `TestTableCoversAllTeams`: for each of the 32 ESPN abbreviations, `BoxScoreURL({abbr,"x"},{"KC","Chiefs"},t)` returns ok=true and the URL starts with `https://sleeper.com/nfl/scores/<sleeperToken>-x-kc-chiefs-`; `len(espnToSleeper) == 33`.

Plus `TestNewYorkLoadsWithoutSystemZoneinfo`: `t.Setenv("ZONEINFO", "/nonexistent")`, then `time.LoadLocation("America/New_York")` returns no error (proves `time/tzdata` is linked).

- [ ] **Step 2: Run to verify it fails** — `cd services/sports-service && go test ./internal/sleeper/ -v` → FAIL.

- [ ] **Step 3: Implement** in `url.go`: `import _ "time/tzdata"`; package-level `newYork` loaded once (panic on error at init — embedded data cannot be missing). Nickname token: lowercase, trim, collapse whitespace runs to `-`, drop chars outside `[a-z0-9-]`. Date: `kickoff.In(newYork).Format("2006-01-02")`. Format `https://sleeper.com/nfl/scores/{away}-{awayNick}-{home}-{homeNick}-{date}`.

- [ ] **Step 4: Run to verify it passes** — same command → PASS.

- [ ] **Step 5: Commit** — `git commit -m "feat(sports-service): sleeper box score URL builder"`

---

### Task 3: LRU cache and TTL policy

**Files:**
- Create: `services/sports-service/internal/scoreboard/{cache.go,ttl.go}`
- Test: `services/sports-service/internal/scoreboard/{cache_test.go,ttl_test.go}`

**Interfaces:**
- Consumes: `Scoreboard`, `Game`, `GameState.IsLive`, builders (Task 1).
- Produces (unexported unless stated):
  - Exported consts: `LiveTTL = 30*time.Second`, `UpcomingTTL = 10*time.Minute`, `SettledTTL = 6*time.Hour`, `NotFoundTTL = 6*time.Hour`, `KickoffGrace = 4*time.Hour`, `StaleLimit = 24*time.Hour`, `CacheCapacity = 64`.
  - `func ttlFor(sb Scoreboard, isCurrentKey bool, now time.Time) time.Duration` — design §4.7 rules 1–4 in order.
  - `type cacheKey struct{ current bool; ref WeekRef }`; `func (k cacheKey) String() string` → `"current"` or `ref.String()`; `func currentKey() cacheKey`; `func weekKey(r WeekRef) cacheKey`.
  - `type entry struct{ sb Scoreboard; notFound bool; fetchedAt, expiresAt time.Time }`
  - `func newCache(capacity int) *cache`; `(c *cache) get(k cacheKey, now time.Time) (e entry, fresh bool, ok bool)` (bumps recency); `(c *cache) peek(k cacheKey) (entry, bool)` (no bump); `(c *cache) put(k cacheKey, e entry)`. `container/list` + map + `sync.Mutex`; expired entries are NOT removed.

- [ ] **Step 1: Write the failing tests**

`ttl_test.go` — `TestTTLFor`, table with `now = 2026-12-06T18:00:00Z`; build scoreboards with a helper `sbWith(states ...gameAt)`:
- one in_progress game, isCurrent=false → `LiveTTL`
- one halftime + rest final, isCurrent=true → `LiveTTL` (live beats current)
- scheduled with kickoff `now-1h` → `LiveTTL`
- scheduled with kickoff exactly `now` → `LiveTTL`; kickoff `now-4h` exactly → NOT live (falls to later rules)
- all final, isCurrent=true → `UpcomingTTL`
- scheduled with kickoff `now+2h`, isCurrent=false → `UpcomingTTL`
- all final/postponed/canceled, isCurrent=false → `SettledTTL`
- empty games, isCurrent=false → `SettledTTL`
- scheduled with kickoff `now-5h` (stuck), isCurrent=false → `SettledTTL`

`cache_test.go` — `TestCache`, cases:
- put 65 distinct week keys into a cap-64 cache → first-inserted key's `peek` is absent, 65th present.
- put k1..k64, `get(k1)`, put k65 → k1 retained, k2 evicted (recency bump).
- entry with `expiresAt = now-1s` → `get` returns ok=true, fresh=false (expired retained).
- `peek` does not bump: put k1..k64, `peek(k1)`, put k65 → k1 evicted.
- `currentKey().String() == "current"`, `weekKey(WeekRef{2026,2,13}).String() == "2026-2-13"`.

- [ ] **Step 2: Run to verify they fail** — `cd services/sports-service && go test ./internal/scoreboard/ -run 'TestTTLFor|TestCache' -v` → FAIL.
- [ ] **Step 3: Implement** per signatures above; mutex held only for map/list ops.
- [ ] **Step 4: Run to verify they pass** — same command (add `-race`) → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(sports-service): LRU cache and TTL policy"`

---

### Task 4: Service and Processor (cache, singleflight, stale-on-error)

**Files:**
- Create: `services/sports-service/internal/scoreboard/processor.go`
- Test: `services/sports-service/internal/scoreboard/processor_test.go` (also defines `fakeProvider` and `fakeClock` reused by Task 6's resource test)
- Modify: `services/sports-service/go.mod` (add `golang.org/x/sync v0.24.0`, `github.com/sirupsen/logrus` at the repo's version `v1.10.2`)

**Interfaces:**
- Consumes: Task 1 model/provider/errors; Task 3 cache/ttl.
- Produces:
  - `type Service struct{ … }` — holds provider, `*cache`, `singleflight.Group`, `now func() time.Time`.
  - `func NewService(p Provider, now func() time.Time) *Service`; `func (s *Service) Now() time.Time`.
  - `type Request struct{ Ref *WeekRef }` (nil = current week).
  - `type Result struct{ Scoreboard Scoreboard; FetchedAt time.Time; Stale bool; IsCurrent bool }`
  - `func NewProcessor(l logrus.FieldLogger, ctx context.Context, svc *Service) *Processor`
  - `func (p *Processor) Get(req Request) (Result, error)` — returns errors wrapping `ErrWeekNotFound` / `ErrUpstream` (use `errors.Is`).

- [ ] **Step 1: Write the failing tests** — `fakeProvider` records call counts per key, returns configured `(Scoreboard, error)` per key, and optionally blocks on a `chan struct{}`. `fakeClock` has `Now()` and `Advance(d)`. `TestProcessorGet`, table/subtests:
- **miss then hit:** two `Get(current)` calls → provider `Current` called once; second result `Stale=false`, `IsCurrent=true`, `FetchedAt` = clock at first call.
- **refetch after expiry:** advance clock past `UpcomingTTL` → second call hits provider again.
- **singleflight:** provider blocks; 10 goroutines call `Get` for the same week; release; provider called exactly once; all 10 get the same week.
- **canceled caller does not cancel shared fetch:** goroutine A calls with an already-canceled `ctx`, B with background ctx, provider blocks then checks `ctx.Err()` is nil when released → both succeed.
- **stale under 24h:** populate, advance 2h (expired), provider returns `ErrUpstream` → `Stale=true`, original `FetchedAt`, no error.
- **stale over 24h:** populate, advance 25h, provider errors → `errors.Is(err, ErrUpstream)`.
- **no cache + upstream error** → `ErrUpstream`.
- **negative caching:** provider returns `ErrWeekNotFound` for week 29 → two `Get`s inside 6h → provider called once, both `ErrWeekNotFound`.
- **negative entry + upstream failure (Review Focus 4):** week 29 not-found cached, advance 7h, provider now returns `ErrUpstream` → `errors.Is(err, ErrWeekNotFound)`.
- **current write-through:** `Get(current)` (current week = 2026-2-13) then `Get(Ref{2026,2,13})` → provider `Week` never called; `IsCurrent=true`.
- **IsCurrent via peek:** current cached as week 13; `Get(Ref 12)` → `IsCurrent=false`.
- **IsCurrent via date fallback:** no current entry; provider returns week 13 whose `CalendarWeek.Start <= now < End` → `IsCurrent=true`; same with `now >= End` → false.

- [ ] **Step 2: Run to verify they fail** — `cd services/sports-service && go test ./internal/scoreboard/ -run TestProcessorGet -race -v` → FAIL.

- [ ] **Step 3: Implement** the design §4.8 flow:
  1. `get(k)` fresh → return (notFound → `ErrWeekNotFound`); debug log `cache=hit`.
  2. `group.Do(k.String(), fetch)`; `fetch` uses `context.WithTimeout(context.WithoutCancel(p.ctx), 5*time.Second)`; on success `put` with `ttlFor(sb, k.current, now)`; for the current key also `put(weekKey(sb.Week().Ref), …)` with `ttlFor(sb, false, now)`; on `ErrWeekNotFound` put a `notFound` entry with `NotFoundTTL`. Info log fields: `key`, `status` (`ok`|`not_found`|`error`), `duration_ms`, `cache=miss`, `shared`.
  3. On `ErrUpstream`: use the entry captured before the fetch (via `peek`); if it is `notFound` → `ErrWeekNotFound`; else if `now-fetchedAt < StaleLimit` → `Stale=true`, WARN with `cache=stale`; else `ErrUpstream`.
  4. `IsCurrent` per design §4.8 item 4.
  Promote `golang.org/x/sync` to a direct require via `GOWORK=off go mod tidy`; confirm the version stays `v0.24.0`.

- [ ] **Step 4: Run to verify they pass** — same command → PASS, no race reports.
- [ ] **Step 5: Commit** — `git commit -m "feat(sports-service): scoreboard processor with singleflight and stale-on-error"`

---

### Task 5: ESPN adapter (DTOs, normalization, client, fixtures)

**Files:**
- Create: `services/sports-service/internal/espn/{types.go,normalize.go,client.go}`
- Create: `services/sports-service/internal/espn/testdata/{current.json,week-final.json,live.json,malformed.json,postseason-boundary.json,offseason.json}`
- Test: `services/sports-service/internal/espn/{normalize_test.go,client_test.go}`

**Interfaces:**
- Consumes: `scoreboard` builders, `WeekRef`, `CalendarWeek`, `GameState` consts, `ErrUpstream`, `ErrWeekNotFound` (Task 1); `sleeper.BoxScoreURL`, `sleeper.TeamRef` (Task 2).
- Produces:
  - `func NewClient(baseURL string, hc *http.Client, l logrus.FieldLogger) *Client` — `hc == nil` → `&http.Client{Timeout: 5 * time.Second}`.
  - `(c *Client) Current(ctx) (scoreboard.Scoreboard, error)` and `(c *Client) Week(ctx, scoreboard.WeekRef) (scoreboard.Scoreboard, error)` — `*Client` satisfies `scoreboard.Provider` (add `var _ scoreboard.Provider = (*Client)(nil)`).
  - unexported `func normalize(l logrus.FieldLogger, r scoreboardResponse) (scoreboard.Scoreboard, error)`; `func parseESPNTime(s string) (time.Time, error)`.

- [ ] **Step 1: Capture fixtures**

```bash
cd services/sports-service/internal/espn/testdata
curl -sf -A 'home-hub/1.0' 'https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard' > current.json
curl -sf -A 'home-hub/1.0' 'https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard?seasontype=2&week=12&dates=2026' > week-final.json
```

Trim each to ≤4 events with `jq` (keep `leagues[0].calendar`, `season`, `week`, `events[0:4]`; drop everything else). Hand-derive from `week-final.json`:
- `live.json`: events with `status.type.name` = `STATUS_IN_PROGRESS` (`state: "in"`, period 3, clock `"4:12"`, scores `"14"`/`"10"`), `STATUS_HALFTIME`, `STATUS_RAIN_DELAY`, `STATUS_POSTPONED`, `STATUS_CANCELED`, and one `STATUS_WEIRD_NEW` with `completed: true` and `state: "in"`; one competitor with team `{abbreviation:"AFC", name:"AFC"}`.
- `malformed.json`: 1 good event + events missing `id`, with `date: "garbage"`, with one competitor, with two `homeAway: "home"`.
- `postseason-boundary.json`: `current.json`'s calendar with `season.type=2`, `week.number=18`.
- `offseason.json`: `current.json`'s calendar, `season.type=4`, `week.number=1`, `events: []`.

If the network is unavailable, author fixtures by hand from the FR-4 field list (calendar `value`s are strings; dates use the `2026-12-04T01:15Z` layout).

- [ ] **Step 2: Write the failing tests**

`normalize_test.go` — `TestNormalize`, table over fixtures, asserting:
- `week-final.json`: `Week().Ref == {2026,2,12}`, `Label == "Week 12"`, `SeasonTypeLabel == "Regular Season"`; `Previous == {2026,2,11}`, `Next == {2026,2,13}`; every game final with non-nil int scores and exactly one `Winner()==true`; `Period()`/`DisplayClock()` nil; `BoxScoreURL` non-nil and starts with `https://sleeper.com/nfl/scores/`; `TeamsOnBye` sorted.
- `live.json`: state mapping per FR-7 (in_progress / halftime / delayed / postponed / canceled); `STATUS_WEIRD_NEW` + `completed:true` → `final`; in_progress has `Period()==3`, `DisplayClock()=="4:12"`, scores 14/10, `Winner()` nil; halftime has scores but nil period; postponed/canceled have nil scores; AFC game has `BoxScoreURL()==nil`.
- `malformed.json`: exactly 1 game returned, no error; logger hook (`logrus/hooks/test`) records ≥4 WARN entries carrying `event_id`/`reason`.
- `postseason-boundary.json`: `Next == {2026,3,1}`.
- Calendar flatten: preseason week 1 → `Previous == nil`; last preseason → `Next == {season,2,1}`; last postseason → `Next == nil` (drive via a helper that normalizes `current.json` with `season`/`week` overridden).
- `offseason.json` (Review Focus 1): no error, `Games()` empty, `Previous`/`Next` nil, `Week().Label` non-empty (the Off Season block's label, else `"Week 1"`).
- `TestParseESPNTime`: `"2026-12-04T01:15Z"` and `"2026-12-04T01:15:00Z"` both → `2026-12-04 01:15:00 UTC`; `"garbage"` → error.

`client_test.go` — `TestClient` with `httptest.Server`:
- request carries `User-Agent: home-hub/1.0`; `Week({2026,2,12})` sends exactly `seasontype=2&week=12&dates=2026` (compare `r.URL.Query()` to `url.Values`); `Current` sends no query.
- 500 response, bad JSON, and a handler sleeping 200ms with `hc.Timeout = 50ms` → `errors.Is(err, scoreboard.ErrUpstream)`.
- `Week({2026,2,12})` served `current.json` (echo week ≠ 12) → `ErrWeekNotFound`.
- `Week({2026,2,25})` served a response that echoes week 25 but the calendar lacks it → `ErrWeekNotFound`.

- [ ] **Step 3: Run to verify they fail** — `cd services/sports-service && go test ./internal/espn/ -v` → FAIL.

- [ ] **Step 4: Implement** per design §4.4. DTOs only cover FR-4 fields + `competitors[].winner`, `team.name`, `events[].links[] {rel []string, href}`; optional fields are pointers. Calendar block/entry `value` and dates parsed with `strconv.Atoi` / `parseESPNTime`, unparseable entries skipped, "Off Season" (no entries) skipped from the flattened list. Off-season fallback when the echoed `(seasonType, week)` is not in the flattened list: `CalendarWeek{Ref, Label: <matching block label> or "Week N", SeasonTypeLabel: <block label> or ""}`, prev/next nil. Nickname for Sleeper = `team.name`, fallback `shortDisplayName`. Broadcast = dedup of `broadcasts[].names[]` joined `", "`, empty → nil. `espnUrl` = first link whose `rel` contains `"summary"`. Log skipped-event summary once (`skipped` field). All transport/status/decode errors → `fmt.Errorf("%w: …", scoreboard.ErrUpstream)`.

- [ ] **Step 5: Run to verify they pass** — same command → PASS.
- [ ] **Step 6: Commit** — `git commit -m "feat(sports-service): ESPN provider adapter with recorded fixtures"`

---

### Task 6: REST layer, config and main wiring

**Files:**
- Create: `services/sports-service/internal/scoreboard/{rest.go,resource.go}`, `services/sports-service/internal/config/config.go`, `services/sports-service/cmd/main.go`
- Test: `services/sports-service/internal/scoreboard/{rest_test.go,resource_test.go}`, `services/sports-service/internal/config/config_test.go`
- Modify: `services/sports-service/go.mod` (shared `auth`, `logging`, `server`, `tenant`, plus `model` only if the compiler demands it; `gorilla/mux v1.8.1`, `jtumidanski/api2go v1.0.4`; matching `replace` lines `=> ../../shared/go/<name>`)

**Interfaces:**
- Consumes: `Service`, `Processor`, `Request`, `Result`, errors (Task 4); `espn.NewClient` (Task 5).
- Produces:
  - `type RestModel struct` — `Id string \`json:"-"\``; attributes exactly PRD §5 with json names `season, seasonType, seasonTypeLabel, week, weekLabel, startDate, endDate, isCurrent, previous, next, teamsOnBye, fetchedAt, stale, games`; `GetName() == "nfl-scoreboards"`, `GetID()`, `SetID(string) error`.
  - `type WeekRefRest struct{ Season, SeasonType, Week int }` (json `season, seasonType, week`); `type GameRest` (json `id, kickoff, state, statusDetail, period, displayClock, away, home, venue, broadcast, boxScoreUrl, espnUrl`); `type TeamRest` (json `abbreviation, name, displayName, logoUrl, record, score, winner`).
  - `func Transform(r Result) (RestModel, error)`; `func TransformSlice(rs []Result) ([]RestModel, error)`.
  - `func InitializeRoutes(svc *Service) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router)` registering `/sports/nfl/scoreboard` GET as `"GetNflScoreboard"`.
  - `config.Config{ Port, JWKSURL, NFLProviderBaseURL string }`, `config.Load() Config` — defaults `8080`, `http://auth-service:8080/api/v1/auth/.well-known/jwks.json`, ESPN URL.

- [ ] **Step 1: Write the failing tests**

`rest_test.go` — `TestTransform`: marshal `Transform(result)` with `json.Marshal` and assert on the raw JSON: `"period":null`, `"displayClock":null`, `"winner":null` present for a scheduled game; `"boxScoreUrl":null` when nil; `"teamsOnBye":[]` and `"games":[]` for an empty week; `"previous":null` when nil; `GetID() == "2026-2-13"`; timestamps UTC RFC 3339 (`"kickoff":"2026-12-04T01:15:00Z"`).

`resource_test.go` — `TestScoreboardHandler`: router = `mux.NewRouter()`; `InitializeRoutes(svc)(nullLogger, server.GetServerInformation(), router)`; `svc = NewService(fakeProvider, fakeClock.Now)` with clock at `2026-12-06T18:00:00Z`. Table (`path → status`, plus body checks):
- `/sports/nfl/scoreboard` → 200; body `data.type == "nfl-scoreboards"`, `data.id == "2026-2-13"`, `attributes.games[0].period` key present and null.
- `?season=2026&seasonType=2&week=12` → 200, id `2026-2-12`.
- `?season=2026&week=12` → 400; `?season=x&seasonType=2&week=1` → 400.
- bounds → 400: `seasonType=0`, `seasonType=4`, `week=0`, `week=31`, `season=1999`, `season=2028`; boundary passes: `season=2027` (nowYear+1), `week=30` (provider returns not-found → 404).
- provider `ErrWeekNotFound` → 404 with title `Week Not Found`; provider `ErrUpstream` (no cache) → 502 title `Scores Unavailable`; provider `errors.New("boom")` → 500.
- error bodies are JSON:API (`errors[0].status` present).

`config_test.go` — `TestLoad`: no env → the three defaults; `t.Setenv("NFL_PROVIDER_BASE_URL", "http://x")` → overridden.

- [ ] **Step 2: Run to verify they fail** — `cd services/sports-service && go test ./... -v` → FAIL.

- [ ] **Step 3: Implement**
  - `resource.go`: `parseRequest(r *http.Request, now time.Time) (Request, error)` — none of the three → `Request{}`; some → `ErrInvalidRequest` with detail `"season, seasonType and week must be supplied together"`; ints via `strconv.Atoi`; bounds per design §4.9 with `nowYear` = `now.In(America/New_York).Year()` (add `import _ "time/tzdata"` in this package). Handler: `NewProcessor(d.Logger(), r.Context(), svc).Get(req)`; error mapping via `errors.Is` → `server.WriteError` with titles `"Invalid Parameters"` (400), `"Week Not Found"` (404), `"Scores Unavailable"` (502), `"Internal Server Error"` (500); success via `server.MarshalResponse[RestModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)`. No `tenantctx.MustFromContext` call.
  - `main.go`: mirror `services/weather-service/cmd/main.go` minus database/refresh: `logging.NewLogger()`, `config.Load()`, `logging.InitTracing(l, "sports-service")`, `espn.NewClient(cfg.NFLProviderBaseURL, nil, l)`, `scoreboard.NewService(client, time.Now)`, `sharedauth.NewValidator(l, cfg.JWKSURL)`, `/api/v1` subrouter with `sharedauth.Middleware`, `scoreboard.InitializeRoutes(svc)(l, si, api)`.
  - `GOWORK=off go mod tidy`; confirm `go.mod` has no `shared/go/database` and no `gorm.io` lines.

- [ ] **Step 4: Run to verify they pass** — `cd services/sports-service && go build ./... && go vet ./... && go test ./... -race` → PASS; `grep -c 'database\|gorm' go.mod` → `0`.
- [ ] **Step 5: Commit** — `git commit -m "feat(sports-service): JSON:API scoreboard endpoint and service wiring"`

---

### Task 7: Container, deploy, CI and docs wiring

**Files:**
- Create: `services/sports-service/{Dockerfile,README.md,certs/.gitkeep,certs/.gitignore}` (copy weather's certs files), `services/sports-service/docs/{domain.md,rest.md,storage.md}`, `deploy/k8s/sports-service.yaml`, `scripts/build-sports.sh`
- Modify: `deploy/compose/docker-compose.yml` (nginx `depends_on` + new service block), `deploy/compose/nginx.conf` (after the weather block ~line 261), `deploy/k8s/ingress.yaml` (both blocks, next to `/api/v1/weather` at ~193 and ~385), `.forgejo/workflows/pr-validation.yml` and `main-build.yml` (filter `sports: ['services/sports-service/**']` + matrix row `{"service":"sports-service","context":".","dockerfile":"services/sports-service/Dockerfile","changed":"sports"}`), `tools/verify.sh` (`DOCKER_IMAGES` row after weather; "12 services"/"all 12 service images" → 13 at ~293 and ~338), `scripts/build-all.sh`, `scripts/test-all.sh`, `docs/architecture.md` (§1 list, routing table ~line 64, new §3.x responsibilities, note that sports-service owns no schema), `docs/verification.md` (12 → 13 at ~70, ~110, ~117), `CLAUDE.md` (line 3 and line 69: 12 → 13)

**Interfaces:**
- Consumes: the built service from Task 6; its `go.mod` replace list decides the Dockerfile `COPY shared/go/...` lines (expected `model tenant logging server auth`; must equal the replace list, never `database`).

- [ ] **Step 1: Write the files.** Dockerfile = weather's with service name swapped and `database` COPY removed. Compose block = weather's minus `DB_*`, `REFRESH_*`, `CACHE_*`; env `PORT=8080`, `JWKS_URL=…` same as weather; `container_name: hh-sports`. k8s = `weather-service.yaml` with names/image `home-hub-sports-service:main`, `replicas: 1`, env only `JWKS_URL`. nginx block = weather's with `$sports_upstream http://sports-service:8080` and `location /api/v1/sports`. Docs: `domain.md` (model, states, TTL table, Sleeper rule + 33-row table), `rest.md` (design §4.9 contract incl. 400/404/502 and that 401 is plain text from shared middleware), `storage.md` stating no persistence, in-memory LRU, and that DOM-02, -03, -08, -10, -11, -15, -16, -19 are N/A by design (design §4.12). Repo-relative paths only.

- [ ] **Step 2: Verify the image builds and the service answers**

Run: `docker build -f services/sports-service/Dockerfile -t hh-sports-test . && docker run --rm -d -p 18089:8080 --name hh-sports-test hh-sports-test && curl -s -o /dev/null -w '%{http_code}\n' localhost:18089/api/v1/sports/nfl/scoreboard; docker rm -f hh-sports-test`
Expected: build succeeds; curl prints `401` (no JWT).

- [ ] **Step 3: Verify wiring is consistent**

Run: `grep -c sports-service tools/verify.sh .forgejo/workflows/pr-validation.yml .forgejo/workflows/main-build.yml deploy/compose/docker-compose.yml deploy/k8s/ingress.yaml` → every count ≥1 (ingress ≥2); `docker compose -f deploy/compose/docker-compose.yml config -q` → exit 0; `bash tools/verify_test.sh` → pass.

- [ ] **Step 4: Commit** — `git commit -m "chore(sports-service): container, deploy, CI and docs wiring"`

---

### Task 8: Frontend data layer — types, API client, hook, pure helpers, team list

**Files:**
- Create: `frontend/src/types/models/sports.ts`, `frontend/src/services/api/sports.ts`, `frontend/src/lib/hooks/api/use-nfl-scoreboard.ts`, `frontend/src/lib/sports/nfl-teams.ts`, `frontend/src/lib/sports/nfl-scoreboard.ts`
- Test: `frontend/src/lib/sports/__tests__/nfl-scoreboard.test.ts`, `frontend/src/lib/sports/__tests__/nfl-teams.test.ts`, `frontend/src/services/api/__tests__/sports.test.ts`

**Interfaces:**
- Produces:
  - `sports.ts` types: `NflGameState` (7-member string union matching Go), `NflWeekRef {season; seasonType; week: number}`, `NflTeamLine {abbreviation; name; displayName: string; logoUrl: string|null; record: string|null; score: number|null; winner: boolean|null}`, `NflGame {id; kickoff: string; state: NflGameState; statusDetail: string; period: number|null; displayClock: string|null; away; home: NflTeamLine; venue; broadcast; boxScoreUrl; espnUrl: string|null}`, `NflScoreboardAttributes` (PRD §5 attributes; `previous`/`next: NflWeekRef|null`; `games: NflGame[]`), `NflScoreboard {id: string; type: "nfl-scoreboards"; attributes: NflScoreboardAttributes}`.
  - `sportsService.getNflScoreboard(ref?: NflWeekRef): Promise<ApiResponse<NflScoreboard>>` — `api.get("/sports/nfl/scoreboard" + (ref ? "?" + URLSearchParams{season, seasonType, week} : ""))`.
  - `nflKeys` exactly as design §5.2; `useNflScoreboard(ref: NflWeekRef | null)` → `useQuery` with `select: r => r.data`, `refetchInterval: q => refetchIntervalFor(q.state.data?.data.attributes, Date.now())`, `placeholderData: keepPreviousData`.
  - `nfl-teams.ts`: `NFL_TEAMS: readonly {abbreviation: NflTeamAbbr; displayName: string}[]`, `NFL_TEAM_ABBRS` (non-empty `as const` tuple usable by `z.enum`), `type NflTeamAbbr`, `NFL_TEAM_LABELS: Record<NflTeamAbbr, string>`. Order (by display name): ARI Arizona Cardinals, ATL Atlanta Falcons, BAL Baltimore Ravens, BUF Buffalo Bills, CAR Carolina Panthers, CHI Chicago Bears, CIN Cincinnati Bengals, CLE Cleveland Browns, DAL Dallas Cowboys, DEN Denver Broncos, DET Detroit Lions, GB Green Bay Packers, HOU Houston Texans, IND Indianapolis Colts, JAX Jacksonville Jaguars, KC Kansas City Chiefs, LV Las Vegas Raiders, LAC Los Angeles Chargers, LAR Los Angeles Rams, MIA Miami Dolphins, MIN Minnesota Vikings, NE New England Patriots, NO New Orleans Saints, NYG New York Giants, NYJ New York Jets, PHI Philadelphia Eagles, PIT Pittsburgh Steelers, SF San Francisco 49ers, SEA Seattle Seahawks, TB Tampa Bay Buccaneers, TEN Tennessee Titans, WSH Washington Commanders.
  - `nfl-scoreboard.ts`: `KICKOFF_GRACE_MS = 4 * 60 * 60 * 1000`, `LIVE_REFETCH_MS = 60_000`, `IDLE_REFETCH_MS = 600_000`; `isLiveish(games: NflGame[], nowMs: number): boolean`; `refetchIntervalFor(attrs: NflScoreboardAttributes | undefined, nowMs: number): number`; `isFavoriteGame(g: NflGame, favorites: readonly string[]): boolean`; `sortGames(games: readonly NflGame[], favorites: readonly string[]): NflGame[]` (non-mutating); `formatKickoff(iso: string, tz?: string): string`; `weekHeading(attrs: Pick<NflScoreboardAttributes,"weekLabel"|"seasonType"|"seasonTypeLabel">): string`.

- [ ] **Step 1: Write the failing tests**

`nfl-scoreboard.test.ts`:
- `isLiveish`/`refetchIntervalFor` (now = `Date.parse("2026-12-06T18:00:00Z")`): in_progress, halftime, delayed → 60 000; scheduled at now-1h → 60 000; scheduled exactly now → 60 000; scheduled at exactly now-4h → 600 000; scheduled now+1h → 600 000; all final → 600 000; `undefined` attrs → 600 000.
- `sortGames`: favorite game with later kickoff sorts before non-favorite earlier game; non-favorites by kickoff; equal kickoff → id `localeCompare` (`"401"` before `"402"`); input array unchanged.
- `formatKickoff("2026-12-04T01:15:00Z", "America/New_York") === "Thu 8:15 PM"`; with `"America/Los_Angeles"` → `"Thu 5:15 PM"`; with `undefined` → non-empty string; with `"Not/AZone"` → does not throw, returns non-empty string (Review Focus 5).
- `weekHeading`: `{weekLabel:"Week 13", seasonType:2, seasonTypeLabel:"Regular Season"}` → `"Week 13"`; seasonType 1 `"Week 2"`/`"Preseason"` → `"Week 2 · Preseason"`; seasonType 3 `"Wild Card"`/`"Postseason"` → `"Wild Card · Postseason"`.

`nfl-teams.test.ts`: 32 entries; abbreviations unique; includes `WSH` and not `WAS`; every abbr has a label.

`sports.test.ts` (mock `@/lib/api/client`): no ref → `api.get` called with `"/sports/nfl/scoreboard"`; ref `{2026,2,12}` → `"/sports/nfl/scoreboard?season=2026&seasonType=2&week=12"`.

- [ ] **Step 2: Run to verify they fail** — `cd frontend && npm ci && npx vitest run src/lib/sports src/services/api/__tests__/sports.test.ts` → FAIL.
- [ ] **Step 3: Implement.** `formatKickoff` uses `Intl.DateTimeFormat("en-US", {weekday:"short", hour:"numeric", minute:"2-digit", timeZone: tz})`, catching `RangeError` and retrying without `timeZone`.
- [ ] **Step 4: Run to verify they pass** — same vitest command → PASS; `npx tsc --noEmit -p .` → no errors.
- [ ] **Step 5: Commit** — `git commit -m "feat(frontend): NFL scoreboard types, API client, hook and helpers"`

---

### Task 9: Generic array-of-enum multi-select in `zod-form.tsx`

**Files:**
- Modify: `frontend/src/pages/dashboard-designer/zod-form.tsx` (new branch in `renderField` before the JSON fallback)
- Test: `frontend/src/pages/dashboard-designer/__tests__/zod-form.test.tsx` (add cases)

**Interfaces:**
- Produces: `renderField` handles `zodType(inner) === "array"` whose `inner._def.element` unwraps to `_def.type === "enum"`. Option labels come from `(inner as {meta?: () => {optionLabels?: Record<string,string>} | undefined}).meta?.()?.optionLabels` — **verified on zod 4.4.3: metadata is only visible on the schema it was attached to, so widgets must call `.meta()` on the array before `.default()`** (Task 11 does). Max comes from the existing `getStringMaxLength(inner)` (the array's `.max()` is a `max_length` check — verified), optionally renamed `getMaxLength`.
- Renders: `<fieldset data-testid="zod-field-{name}">` + `<legend>{label}</legend>`, a `grid grid-cols-2 gap-1` of `Checkbox` + `Label` pairs (checkbox accessible name = option label), and when max is set a hint `"{n} / {max} selected"`.

- [ ] **Step 1: Write the failing tests** — schema `z.object({ teams: z.array(z.enum(["KC","LAR","SF"])).max(2).meta({ optionLabels: { KC: "Kansas City Chiefs" } }).default([]) })`:
- renders checkboxes named `"Kansas City Chiefs"`, `"Lar"` (no label → `toTitleCase`), `"Sf"`; group has legend `"Teams"`.
- clicking `Kansas City Chiefs` then `SF` → submitted form value equals `["KC","SF"]` (enum order); clicking `KC` again → `["SF"]`.
- after 2 selections the unchecked `Lar` box is disabled; hint text `"2 / 2 selected"` visible.
- `z.array(z.string())` field still renders the JSON-fallback textarea (`"Unsupported field type (array); edit as JSON."`).

- [ ] **Step 2: Run to verify they fail** — `cd frontend && npx vitest run src/pages/dashboard-designer/__tests__/zod-form.test.tsx` → FAIL.
- [ ] **Step 3: Implement** — the branch knows nothing about NFL; toggling rebuilds the array by filtering `options` against the new selected set so order follows the enum.
- [ ] **Step 4: Run to verify they pass** — same command → PASS, and `npx vitest run src/pages/dashboard-designer` (all designer tests) → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(dashboard-designer): checkbox group for array-of-enum config fields"`

---

### Task 10: Widget components — TeamLogo, NflGameCard, NflScoreboardWidget

**Files:**
- Create: `frontend/src/components/features/sports/{team-logo.tsx,nfl-game-card.tsx,nfl-scoreboard-widget.tsx}`
- Test: `frontend/src/components/features/sports/__tests__/{team-logo.test.tsx,nfl-game-card.test.tsx,nfl-scoreboard-widget.test.tsx}`

**Interfaces:**
- Consumes: Task 8 types, `useNflScoreboard`, `sortGames`, `isFavoriteGame`, `formatKickoff`, `weekHeading`; `useTenant` from `@/context/tenant-context`; `WidgetError` from `@/components/features/dashboard-widgets/widget-error`; `Skeleton` from `@/components/ui/skeleton`; `Button` from `@/components/ui/button`; lucide icons.
- Produces:
  - `TeamLogo({ team }: { team: NflTeamLine })` — `<img alt="{displayName} logo" loading="lazy" className="hidden @xs:block …">`; on `onError` or `logoUrl === null` renders a badge with the abbreviation.
  - `NflGameCard({ game, favorite, timeZone }: { game: NflGame; favorite: boolean; timeZone?: string })`.
  - `NflScoreboardWidget({ favoriteTeams, title }: { favoriteTeams: readonly string[]; title?: string })`.
- Copy (exact): `"NFL"` (default title), `"Previous week"`, `"Next week"` (button aria-labels), `"This week"`, `"No games this week"`, `"Scores may be delayed"`, `"Bye: "` + comma-joined, `"Live"`, `"Postponed"`, `"Canceled"`, `"Favorite team"` (star aria-label), card aria-label `` `${away.abbreviation} at ${home.abbreviation} box score on Sleeper` ``, error message `"NFL scores unavailable"`, screen-reader-only `"away"`/`"home"`.

- [ ] **Step 1: Write the failing tests** (fixtures built with a `makeGame(overrides)` helper in each test file)

`team-logo.test.tsx`: renders img with alt `"Kansas City Chiefs logo"`; `fireEvent.error(img)` → img gone, text `KC` shown; `logoUrl: null` → badge only.

`nfl-game-card.test.tsx`:
- scheduled (`kickoff 2026-12-04T01:15:00Z`, tz `America/New_York`, broadcast `"Prime Video"`) → text `"Thu 8:15 PM"` and `"Prime Video"`; no score text.
- in_progress / halftime / delayed → both scores, `statusDetail`, and text `"Live"`.
- final with `winner` true on away → away score element has `font-semibold`, home has `text-muted-foreground`; `"Final/OT"` shown.
- postponed → `"Postponed"`, no scores; canceled → `"Canceled"`.
- with `boxScoreUrl` → `getByRole("link", {name: "KC at LAR box score on Sleeper"})` has `href`, `target="_blank"`, `rel="noopener noreferrer"`.
- `boxScoreUrl: null` → no link role; card root still has `tabIndex=0`.
- `favorite` → element with aria-label `"Favorite team"` present; non-favorite → absent.
- home row prefixed with `"@"`.

`nfl-scoreboard-widget.test.tsx` (`vi.mock("@/lib/hooks/api/use-nfl-scoreboard")` returning a controllable `{data, isLoading, isError, isPlaceholderData}`; `vi.mock("@/context/tenant-context")` with `household.attributes.timezone = "America/New_York"`):
- header shows `"NFL"` and `"Week 13"`; `title: "Sunday"` replaces `"NFL"`.
- `previous: null` → "Previous week" disabled; `next` set → enabled; clicking "Next week" calls the hook next with the `next` ref (assert last call arg).
- "This week" absent initially; present after clicking "Next week"; clicking it → hook called with `null`.
- `isPlaceholderData: true` → both nav buttons disabled (Review Focus 2).
- after navigating, hook returns `{isError: true, data: undefined}` → `WidgetError` text `"NFL scores unavailable"` AND a "This week" button rendered (Review Focus 3).
- favorites `["LAR"]` → first card is the LAR game even though it kicks off last.
- `teamsOnBye: ["BAL","IND"]` → `"Bye: BAL, IND"`; empty → no `"Bye:"` text.
- `stale: true` → `"Scores may be delayed"`.
- `games: []` → `"No games this week"`; `isLoading` with no data → skeleton (`data-slot="skeleton"` or the Skeleton's test hook) and no cards.

- [ ] **Step 2: Run to verify they fail** — `cd frontend && npx vitest run src/components/features/sports` → FAIL.
- [ ] **Step 3: Implement** per design §5.4. Nav state `useState<NflWeekRef | null>(null)`; `useNflScoreboard(ref)`; timezone `useTenant().household?.attributes.timezone`. Body `overflow-y-auto min-h-0`. Card focus ring `focus-visible:ring-2`; favorite `border-primary` + star. Live indicator = pulsing dot `aria-hidden` + text `"Live"`. Header label via `weekHeading`.
- [ ] **Step 4: Run to verify they pass** — same command → PASS; `npx tsc --noEmit -p .` → clean.
- [ ] **Step 5: Commit** — `git commit -m "feat(frontend): NFL scoreboard widget components"`

---

### Task 11: Register `nfl-scores` widget (TS + Go allowlists, definition, adapter)

**Files:**
- Create: `frontend/src/lib/dashboard/widgets/nfl-scores.ts`, `frontend/src/components/features/dashboard-widgets/nfl-scores-adapter.tsx`
- Test: `frontend/src/lib/dashboard/__tests__/widgets/nfl-scores.schema.test.ts`
- Modify: `frontend/src/lib/dashboard/widget-types.ts` (append `"nfl-scores"`), `frontend/src/lib/dashboard/widget-registry.ts` (import + append `nflScoresWidget`), `frontend/src/lib/dashboard/fixtures/widget-types.json`, `shared/go/dashboard/types.go` (`"nfl-scores": {}`), `shared/go/dashboard/fixtures/widget-types.json`, `shared/go/dashboard/types_test.go` (expected list at ~line 16). **Both fixture files are independent copies and must stay byte-identical.**

**Interfaces:**
- Consumes: `NflScoreboardWidget` (Task 10), `NFL_TEAM_ABBRS`, `NFL_TEAM_LABELS` (Task 8), Task 9's meta contract.
- Produces: `nflScoresWidget: WidgetDefinition<NflScoresConfig>`; `NflScoresWidgetAdapter({ config }: { config: NflScoresConfig })` wrapping in `<div className="@container h-full">`; `type NflScoresConfig = { title?: string; favoriteTeams: NflTeamAbbr[] }`.

- [ ] **Step 1: Write the failing tests**

`nfl-scores.schema.test.ts`:
- metadata: type `"nfl-scores"`, displayName `"NFL Scores"`, description `"This week's NFL games and scores"`, dataScope `"household"`, sizes per Global Constraints; `defaultConfig` equals `{ favoriteTeams: [] }`.
- `parse({})` → `favoriteTeams` is `[]`.
- 8 teams accepted; 9 rejected; `["KC","KC"]` rejected; `["XYZ"]` rejected; `["kc"]` rejected; title of 81 chars rejected.
- the `favoriteTeams` field's inner array (unwrap `_def.innerType`) exposes `.meta().optionLabels.KC === "Kansas City Chiefs"`.

Go: in `types_test.go` add `"nfl-scores"` to the expected-known list.

Existing parity tests (`widget-types.test.ts`, `widget-registry.test.ts`, `TestWidgetTypesParityFixture`) will fail until all of TS list, registry, and both fixtures are updated — that is the cross-check.

- [ ] **Step 2: Run to verify they fail** — `cd frontend && npx vitest run src/lib/dashboard` → FAIL; `cd shared/go/dashboard && go test ./...` → FAIL.
- [ ] **Step 3: Implement.** Schema per design §5.3 with `.meta({ optionLabels: NFL_TEAM_LABELS })` placed **before** `.default([])`:
  `z.array(z.enum(NFL_TEAM_ABBRS)).max(8).refine(a => new Set(a).size === a.length, "Duplicate team").meta({ optionLabels: NFL_TEAM_LABELS }).default([])`.
- [ ] **Step 4: Run to verify they pass**
  - `cd frontend && npx vitest run src/lib/dashboard src/pages/dashboard-designer` → PASS
  - `cmp shared/go/dashboard/fixtures/widget-types.json frontend/src/lib/dashboard/fixtures/widget-types.json` → no output
  - `cd shared/go/dashboard && go test ./...` and `cd services/dashboard-service && go test ./...` → PASS
- [ ] **Step 5: Commit** — `git commit -m "feat(dashboard): register nfl-scores widget type"`

---

## Branch completion

Not a task — the controller's gate after Task 11:

1. Flagless `tools/verify.sh` exits 0. The `shared/go/dashboard` change fans the docker leg out to all 13 service images plus frontend; expect it to be slow.
2. Code-review gate (`superpowers:requesting-code-review`) with `plan-adherence-reviewer`, `backend-guidelines-reviewer`, `frontend-guidelines-reviewer`, findings to `docs/tasks/task-060-nfl-scores-widget/audit.md`. Point reviewers at design §4.12 (N/A DOM items) and §5.2 (deliberate tenant-free query key) so they don't re-litigate settled calls.
3. Manual smoke via `scripts/local-up.sh`: add the widget in the designer, pick favorites, save, reload; step prev/next across a season-type boundary.
