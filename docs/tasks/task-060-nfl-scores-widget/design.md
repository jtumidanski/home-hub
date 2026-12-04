# NFL Scores Dashboard Widget — Design

Task: `task-060-nfl-scores-widget`
PRD: [`prd.md`](prd.md) (approved)
Date: 2026-12-04

This document settles the *how* for the PRD. It does not restate requirements.
FR-numbers refer to the PRD. Where this design deviates from or refines the
PRD, it says so and gives the reason, under a **Design call** label.

---

## 1. Intent (one paragraph)

The widget adds a global, read-only data feed (NFL scores) to a product
whose data has always been tenant-scoped. The design keeps the third-party
feed contained in a new `sports-service`. That service is a stateless,
read-through cache over an undocumented ESPN endpoint. The frontend gets one
stable JSON:API resource per NFL week, and nothing about ESPN reaches the
browser except logo URLs. Success means the widget stays correct and cheap on
a live Sunday. One upstream call per cache key per TTL window, regardless of
how many dashboards are open. If ESPN changes shape, only this widget breaks,
not the dashboard.

**Anti-goals:** a sports-service that needs a database, a background poller
that hits ESPN when nobody is looking, a frontend that knows ESPN field
names, or a change to the generic dashboard machinery that only this widget
can use.

---

## 2. Facts verified during design (2026-12-04)

| Fact | Source | Result |
|---|---|---|
| Sleeper team abbreviations | `api.sleeper.com/schedule/nfl/regular/2026` (distinct `home`/`away`) | 32 values: `ari atl bal buf car chi cin cle dal den det gb hou ind jax kc lac lar lv mia min ne no nyg nyj phi pit sea sf tb ten was` |
| ESPN vs Sleeper differences | Same list compared against ESPN's 32 | **Only `WSH` → `was`**. JAX, LAR, LAC and LV are identical. |
| Slug format | `sleeper.com/nfl/scores` game links | Away first: `{abbr}-{nickname}-{abbr}-{nickname}-{YYYY-MM-DD}`. Observed for 28 teams, e.g. `sf-49ers`, `tb-buccaneers`, `was-commanders`, `lac-chargers`, `jax-jaguars`. |
| Not observed | — | Nickname slugs for BAL, IND, LV, NYJ, which are on bye in week 13. Postseason and Super Bowl slugs. |
| Generic config form | `frontend/src/pages/dashboard-designer/zod-form.tsx` | Handles `object`, `enum` (radio), `boolean`, `number`, `string`. **Arrays fall back to a raw JSON textarea.** |
| Auth middleware | `shared/go/auth/auth.go:112` | Returns `401` as `text/plain` (`http.Error`), not a JSON:API error. This is existing behavior for every service. |
| Runtime image | `services/weather-service/Dockerfile` | `alpine:latest` with only `ca-certificates`. **There is no tzdata**, so `time.LoadLocation("America/New_York")` would fail in the container. |
| Shared modules | `shared/go/auth/go.mod`, `shared/go/server/go.mod` | `auth` needs `logging` and `tenant`. `server` needs `logging`. Neither pulls in `database`. |
| Workspace | `go.work` | Lists every service module, so the new service must be added. |
| `golang.org/x/sync` | Every service's `go.mod` | Already in the module graph at `v0.24.0` (indirect). |

The abbreviation table is therefore settled (§4.4), and the PRD's open
question "Full abbreviation override table" is closed. The unobserved
nicknames for BAL, IND, LV and NYJ come from ESPN `team.name` (Ravens, Colts,
Raiders, Jets) under the same rule that matched all 28 observed teams.

---

## 3. Approaches considered

### 3.1 Where the cache lives

| Option | Trade-off | Verdict |
|---|---|---|
| **A. In-memory read-through LRU + singleflight** (PRD FR-15..19) | No database. ESPN is called only when a dashboard asks. Cache is per replica and is lost on restart, which only costs one cold fetch per week. | **Chosen.** |
| B. Postgres JSONB cache like weather-service | Survives restarts and is shared across replicas. It adds a schema, migrations, DB config and a tenant-callback story for data that has no tenant. | Rejected. The PRD forbids it (§6), and a restart costs about 300 ms of upstream time. |
| C. Background poller (weather's `refresh` loop) | Data is always warm. ESPN is polled even when no one is watching, and the poller has to guess which weeks to keep warm. | Rejected. It contradicts the anti-goal, and read-through already bounds load (NFR "upstream load"). |

### 3.2 Package layout inside sports-service

| Option | Trade-off | Verdict |
|---|---|---|
| A. PRD sketch: `internal/nfl` holds the client, DTOs, normalization *and* the domain types, and `internal/scoreboard` holds the processor and REST layer | The domain model lives in the provider package, so swapping providers means moving the model. | Rejected. |
| **B. Consumer-defined interface.** `internal/scoreboard` owns the immutable domain model, the `Provider` interface, the processor, cache and REST layer. `internal/espn` implements `scoreboard.Provider` and imports `scoreboard`. `internal/sleeper` is a pure URL builder. `cmd/main.go` wires them together. | The model never depends on ESPN. Swapping providers adds one package and changes no other code. The dependency arrows are `espn → scoreboard` and `espn → sleeper`, with no cycle. | **Chosen.** |
| C. One flat package | Fewest files. Mixes ESPN DTOs with REST types, which invites leaking ESPN fields into the contract. | Rejected. |

**Design call:** the PRD names the provider package `internal/nfl`. This
design names it `internal/espn`, because the package *is* the ESPN adapter
and "nfl" is the domain, which `scoreboard` owns. The Sleeper table moves
from "inside the provider" to `internal/sleeper`, because it describes
Sleeper, not ESPN.

### 3.3 Favorite-teams multi-select in the designer

| Option | Trade-off | Verdict |
|---|---|---|
| **A. Teach `ZodFormFields` to render `z.array(z.enum([...]))` as a checkbox group**, with optional per-option labels taken from Zod v4 `.meta()` | A generic and reusable improvement. Any future widget with a multi-select enum gets it free. It is a small branch in one file. | **Chosen.** |
| B. Add an optional `configComponent` to `WidgetDefinition` and give nfl-scores a bespoke panel | Most flexible. It widens the registry contract and forks the config UX for a single widget, which the anti-goals rule out. | Rejected. |
| C. Leave the JSON-textarea fallback | No work, and unusable for the household. | Rejected. FR-21 requires a multi-select. |

### 3.4 Games as embedded attributes vs. JSON:API related resources

The design keeps the PRD's embedded `games[]` attribute. A week is always
fetched and rendered as a unit. Games have no ID-addressable lifecycle in Home
Hub, and splitting them into `included` resources would add client-side join
code for no reader. This decision is final for v1.

---

## 4. Backend design — `services/sports-service`

### 4.1 Module and files

```
services/sports-service/
  cmd/main.go
  internal/config/config.go
  internal/scoreboard/
    model.go          # immutable Scoreboard, Game, TeamLine, WeekRef, CalendarWeek + accessors
    builder.go        # NewBuilder()/fluent setters/Build() with invariants
    state.go          # GameState enum + IsLive/IsSettled helpers
    provider.go       # Provider interface + sentinel errors
    cache.go          # LRU + entry type (no external deps)
    ttl.go            # pure ttlFor(model, isCurrentKey, now)
    processor.go      # Processor: validation, cache, singleflight, stale-on-error
    resource.go       # InitializeRoutes + handler (HTTP only)
    rest.go           # RestModel + Transform/TransformSlice
    *_test.go
  internal/espn/
    client.go         # HTTP client implementing scoreboard.Provider
    types.go          # ESPN DTOs (only the fields in FR-4)
    normalize.go      # DTO -> scoreboard.Model
    testdata/*.json   # recorded fixtures
    *_test.go
  internal/sleeper/
    url.go            # BoxScoreURL(away, home TeamRef, kickoff time.Time) (string, bool)
    teams.go          # ESPN->Sleeper abbreviation table (32 entries)
    url_test.go
  Dockerfile, README.md, certs/.gitkeep, certs/.gitignore
  docs/domain.md, docs/rest.md, docs/storage.md
```

`go.mod` requires `shared/go/{auth,logging,server,tenant,model}` (`model`
only if the server helpers need it transitively; follow what the compiler
asks for), `gorilla/mux`, `jtumidanski/api2go`, `sirupsen/logrus`, and
`golang.org/x/sync` (promoted to a direct dependency at the repo's existing
`v0.24.0`). It does **not** require `shared/go/database` or GORM.

### 4.2 Domain model (`scoreboard/model.go`)

The model is immutable, with unexported fields and accessor methods, matching
the project's model convention.

```go
type WeekRef struct { Season, SeasonType, Week int }   // value type, comparable -> usable as cache key

type CalendarWeek struct { Ref WeekRef; Label string; SeasonTypeLabel string; Start, End time.Time }

type TeamLine struct { abbreviation, name, displayName string; logoURL, record *string; score *int; winner *bool }

type Game struct {
    id string; kickoff time.Time; state GameState; statusDetail string
    period *int; displayClock *string
    away, home TeamLine
    venue, broadcast, boxScoreURL, espnURL *string
}

type Scoreboard struct {
    week CalendarWeek
    previous, next *WeekRef
    teamsOnBye []string
    games []Game
    calendar []CalendarWeek   // full season calendar, used for nav + validation; not serialized
}
```

`fetchedAt`, `stale` and `isCurrent` are **not** on the model. They describe a
specific *serving* of the model, so the processor returns them in a wrapper:

```go
type Result struct { Scoreboard Scoreboard; FetchedAt time.Time; Stale bool; IsCurrent bool }
```

`Transform(Result) (RestModel, error)` builds the response. This keeps cached
models pure, so a stale flag never gets frozen into a cache entry.

`builder.go` validates the invariants in `Build()`: week ref is non-zero,
every game has an id, a non-zero kickoff and both teams. The ESPN normalizer
builds through it.

`GameState` is a string enum: `scheduled in_progress halftime delayed final
postponed canceled`. It has two helpers that the TTL policy and the
normalizer share:
- `IsLive()`: in_progress, halftime or delayed.
- `IsSettled()`: final, postponed or canceled.

### 4.3 Provider interface (`scoreboard/provider.go`)

```go
type Provider interface {
    Current(ctx context.Context) (Scoreboard, error)
    Week(ctx context.Context, ref WeekRef) (Scoreboard, error)
}

var (
    ErrInvalidRequest   = errors.New("invalid scoreboard request")   // -> 400
    ErrWeekNotFound     = errors.New("week not in provider calendar") // -> 404
    ErrUpstream         = errors.New("upstream provider failure")     // -> 502 (when no stale cache)
)
```

The provider returns a fully normalized `Scoreboard`, including `calendar`
and `previous`/`next`. Navigation is computed from the calendar *of that same
response*, so no second fetch is needed.

### 4.4 ESPN adapter (`internal/espn`)

**HTTP:** use `http.Client{Timeout: 5s}` and set `User-Agent: home-hub/1.0` on
every request (FR-2). The base URL comes from config (FR-3). Query parameters
are built from ints with `url.Values` and `strconv.Itoa`, never from caller
strings (NFR security). Non-2xx responses, transport errors and JSON decode
errors are all wrapped as `scoreboard.ErrUpstream`.

**Unlike `openmeteo.Client`, there is no `throttle()`.** Singleflight and the
cache already bound the call rate, and a sleeping mutex would serialize
unrelated week keys.

**DTOs (`types.go`):** declare only the fields listed in FR-4, plus:
- `competitors[].winner` (bool), for `winner`.
- `team.name`, for the Sleeper nickname. Fall back to `shortDisplayName` when
  `name` is empty.
- `events[].links[]` (`rel []string`, `href`), for `espnUrl`.

Optional fields are pointers or slices, so a missing field is distinguishable
from a zero value.

**Normalization (`normalize.go`):**

1. **Week:** from `season.year`, `season.type` and `week.number`.
   - Look up the matching `leagues[0].calendar[]` entry. Match the season-type
     block whose `value` is the season type, then the entry whose `value` is
     the week.
   - The entry gives `weekLabel`, `startDate`, `endDate`, and the block's
     `label` gives `seasonTypeLabel`.
   - Skip the "Off Season" block, which has no `entries`.
   - Calendar `value` fields are strings in ESPN's feed, so parse them with
     `strconv.Atoi` and skip entries that do not parse.
2. **Previous/next:** flatten the calendar into an ordered list of
   `CalendarWeek` (preseason entries, then regular, then postseason, each
   sorted by week). Previous and next are the neighbors of the current index,
   or nil at either end. This satisfies FR-13 (season-type boundaries, null at
   preseason week 1 and after the last postseason entry) without special
   cases.
3. **Events:**
   - **Required fields:** `id`, a parseable `date`, `competitions[0]`, and
     exactly one competitor each with `homeAway` = home and = away. An event
     missing any of these is skipped with a WARN log (`event_id`, `reason`).
     The FR-5 count of skipped events is logged once per normalization.
   - **Date parsing:** ESPN emits `2026-12-04T01:15Z`, with **no seconds**,
     which is not RFC 3339. Try the layouts `2006-01-02T15:04Z07:00` and then
     `time.RFC3339`, and normalize to UTC.
   - **State:** map with the FR-7 table. A `completed: true` event is `final`
     regardless of name, and is checked first.
   - **Scores:** `strconv.Atoi` on `score`. The score is nil when the state is
     scheduled, postponed or canceled (FR-6), or when the score fails to
     parse.
   - **Winner:** `competitor.winner` only when the state is final, otherwise
     nil.
   - **Period/clock:** only when the state is in_progress (FR-8).
   - **Broadcast:** flatten `broadcasts[].names[]`, dedupe, and join with
     `", "`. An empty result is nil.
   - **espnUrl:** the first link whose `rel` contains `"summary"`, or nil.
   - **boxScoreUrl:** `sleeper.BoxScoreURL(...)` (§4.5).
4. **Teams on bye:** `week.teamsOnBye[].abbreviation`, sorted.

**Week validation lives in the adapter's `Week()` method.** After decoding,
`Week()` checks two things: the response's own week must equal the requested
ref, and the requested `(seasonType, week)` must be present in the returned
calendar. If either check fails, it returns `ErrWeekNotFound`.
- **Why:** ESPN's behavior for a nonexistent week is undocumented. It may
  return an empty week or silently fall back to the current one. Comparing
  the echo catches both cases without hard-coding week counts, which FR-14
  forbids.

### 4.5 Sleeper URL builder (`internal/sleeper`)

```go
func BoxScoreURL(away, home TeamRef, kickoff time.Time) (string, bool)
type TeamRef struct { ESPNAbbr, Nickname string }
```

- **Abbreviation table (`teams.go`):** a `map[string]string` of all 32 ESPN
  abbreviations to the Sleeper token. It holds 31 identity rows (lowercased)
  plus `"WSH": "was"`. It also carries a defensive `"WAS": "was"` row in case
  ESPN ever adopts Sleeper's spelling. The table is explicit, not computed by
  lowercasing, so that an unknown abbreviation is detectable.
- **Unknown abbreviation:** if either team is not in the table, the function
  returns `("", false)`. This covers AFC/NFC in a Pro Bowl-style event, or a
  relocation.
  - **Design call:** `boxScoreUrl` becomes **nullable** in the contract, and
    the card renders as a non-link `<div>` when it is null. The PRD lists it
    as non-null. A wrong link is worse than no link, and the shape the
    frontend consumes stays the same apart from nullability.
- **Nickname token:** lowercase, trim, replace runs of whitespace with `-`,
  and drop any character outside `[a-z0-9-]`, as a defensive measure. For
  example, `49ers` → `49ers`.
- **Date:** `kickoff.In(newYork).Format("2006-01-02")`. `newYork` is loaded
  once at package init.
- **Timezone data:** the package imports `_ "time/tzdata"`. **This is
  required:** the alpine runtime image has no zoneinfo (§2). Without it,
  `LoadLocation` fails in the container but passes on a dev machine. Embedding
  costs about 450 KB in the binary. This is preferred over adding
  `apk add tzdata` because it makes the binary correct by itself and keeps
  tests hermetic.
- **Postseason and Super Bowl:** apply the same rule (PRD §9).
  - The ESPN-designated home team is used as "home".
  - If this proves wrong in January, `espnUrl` is already on the payload. The
    fix is either a one-line frontend fallback or a builder change, with no
    contract change.

### 4.6 Cache (`scoreboard/cache.go`)

The cache is a hand-rolled LRU: `container/list` plus a
`map[cacheKey]*list.Element` behind a `sync.Mutex`, with capacity 64 (FR-19).
- **Why no library:** about 60 lines, no new dependency, and the semantics
  are trivial to test. `hashicorp/golang-lru/v2` would add a module to the
  graph for that much code.

```go
type cacheKey struct { current bool; ref WeekRef }  // current=true => ref ignored
type entry struct {
    sb        Scoreboard   // zero value when notFound
    notFound  bool         // negative entry for ErrWeekNotFound
    fetchedAt time.Time
    expiresAt time.Time
}
```

- **Expiry:** entries are **not** removed when they expire, because the stale
  path needs them. Only LRU eviction removes entries. `get` returns the entry
  and a `fresh` flag (`now < expiresAt`).
- **Write-through on current:** a successful `current` fetch is stored under
  `{current:true}` *and* under `{ref: sb.Week().Ref}`. A user who navigates
  away and back, or a widget that asks for the explicit current week, hits
  the same data. The explicit-key copy gets its own TTL from `ttlFor(…,
  isCurrentKey=false)`.
- **Negative caching:** `ErrWeekNotFound` is stored as a `notFound` entry
  with a 6 h TTL.
  - **Design call:** this is not in the PRD. Without it, a script requesting
    `week=29` repeatedly causes one ESPN call per request. With it, a bad key
    costs one call per 6 h, and the 64-entry bound caps the memory.

### 4.7 TTL policy (`scoreboard/ttl.go`)

`ttlFor(sb Scoreboard, isCurrentKey bool, now time.Time) time.Duration` is a
pure function with FR-16 order of precedence:

1. If any game is live, or any game is scheduled with `kickoff <= now` and
   `kickoff > now-4h`, the TTL is **30 s**.
2. Otherwise, if `isCurrentKey`, the TTL is **10 min**.
3. Otherwise, if any game is scheduled with `kickoff > now`, the TTL is
   **10 min**.
4. Otherwise (all games settled, the week is empty, or every scheduled game
   is more than 4 h past kickoff), the TTL is **6 h**.

Rule 4 also covers the edge case of a scheduled game more than 4 h past its
kickoff. This happens with an unannounced postponement or a feed lag. That
game gets the settled TTL rather than hammering upstream indefinitely. When
its status changes, the 10-min current key still catches the change during
the live week.

The constants (`liveTTL`, `upcomingTTL`, `settledTTL`, `kickoffGrace = 4h`,
`staleLimit = 24h`) are exported from the package for tests and docs. They
are not configurable through env in v1. **Design call:** env knobs for these
would be untested surface.

### 4.8 Processor (`scoreboard/processor.go`)

```go
type Processor struct { l logrus.FieldLogger; ctx context.Context; svc *Service }
func NewProcessor(l logrus.FieldLogger, ctx context.Context, svc *Service) *Processor
func (p *Processor) Get(req Request) (Result, error)
```

The **`Service`** is the long-lived, process-wide state, constructed once in
`main`. It holds the provider, cache, `singleflight.Group` and clock
(`func() time.Time`, injectable for tests). The per-request `Processor` wraps
it with the request logger and context. This follows the convention that
processors take `FieldLogger` (DOM-06) and are created per request (DOM-07),
without making the cache per-request.

`Request` holds `{ Ref *WeekRef }` and is parsed and validated in
`resource.go`'s param parsing helper. A nil `Ref` means the current week.

The **`Get` flow** for a key `k`:

1. On a cache hit with a fresh entry: if the entry is `notFound`, return
   `ErrWeekNotFound`. Otherwise return `Result{…, Stale:false}`. Log at debug
   with `cache=hit`.
2. Otherwise, `v, err, shared := group.Do(k.String(), fetch)`.
   - `fetch` runs with `context.WithTimeout(context.WithoutCancel(p.ctx), 5s)`.
     A client disconnecting must not cancel a fetch that other coalesced
     callers are waiting on (FR-17).
   - On success, `fetch` stores the entry (§4.6) and returns it.
   - Log at info with `key`, `status`, `duration_ms`, `cache=miss`, and
     `shared`.
3. On a fetch error:
   - `ErrWeekNotFound` is stored negatively and returned.
   - `ErrUpstream` with an existing entry where
     `now - fetchedAt < 24h`: return it with `Stale:true` and log at WARN
     with `cache=stale` (FR-18).
   - Otherwise return `ErrUpstream`, which maps to 502.
4. `IsCurrent`:
   - For the current key, it is true.
   - For an explicit ref, it is `ref == currentRef`. The processor *peeks*
     the `{current:true}` entry, fresh or not, without fetching.
   - If no current entry exists yet, fall back to `week.Start <= now <
     week.End` from the calendar. This avoids an extra upstream call just to
     set a boolean. The frontend does not depend on `isCurrent` for
     navigation (§5.4), so an edge-of-week disagreement is harmless.

`Get` is safe for concurrent use. The cache mutex is held only for map and
list operations, never across the upstream call.

### 4.9 REST layer (`resource.go`, `rest.go`)

- **Route:** `api.HandleFunc("/sports/nfl/scoreboard", rh("GetNflScoreboard",
  scoreboardHandler(svc))).Methods(http.MethodGet)` on the `/api/v1` subrouter
  that carries `sharedauth.Middleware`. This is the same wiring as
  weather-service. The handler does not call `tenantctx.MustFromContext`,
  because the data is global (PRD §6). The middleware still enforces the JWT.
- **Parameter parsing** (in `resource.go`, before the processor is called):
  - **None of the three params present:** current week.
  - **Some but not all present:** 400 `"Invalid Parameters"`,
    `"season, seasonType and week must be supplied together"`.
  - **Not an integer:** `strconv.Atoi` fails, giving 400.
  - **Out of range:** `seasonType ∉ {1,2,3}`, or `week < 1 || week > 30`, or
    `season < 2000 || season > nowYear+1` gives 400. The `nowYear` is in
    America/New_York and comes from the service clock.
    - **Design call — FR-14 vs §5:** FR-14 says "values outside these
      ranges return 400", while §5's error table says a week missing from
      the calendar is 404. This design takes both: the *syntactic* bound
      (`1..30`, which is generous and not tied to any season's length) is
      400, and *absent from the calendar* is 404. The bound exists only to
      reject nonsense before it costs an upstream call or a negative-cache
      slot.
- **Error mapping** (DOM-17):
  - `ErrInvalidRequest` → 400.
  - `ErrWeekNotFound` → 404 `"Week Not Found"`.
  - `ErrUpstream` → 502 `"Scores Unavailable"`.
  - Anything else → 500.

  All of these go through `server.WriteError`, so they are JSON:API error
  objects. The 401 stays the shared middleware's plain-text response. That
  is existing platform behavior, and changing it is out of scope.
- **`RestModel`:** `GetName() == "nfl-scoreboards"`, and `GetID()` is
  `fmt.Sprintf("%d-%d-%d", …)` with a string `SetID`. The attributes are
  exactly PRD §5, with these Go types:
  - Nullable fields are pointers with no `omitempty`, so they serialize as
    explicit `null`. The PRD shape shows `"period": null`, and the frontend
    types treat these fields as `T | null`, not optional.
  - `games` is `[]GameRest`, and `GameRest.Away`/`Home` are `TeamRest`.
  - `previous` and `next` are `*WeekRefRest`.
  - Timestamps are `time.Time` in UTC, which marshals as RFC 3339.
  - `teamsOnBye` and `games` are always non-nil slices, so they serialize as
    `[]` and never `null`.
- `Transform(Result) (RestModel, error)` and `TransformSlice` are both
  provided (DOM-04/05). `TransformSlice` is unused by the handler but kept
  for checklist parity and tests.
- The response is written with `server.MarshalResponse[RestModel]`.

### 4.10 Config (`internal/config`)

```go
type Config struct { Port, JWKSURL, NFLProviderBaseURL string }
```

The env vars are:
- `PORT` (default 8080)
- `JWKS_URL` (same default as weather)
- `NFL_PROVIDER_BASE_URL` (default
  `https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard`)

There are no `DB_*` variables. `os.Getenv` is used only here (DOM-12).

### 4.11 `cmd/main.go`

The wiring follows weather-service minus the database: logger, `InitTracing(l,
"sports-service")`, `espn.NewClient(cfg.NFLProviderBaseURL)`,
`scoreboard.NewService(client, time.Now)`, the auth validator, and
`server.New(l)…AddRouteInitializer(…)`.

### 4.12 Guideline checklist applicability

The backend reviewer runs DOM-01..20. The service has no persistence, so the
following items are **N/A by design**. `docs/storage.md` must state this so
the reviewer has file evidence:
- DOM-02 `ToEntity`
- DOM-03 `Make(Entity)`
- DOM-10 test DB tenant callbacks
- DOM-11 lazy DB providers
- DOM-15 entity creation
- DOM-16 `administrator.go`
- DOM-08 and DOM-19 (input handlers and request models), because the
  service is GET-only

`builder.go`, `processor.go`, `rest.go`/`resource.go`, the FieldLogger rules
and table-driven tests all apply and are met as described above.

---

## 5. Frontend design

### 5.1 Files

```
frontend/src/
  types/models/sports.ts                           # NflScoreboard, NflGame, NflTeamLine, NflWeekRef, NflGameState
  services/api/sports.ts                           # SportsService.getNflScoreboard(ref?)
  lib/hooks/api/use-nfl-scoreboard.ts              # query keys + hook
  lib/sports/nfl-teams.ts                          # NFL_TEAMS (32 × {abbreviation, displayName}), NFL_TEAM_ABBRS tuple
  lib/sports/nfl-scoreboard.ts                     # pure: sortGames, isLiveish, refetchIntervalFor, formatKickoff
  lib/sports/__tests__/nfl-scoreboard.test.ts
  lib/dashboard/widgets/nfl-scores.ts              # WidgetDefinition
  components/features/dashboard-widgets/nfl-scores-adapter.tsx
  components/features/sports/nfl-scoreboard-widget.tsx  # header/nav/list/footer + states
  components/features/sports/nfl-game-card.tsx
  components/features/sports/team-logo.tsx         # img with onError -> abbreviation badge
  components/features/sports/__tests__/*.test.tsx
  pages/dashboard-designer/zod-form.tsx            # + array-of-enum branch (§5.6)
  pages/dashboard-designer/__tests__/zod-form*.test.tsx  # + multi-select cases
```

The new type is registered in the following places:
- `lib/dashboard/widget-types.ts` (`WIDGET_TYPES`)
- `lib/dashboard/widget-registry.ts` (import and append)
- `shared/go/dashboard/types.go` (`WidgetTypes`)
- `shared/go/dashboard/fixtures/widget-types.json`
- `shared/go/dashboard/types_test.go` expectations

The plan must also update any TS parity test that compares `WIDGET_TYPES` to
the shared fixture.

### 5.2 Data hook

```ts
export const nflKeys = {
  all: ["sports", "nfl"] as const,
  scoreboard: (ref?: NflWeekRef) =>
    ref ? ["sports", "nfl", "scoreboard", ref.season, ref.seasonType, ref.week] as const
        : ["sports", "nfl", "scoreboard"] as const,
};

useQuery({
  queryKey: nflKeys.scoreboard(ref),
  queryFn: () => sportsService.getNflScoreboard(ref),
  select: (r) => r.data,                 // ApiResponse<NflScoreboard> -> resource
  refetchInterval: (q) => refetchIntervalFor(q.state.data?.data.attributes, Date.now()),
  placeholderData: keepPreviousData,     // no skeleton flash on prev/next
});
```

- The query key deliberately has **no household or tenant segment**, because
  the data is global (PRD FR-27). This differs from `weatherKeys`. Two
  households in one browser session share the cache, which is correct.
- `refetchIntervalFor(attrs, now)` returns 60 000 when any game is live, or
  is scheduled with a kickoff in `(now-4h, now]`. Otherwise it returns
  600 000. It shares the same rule as server TTL rule 1, and the 4 h constant
  lives in `lib/sports/nfl-scoreboard.ts`.
- `refetchOnWindowFocus` is left at the project default.

### 5.3 Widget definition and config

```ts
const schema = z.object({
  title: z.string().max(80).optional(),
  favoriteTeams: z
    .array(z.enum(NFL_TEAM_ABBRS))
    .max(8)
    .refine((a) => new Set(a).size === a.length, "Duplicate team")
    .default([])
    .meta({ optionLabels: NFL_TEAM_LABELS }),   // { KC: "Kansas City Chiefs", ... }
});
```

The definition sets `displayName: "NFL Scores"`, `description: "This week's
NFL games and scores"`, `defaultConfig: { favoriteTeams: [] }`, sizes per
FR-22, and `dataScope: "household"`.

**Design call:** the PRD allows any uppercase string of 2–4 characters.
`z.enum(NFL_TEAM_ABBRS)` is stricter, because it only admits the 32 real
abbreviations. That is what makes the multi-select possible. A hand-edited
config with a bogus abbreviation then goes through the existing
`parseConfig`/`LossyConfigBadge` path instead of silently never matching.

In Zod v4, `.refine()` keeps `_def.type === "array"`. The plan must confirm
that `.meta()` survives `.default()` unwrapping in `unwrap()` in
`zod-form.tsx`. If it does not, attach `.meta()` to the inner array before
`.default()`.

### 5.4 Component behavior

**`NflScoreboardWidget({ favoriteTeams, title })`**

- **Navigation state:** `const [ref, setRef] = useState<NflWeekRef | null>(null)`.
  A null ref means the current week (no params). Prev and next call
  `setRef(data.previous)` and `setRef(data.next)`, and each button is
  disabled when its target is null. A "This week" button is shown only when
  `ref !== null` and resets the ref to null. This is local state and is never
  persisted (FR-23).
  - **Why `ref !== null` rather than `!isCurrent`:** stepping to next week and
    back lands on an explicit ref that *is* the current week. Showing "This
    week" there is harmless, whereas hiding it based on a server boolean
    would couple the UX to §4.8's fallback logic.
- **Header:** `title ?? "NFL"`, then `weekLabel` (e.g. "Week 13 · Regular
  Season"; the season-type label is shown only for preseason and
  postseason), then ‹ ›.
- **Body:** a scrolling list (`overflow-y-auto`, `min-h-0`) of
  `NflGameCard`s, ordered by `sortGames(games, favoriteTeams)`:
  - First by favorite (true first).
  - Then by kickoff ascending.
  - Then by id with `localeCompare`.
- **Footer:**
  - `Bye: BAL, IND, LV, NYJ`, when `teamsOnBye` is non-empty.
  - `Scores may be delayed`, a muted line, when `stale` is true.
- **States** reuse `WidgetError` and the existing skeleton primitive:
  - Loading (no data) shows the skeleton.
  - An error with no data shows `WidgetError`.
  - An error *with* placeholder data keeps rendering the data. React Query
    behaves this way, which is acceptable.
  - Empty `games` shows "No games this week".

**`NflGameCard`**

- **Root element:** `<a href target="_blank" rel="noopener noreferrer"
  aria-label="KC at LAR box score on Sleeper">` when `boxScoreUrl` is
  present, otherwise a `<div>`. The element is focusable and has a visible
  focus ring (`focus-visible:ring`).
- **Layout:** two rows, away then home. The home row is prefixed with "@",
  and a visually hidden "away"/"home" label is added for screen readers.
- **Each row:** `TeamLogo`, abbreviation, nickname, and record in a muted
  style if present. The score is right-aligned when shown.
- **Status area**, by state:

  | state | shows |
  |---|---|
  | scheduled | `formatKickoff(kickoff, tz)` → `"Sun 1:00 PM"` + broadcast if present |
  | in_progress / halftime / delayed | scores + `statusDetail` + a pulsing dot **and** the text "Live" |
  | final | scores; winner `font-semibold`, loser `text-muted-foreground`; `statusDetail` ("Final", "Final/OT") |
  | postponed / canceled | `"Postponed"` / `"Canceled"` label, no scores |

- **Favorite highlight:** a `border-primary` accent *and* a star icon with
  `aria-label="Favorite team"`, so the highlight is not conveyed by color
  alone (FR-25).

**`formatKickoff(iso, tz)`** uses `Intl.DateTimeFormat("en-US", { weekday:
"short", hour: "numeric", minute: "2-digit", timeZone: tz })`.
- **Timezone source:** `useTenant().household?.attributes.timezone`, the same
  source as `calendar-grid.tsx`. When it is undefined, the browser zone is
  used.
- **Tests:** pin the case `2026-12-04T01:15:00Z` with `America/New_York`,
  which gives `"Thu 8:15 PM"`, plus a Pacific zone case.

**`TeamLogo`:** renders `<img alt="{displayName} logo" loading="lazy">`. On
`onError`, or when `logoUrl` is null, it renders an abbreviation badge
instead. It is hidden below the `@xs` container breakpoint, where the adapter
wraps the widget in `@container` like `weather-adapter.tsx` does. The
abbreviation text stays visible (FR-30).

**Kiosk:** no special-casing. The links render, and the card's tap target
meets the existing `coarse:` sizing conventions.

### 5.5 API client and types

- `SportsService.getNflScoreboard(ref?)` → `api.get<ApiResponse<NflScoreboard>>("/sports/nfl/scoreboard" + qs)`.
  The `qs` is built with `URLSearchParams` from the three ints.
- In the TS types, every PRD-nullable field (plus `boxScoreUrl`, §4.5) is
  `T | null`. `NflGameState` is a string-literal union that mirrors the Go
  enum.

### 5.6 `zod-form.tsx` array-of-enum branch

Add a branch before the JSON fallback. It applies when `t === "array"` and
the element's `_def.type === "enum"`. It renders:
- A `fieldset` and `legend` (the label).
- A responsive grid of checkboxes, two columns in the panel width, using the
  existing checkbox primitive (`components/ui/checkbox`, or the boolean
  branch's control if there is none).
- Each option is labelled `optionLabels[opt] ?? toTitleCase(opt)`. The
  `optionLabels` are read from the field schema's Zod v4 metadata.

The value is a `string[]` that preserves enum order. Toggling adds or removes
an entry. When the array schema has a max check (read the same way the
string branch reads `max` today), unchecked boxes are disabled once the
array is at its max, and a `"n / max selected"` hint is shown.

This branch is generic. It knows nothing about NFL.

---

## 6. Deploy, CI and docs touchpoints

These mirror weather-service line for line unless noted.

| File | Change |
|---|---|
| `go.work` | add `./services/sports-service` |
| `services/sports-service/Dockerfile` | weather's Dockerfile, with the `COPY shared/go/...` lines reduced to `model tenant logging server auth`, with **no `database`** |
| `deploy/compose/docker-compose.yml` | `sports-service` entry. No DB env and no `depends_on: postgres`. Set `JWKS_URL` like weather. |
| `deploy/compose/nginx.conf` | `location /api/v1/sports { set $sports_upstream http://sports-service:8080; proxy_pass $sports_upstream; … }`, with headers and resolver lines copied from the weather block |
| `deploy/k8s/sports-service.yaml` | Deployment + Service copied from `weather-service.yaml`, minus DB secret refs |
| `deploy/k8s/ingress.yaml` | `/api/v1/sports` path in **both** ingress blocks that carry `/api/v1/weather` (lines ~193 and ~385) |
| `.forgejo/workflows/pr-validation.yml`, `main-build.yml` | `sports: ['services/sports-service/**']` filter + matrix row `{"service":"sports-service",...,"changed":"sports"}` |
| `tools/verify.sh` | add `"sports-service\|services/sports-service/Dockerfile\|."` to the docker service list (~line 308). Also add it to any Go-module list that the script keeps separately. |
| `scripts/build-sports.sh`, `scripts/build-all.sh`, `scripts/test-all.sh` | new build script; append to both lists |
| `docs/architecture.md` | service list, routing table (`/api/v1/sports -> sports-service`), a §3.x responsibilities section, and a note in the "each service owns its schema" line that sports-service has none |
| root `CLAUDE.md` | "12 services" → "13 services" |
| `services/sports-service/docs/*`, `README.md` | `domain.md` (model, states, TTL policy, Sleeper rule + table), `rest.md` (§4.9 contract), `storage.md` ("no persistence; in-memory LRU; N/A checklist items", per §4.12) |

The `shared/go/dashboard` change triggers verify.sh's all-images docker leg.
Expect a full image fan-out on the flagless run.

---

## 7. Testing strategy

### 7.1 Backend (table-driven, DOM-20)

- **`espn/normalize_test.go`:** run against recorded fixtures in
  `internal/espn/testdata/`. Capture them during execution from the live feed
  and trim them to a few events each:
  1. `current.json`: the default scoreboard.
  2. `week-final.json`: a past regular week (e.g. 2026 type 2 week 12).
  3. `live.json`: a hand-edited copy of (2) with one event in each of
     in_progress, halftime and delayed, one postponed and one canceled. It is
     not practical to record a live game on demand.
  4. `malformed.json`: events missing an id, an unparseable date, one
     competitor, and two home competitors.
  5. `postseason-boundary.json`: the calendar from (1), with the requested
     week set to the last regular week.

  The assertions cover:
  - The FR-7 mapping table, including `completed:true` with an unexpected
    name.
  - Scores null vs int, and winner only on final.
  - Period and clock only when in_progress.
  - Skipped malformed events, where the rest are returned.
  - Previous and next at preseason week 1, preseason last → regular 1,
    regular last → postseason 1, and the last postseason week → null.
  - Teams on bye sorted.
  - The `T15:04Z` date layout.
- **`espn/client_test.go`:** an `httptest` server checks:
  - The `User-Agent` header.
  - Query params exactly `seasontype/week/dates`.
  - That non-2xx, timeout (use a short client timeout in tests) and bad JSON
    produce `ErrUpstream`.
  - That a week echo mismatch, or a week missing from the calendar, produces
    `ErrWeekNotFound`.
- **`sleeper/url_test.go`:** KC@LAR `2026-12-04T01:15Z` →
  `…/kc-chiefs-lar-rams-2026-12-03`, plus these cases:
  - `WSH` → `was-commanders`.
  - `49ers`.
  - Unknown `AFC` → `(_, false)`.
  - An Eastern date on a DST-boundary week.
  - All 32 table rows round-trip.
- **`scoreboard/ttl_test.go`:** each FR-16 branch, the current-key override,
  the live-beats-current precedence, and the >4 h stale-scheduled case.
- **`scoreboard/cache_test.go`:** LRU eviction at 65 entries, recency bump on
  get, and expired entries retained.
- **`scoreboard/processor_test.go`**, with a fake provider and a fake clock:
  - Hit, miss and refetch after expiry.
  - **Singleflight:** N goroutines → 1 provider call, using a provider that
    blocks on a channel.
  - Stale under 24 h → `Stale:true`.
  - Stale over 24 h → `ErrUpstream`.
  - Negative caching.
  - Current write-through to the explicit key.
  - `IsCurrent` via peek and via date fallback.
  - A canceled request context does not cancel a shared fetch.
- **`scoreboard/resource_test.go`:**
  - 200 shape (`type`, `id`, nulls present).
  - 400 for partial params, non-int params, and each range bound.
  - 404, 502, and the 500 fallthrough.

### 7.2 Shared

- `shared/go/dashboard/types_test.go`: `nfl-scores` is known.

### 7.3 Frontend (Vitest + Testing Library)

- **`nfl-scoreboard.test.ts`:**
  - `sortGames`: favorites first, then kickoff, then id ties.
  - `refetchIntervalFor`: each branch, including the 4 h window edges.
  - `formatKickoff`: New York and Pacific.
- **`nfl-game-card.test.tsx`:**
  - Each state's rendering per the §5.4 table.
  - Winner emphasis.
  - Link attributes and accessible name.
  - The `<div>` when `boxScoreUrl` is null.
  - Favorite marker text/icon present.
  - Logo fallback on error.
- **`nfl-scoreboard-widget.test.tsx`** (mocked hook/service):
  - Prev/next disabled at null.
  - "This week" visibility.
  - Bye footer.
  - Stale note.
  - Empty, loading and error states.
- **`nfl-scores.ts` schema test:** default `[]`, max 8, duplicates
  rejected, unknown abbreviation rejected.
- **`zod-form` test:**
  - The array-of-enum branch renders checkboxes with meta labels.
  - Toggling updates the value.
  - Boxes are disabled at max.
  - Non-enum arrays still fall back to JSON.

### 7.4 Gate

Flagless `tools/verify.sh` exits 0, followed by the three-reviewer code-review
gate (CLAUDE.md).

---

## 8. Risks and mitigations

| Risk | Mitigation |
|---|---|
| ESPN changes shape or rate-limits | Stale-on-error for 24 h. The failure is isolated to one widget. The provider interface allows a keyed provider swap (PRD §9). |
| Missing tzdata in the container produces wrong Sleeper dates in prod but not in dev | Embed `time/tzdata` (§4.5), plus a unit test that runs with `ZONEINFO` unset. |
| Sleeper postseason slugs differ | `espnUrl` is already in the payload. Nullable `boxScoreUrl` lets the builder refuse rather than guess. |
| ESPN returns the current week for an invalid week request | The echo check in `Week()` (§4.4) gives 404 instead of mislabeled data. |
| A per-replica cache multiplies upstream calls with replicas > 1 | Accepted. k8s runs 1 replica today, and 2 replicas means 2× of an already tiny rate. |
| Hotlinked ESPN logos break | `TeamLogo` abbreviation fallback. Bundling logos is a follow-up (PRD §9). |

---

## 9. Calls made in this design (for the reviewer's attention)

1. Package split is `scoreboard`/`espn`/`sleeper`, with a consumer-defined
   `Provider` (§3.2). The PRD named the package `internal/nfl`.
2. `boxScoreUrl` is **nullable**, so unknown teams get no link (§4.5).
3. Week-not-found results are negatively cached for 6 h (§4.6).
4. FR-14/§5 reconciliation: a syntactic bound gives 400, and absence from the
   calendar gives 404 (§4.9).
5. `fetchedAt`, `stale` and `isCurrent` live on a `Result` wrapper, not on the
   cached model (§4.2).
6. `isCurrent` for explicit weeks is resolved by peeking the cache, with a
   date-range fallback and no extra upstream call (§4.8).
7. `favoriteTeams` is `z.enum` of the 32 abbreviations rather than a free
   2–4 character string (§5.3).
8. The multi-select is a generic array-of-enum branch in `zod-form.tsx`, not
   a widget-specific panel (§3.3).
9. The "This week" button keys off local nav state, not `isCurrent` (§5.4).
10. `time/tzdata` is embedded in the binary (§4.5).
11. TTL constants are code constants, not env (§4.7).
12. There is no client-side throttle in the ESPN adapter (§4.4).

## 10. Left to the builder (plan/execute)

- Capture and trim the ESPN fixtures (§7.1).
- Confirm the exact skeleton primitive and checkbox primitive names in
  `components/ui`.
- Confirm whether a TS↔Go widget-type parity test exists and update it.
- Confirm how `.meta()` survives `.default()` unwrapping (§5.3).
- Settle the exact WARN and INFO log field names, following existing
  weather-service logging.
