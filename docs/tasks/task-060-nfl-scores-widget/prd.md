# NFL Scores Dashboard Widget — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-12-04
---

## 1. Overview

Home Hub dashboards show household data (tasks, meals, weather, packages), but
nothing about the outside events the household follows. This feature adds an
**NFL scoreboard widget**. It shows every game in an NFL week: away team at
home team, kickoff time in the household's timezone, game status, and the score
once a game has started. Each game card links to that game's box score on
Sleeper (`sleeper.com/nfl/scores/<slug>`).

Real-time data comes from ESPN's public scoreboard feed
(`site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard`). It needs no
API key, and it returns the current season and week, a calendar of the season,
and per-game status, scores, period and clock. The feed is undocumented, so it
is wrapped behind a provider interface in a **new `sports-service`**. That
service caches upstream responses and turns them into a stable JSON:API
contract. The browser never calls ESPN directly, which follows the same pattern
as weather-service with Open-Meteo.

Unlike every other Home Hub domain, NFL data is **global**: it is identical for
every tenant and household. The service requires authentication, but it stores
no tenant-scoped data and has no database. Widget configuration (favorite
teams) lives in the dashboard layout document, which dashboard-service already
scopes to tenant and household.

## 2. Goals

Primary goals:
- Show all games in an NFL week on a dashboard widget: teams, home/away, kickoff
  time, status, and scores.
- Refresh scores automatically about every 60 seconds while any game in the
  displayed week is live.
- Default to the current NFL week, with prev/next navigation across preseason,
  regular season and postseason weeks.
- Let a widget instance mark favorite teams, which are pinned to the top and
  visually highlighted.
- Link every game card to its Sleeper box score page in a new tab.
- Isolate the third-party feed behind a new `sports-service` with caching,
  request coalescing and stale-on-error behavior.

Non-goals:
- Other leagues or sports (the service is named `sports-service` so they can be
  added later, but only NFL is built now).
- Fantasy data, betting odds, play-by-play, possession, or down and distance.
- Notifications or alerts (score changes, kickoffs).
- Persisting historical seasons or scores.
- A standalone NFL page outside the dashboard.
- Changing the default or kiosk seed layouts. The user adds the widget to their
  home dashboard through the designer.
- A paid or keyed data provider.

## 3. User Stories

- As a household member, I want to see this week's NFL games on my dashboard so
  that I know who plays whom and when without opening another app.
- As a household member, I want kickoff times shown in my household's timezone
  so that I don't convert from Eastern time in my head.
- As a household member watching a Sunday slate, I want live scores, quarter and
  clock to update on their own so that the dashboard (including the kiosk)
  stays current.
- As a household member, I want to tap a game to open its full box score so
  that I can see stats beyond the score.
- As a fan, I want my favorite teams' games pinned and highlighted so that I see
  them first.
- As a household member, I want to step back to last week's results or ahead to
  next week's schedule so that I can check something without leaving the
  dashboard.

## 4. Functional Requirements

### 4.1 Data sourcing (sports-service)

- FR-1: sports-service fetches NFL scoreboard data from ESPN via an `nfl`
  provider client. The provider sits behind a Go interface so it can be swapped
  without touching the REST layer or the frontend.
  - Current week: `GET https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard`
  - Specific week:
    `...scoreboard?seasontype={1|2|3}&week={n}&dates={seasonYear}`
    (verified 2026-12-04: `seasontype=2&week=12&dates=2026` returns week 12, 16 events).
- FR-2: Upstream requests use a 5-second timeout and a generic User-Agent
  (`home-hub/1.0`), with no personal or household details.
- FR-3: The base URL is configurable via env (`NFL_PROVIDER_BASE_URL`, defaulting
  to the ESPN URL above) so tests can point it at an `httptest` server.
- FR-4: ESPN fields the service relies on (verified against the live feed on
  2026-12-04):
  - `season.year`, `season.type` (1 = preseason, 2 = regular, 3 = postseason),
    `week.number`, `week.teamsOnBye[]`
  - `leagues[0].calendar[]`: one entry per season type (`label`, `entries[]`
    with `label`, `value`, `startDate`, `endDate`). This drives prev/next
    navigation and week labels such as "Week 13" and "Wild Card". The
    "Off Season" entry has no weeks and is ignored.
  - `events[].id`, `events[].date` (UTC, e.g. `2026-12-04T01:15Z`)
  - `events[].status.type.name` / `.state` (`pre`|`in`|`post`) / `.completed` /
    `.shortDetail`, `events[].status.period`, `events[].status.displayClock`
  - `events[].competitions[0].competitors[]`: `homeAway`, `score` (string),
    `team.abbreviation`, `team.shortDisplayName`, `team.displayName`,
    `team.logo`, plus `records[0].summary` if present
  - `events[].competitions[0].venue.fullName` and
    `competitions[0].broadcasts[].names[]` (optional, displayed if present)
- FR-5: Malformed or partial upstream data must not crash the handler. An event
  missing required fields (id, date, two competitors with home/away) is skipped
  and logged at WARN. The rest of the week is still returned.

### 4.2 Normalization

- FR-6: Each game is normalized to the `game` shape in §5. Scores are integers.
  A score is `null` when state is `scheduled`, `postponed` or `canceled`.
- FR-7: ESPN `status.type.name` maps to a stable `state` enum:

  | ESPN `status.type.name`                     | `state`       |
  |---------------------------------------------|---------------|
  | `STATUS_SCHEDULED`                          | `scheduled`   |
  | `STATUS_IN_PROGRESS`, `STATUS_END_PERIOD`   | `in_progress` |
  | `STATUS_HALFTIME`                           | `halftime`    |
  | `STATUS_DELAYED`, `STATUS_RAIN_DELAY`       | `delayed`     |
  | `STATUS_FINAL`, `STATUS_FINAL_OVERTIME` (any `completed: true`) | `final` |
  | `STATUS_POSTPONED`                          | `postponed`   |
  | `STATUS_CANCELED`                           | `canceled`    |
  | anything else                               | derived from `state`: `pre`→`scheduled`, `in`→`in_progress`, `post`→`final` |

- FR-8: `statusDetail` passes through ESPN's `shortDetail` (e.g. "Final",
  "Final/OT", "Q3 - 4:12", "Halftime") for display. `period` and
  `displayClock` are included only when state is `in_progress`.
- FR-9: The server computes the **Sleeper box score URL** for each game. The
  rules below were verified against sleeper.com on 2026-12-04:
  - Format: `https://sleeper.com/nfl/scores/{awayAbbr}-{awayNickname}-{homeAbbr}-{homeNickname}-{YYYY-MM-DD}`
  - The away team comes first and the home team second. The example
    `kc-chiefs-lar-rams-2026-12-03` is KC @ LAR.
  - Team token: lowercase Sleeper abbreviation, `-`, then the lowercase nickname
    (ESPN `team.name`/`shortDisplayName`, e.g. `49ers`, `commanders`), with
    any spaces replaced by `-`.
  - Abbreviation mapping from ESPN to Sleeper is lowercase identity, with
    explicit overrides held in one table. Known override: `WSH` → `was`. The
    design phase must check all 32 teams against sleeper.com/nfl/scores and
    record the full table.
  - Date: the kickoff instant converted to **America/New_York** calendar date.
    For example, ESPN `2026-12-04T01:15Z` becomes `2026-12-03`, which matches
    Sleeper's slug for that Thursday night game. A late game whose UTC date has
    rolled over still uses the Eastern date.
- FR-10: Each game also carries `espnUrl` (the ESPN event link with rel
  `summary`, if present). The widget does not show it in v1. It is a fallback
  if the Sleeper link turns out wrong.

### 4.3 Week resolution and navigation

- FR-11: With no query params, the endpoint returns ESPN's current week
  (season, season type and week from the default scoreboard response).
- FR-12: With `season`, `seasonType` and `week` all given, the endpoint returns
  that week. Supplying only some of them is a 400 error.
- FR-13: The response includes `previous` and `next` week references
  (`{season, seasonType, week}` or `null`), computed from the ESPN calendar:
  - Moves within a season type step by one week.
  - The last preseason week links forward to regular-season week 1.
  - The last regular-season week links forward to postseason week 1, and the
    reverse links work the same way.
  - `previous` is `null` at preseason week 1. `next` is `null` after the Super
    Bowl.
  - Navigation across season years is out of scope.
- FR-14: Valid ranges: `seasonType` ∈ {1,2,3}. `week` must exist in the calendar
  for that season type (preseason 1–4, regular 1–18, postseason 1–4 for 2026;
  read from the calendar, not hard-coded). `season` must be between 2000 and
  the current year + 1. Values outside these ranges return 400.

### 4.4 Caching and resilience

- FR-15: The cache is in-memory, keyed by `(season, seasonType, week)`, plus a
  separate `current` key for the no-params request. Each entry records
  `fetchedAt`.
- FR-16: TTL depends on what the cached week contains:
  - **30 s** if any game is `in_progress`, `halftime` or `delayed`, or if a
    `scheduled` game's kickoff is within the past 4 hours (a kickoff is due or
    the status is lagging).
  - **10 min** if any game is `scheduled` with a kickoff in the future.
  - **6 h** if every game is `final`, `postponed` or `canceled`.
  - **10 min** for the `current` key regardless of the above, so week rollover
    is picked up. This applies unless a live game forces 30 s.
- FR-17: Concurrent cache misses for the same key are coalesced into one
  upstream request (`singleflight`).
- FR-18: If an upstream request fails (timeout, non-2xx, or invalid JSON) and a
  cached entry newer than 24 h exists, the service returns the stale entry with
  `stale: true` and logs at WARN. With no usable cache it returns **502**.
- FR-19: The cache size is bounded to 64 week entries. When full, the least
  recently used entry is evicted.

### 4.5 Dashboard widget (frontend)

- FR-20: A new widget type `nfl-scores` is registered in:
  - `shared/go/dashboard/types.go` (`WidgetTypes`)
  - `shared/go/dashboard/fixtures/widget-types.json`
  - `frontend/src/lib/dashboard/widget-types.ts`
  - a new `frontend/src/lib/dashboard/widgets/nfl-scores.ts` definition, wired
    into the widget registry

  Display name "NFL Scores", description "This week's NFL games and scores",
  `dataScope: "household"`. The widget data is not household-specific, but this
  matches how other widgets are scoped.
- FR-21: Config schema (Zod):
  - `title?: string` (max 80)
  - `favoriteTeams: string[]` (ESPN abbreviations, uppercase, each 2–4
    characters, max 8 entries, deduplicated; default `[]`)

  The designer config panel offers favorite teams as a multi-select over the 32
  NFL teams. The 32-team list is a static frontend constant (abbreviation plus
  display name).
- FR-22: Default size `{w: 6, h: 4}`, min `{w: 3, h: 3}`, max `{w: 12, h: 8}`.
  The game list scrolls inside the widget when it overflows.
- FR-23: The header shows the week label (e.g. "Week 13", "Wild Card") with prev
  and next buttons. Each button is disabled when its reference is `null`.
  Navigation state is local, in the component and not persisted. It resets to
  the current week on page reload. A "current week" affordance returns to the
  default when the user has navigated away.
- FR-24: Each game card shows:
  - away team (logo, abbreviation, nickname, record if present), then home team,
    labeled with "@" and with home/away clear in the layout
  - `scheduled`: kickoff day and time in the **household timezone** (e.g.
    "Sun 1:00 PM"), and the broadcast network if present
  - `in_progress`, `halftime` or `delayed`: both scores, `statusDetail` (e.g.
    "Q3 4:12", "Halftime"), and a "Live" indicator
  - `final`: both scores, with the winner emphasized and the loser de-emphasized,
    and "Final" or "Final/OT"
  - `postponed` or `canceled`: a status label and no scores
- FR-25: Sort order: games involving a favorite team come first, then all games
  by kickoff ascending, then by ESPN id. Cards for favorite games get a visible
  highlight (border or accent) that does not rely on color alone; it also
  includes an icon or text marker. Teams on bye are listed in a footer line,
  e.g. "Bye: BAL, IND, LV, NYJ".
- FR-26: The whole card is a link (`<a href={boxScoreUrl} target="_blank"
  rel="noopener noreferrer">`) with an accessible name such as "KC at LAR box
  score on Sleeper". It is keyboard-focusable. When the dashboard is in kiosk
  mode, links still render. Tapping one opens the new tab normally.
- FR-27: Polling uses React Query. `refetchInterval` is **60 s** while any game
  in the displayed week is `in_progress`, `halftime` or `delayed`, or is
  `scheduled` with a kickoff in the past 4 hours. Otherwise it is **10 min**.
  `refetchOnWindowFocus` stays at the project default. Query key:
  `["sports", "nfl", "scoreboard", season?, seasonType?, week?]`.
- FR-28: Loading, error and empty states use the existing dashboard widget
  primitives (`widget-error.tsx`, skeletons). An empty week ("No games this
  week") is a normal state. When `stale: true`, a subtle "Scores may be
  delayed" note is shown.
- FR-29: Team logos are loaded from the ESPN CDN URLs in the response
  (`a.espncdn.com`), with `alt` text and an abbreviation fallback if a logo
  fails to load. There is currently no CSP restricting `img-src`. If one is
  added later, `a.espncdn.com` must be allowed.
- FR-30: The widget works at mobile widths and in the kiosk dashboard. On narrow
  widths, logos may be hidden while abbreviations remain.

## 5. API Surface

### GET /api/v1/sports/nfl/scoreboard

Requires JWT, with the same auth middleware as other services. Tenant and
household context are parsed but not used to scope data.

**Query parameters** (either none, or all three):

| Name       | Type | Description                                 |
|------------|------|---------------------------------------------|
| season     | int  | Season year (e.g. 2026)                     |
| seasonType | int  | 1 = preseason, 2 = regular, 3 = postseason  |
| week       | int  | Week number within the season type          |

**Response 200** — a single JSON:API resource:

```json
{
  "data": {
    "type": "nfl-scoreboards",
    "id": "2026-2-13",
    "attributes": {
      "season": 2026,
      "seasonType": 2,
      "seasonTypeLabel": "Regular Season",
      "week": 13,
      "weekLabel": "Week 13",
      "startDate": "2026-12-02T08:00:00Z",
      "endDate": "2026-12-09T07:59:00Z",
      "isCurrent": true,
      "previous": { "season": 2026, "seasonType": 2, "week": 12 },
      "next": { "season": 2026, "seasonType": 2, "week": 14 },
      "teamsOnBye": ["BAL", "IND", "LV", "NYJ"],
      "fetchedAt": "2026-12-04T15:02:11Z",
      "stale": false,
      "games": [
        {
          "id": "401873096",
          "kickoff": "2026-12-04T01:15:00Z",
          "state": "final",
          "statusDetail": "Final",
          "period": null,
          "displayClock": null,
          "away": {
            "abbreviation": "KC", "name": "Chiefs", "displayName": "Kansas City Chiefs",
            "logoUrl": "https://a.espncdn.com/i/teamlogos/nfl/500/scoreboard/kc.png",
            "record": "9-3", "score": 17, "winner": true
          },
          "home": {
            "abbreviation": "LAR", "name": "Rams", "displayName": "Los Angeles Rams",
            "logoUrl": "https://a.espncdn.com/i/teamlogos/nfl/500/scoreboard/lar.png",
            "record": "8-4", "score": 10, "winner": false
          },
          "venue": "SoFi Stadium",
          "broadcast": "Prime Video",
          "boxScoreUrl": "https://sleeper.com/nfl/scores/kc-chiefs-lar-rams-2026-12-03",
          "espnUrl": "https://www.espn.com/nfl/game/_/gameId/401873096/chiefs-rams"
        }
      ]
    }
  }
}
```

Field rules:
- `id` = `{season}-{seasonType}-{week}`.
- `isCurrent` is true when this week matches the provider's current week.
- `score` is an int or null (FR-6). `winner` is a bool, and null unless the
  game is `final`.
- `record`, `venue`, `broadcast`, `espnUrl`, `logoUrl` are nullable.
- All timestamps are RFC 3339 UTC.

The games are an embedded attribute array, not separate resources, because a
week is always fetched and rendered as a unit, and games have no independent
lifecycle in Home Hub. The design phase may revisit this, but must keep the
shape the frontend consumes stable.

**Errors** (JSON:API error objects):

| Status | Condition                                                          |
|--------|--------------------------------------------------------------------|
| 400    | Some but not all of season/seasonType/week given; non-integer; out of range (FR-14) |
| 401    | Missing or invalid JWT                                             |
| 404    | Valid parameters but week not present in the provider calendar     |
| 502    | Upstream failure and no cache entry newer than 24 h (FR-18)        |

### Routing

- `/api/v1/sports` → `sports-service`, in `deploy/compose/nginx.conf` and
  `deploy/k8s/ingress.yaml` (both ingress blocks that route `/api/v1/weather`
  today).

## 6. Data Model

- **No database tables and no migrations.** sports-service holds only an
  in-memory cache (§4.4). It does not import `shared/go/database` and needs no
  `DB_*` config.
- **No `tenant_id`.** This is a deliberate, documented exception to the
  tenant-scoping convention: NFL data is global and public, and no tenant or
  household data is stored or returned. Authentication is still enforced so the
  endpoint can't be used as an open proxy.
- **Widget config** (`favoriteTeams`, `title`) is stored in the existing
  dashboard layout JSON owned by dashboard-service, which is already scoped by
  tenant and household (plus user for personal dashboards). The JSON must stay
  within the existing `MaxWidgetConfigBytes` (4 KB). 8 abbreviations is far
  below that.
- Layout schema version is unchanged: adding a widget type is additive.

## 7. Service Impact

| Area | Change |
|------|--------|
| **sports-service (new)** | New Go module at `services/sports-service/` following the weather-service layout: `cmd/main.go`, `internal/config`, `internal/nfl` (provider client, ESPN DTOs, normalization, Sleeper URL builder, abbreviation table), `internal/scoreboard` (processor, cache, REST resource + JSON:API model), `Dockerfile`, `README.md`, `docs/domain.md`, `docs/rest.md`, `docs/storage.md` (stating there is no persistence). Uses shared auth/server/logging modules. |
| **shared/go/dashboard** | Add `"nfl-scores"` to `WidgetTypes` and `fixtures/widget-types.json`; update `types_test.go` expectations. A `shared/` change triggers the all-images docker leg of `tools/verify.sh`. |
| **frontend** | `lib/dashboard/widget-types.ts`, `lib/dashboard/widgets/nfl-scores.ts`, registry wiring, `components/features/dashboard-widgets/nfl-scores-adapter.tsx`, a widget component under `components/features/sports/`, an API client plus a `use-nfl-scoreboard` React Query hook, JSON:API types, an NFL teams constant, and a config panel favorite-teams multi-select. Tests for sorting, timezone formatting, state rendering, polling interval selection and the config schema. |
| **dashboard-service** | No code changes. It validates widget types through the shared allowlist. |
| **Deploy / CI** | `deploy/compose/docker-compose.yml` service entry; `deploy/compose/nginx.conf` route; `deploy/k8s/sports-service.yaml`; `deploy/k8s/ingress.yaml` routes; `.forgejo/workflows/pr-validation.yml` and `main-build.yml` change filters and build matrix; `tools/verify.sh` service list (docker leg); `scripts/build-sports.sh` and `scripts/test-all.sh`, mirroring weather-service. |
| **Docs** | `docs/architecture.md` (service list, routing table, responsibilities section); root `CLAUDE.md` service count (12 → 13). |

## 8. Non-Functional Requirements

- **Upstream load:** At most one upstream request per cache key per TTL window
  per replica, regardless of how many dashboards are open (FR-16, FR-17). With
  60 s client polling and a 30 s server TTL, a live Sunday costs at most about
  2 upstream calls per minute per replica.
- **Latency:** A cache hit returns in under 50 ms at the service. A cache miss
  is bounded by the 5 s upstream timeout.
- **Freshness:** During live games, a displayed score is at most about 90 s
  behind ESPN (60 s poll + 30 s TTL).
- **Security:** JWT required. Query params are strictly validated as integers
  and are never interpolated into the upstream URL as raw strings. The upstream
  host is fixed by config and not caller-controlled, so there is no SSRF.
  External links use `rel="noopener noreferrer"`. No PII or household data is
  sent upstream.
- **Observability:** Structured logs for upstream fetches (key, status code,
  duration, cache hit/miss/stale), WARN on skipped malformed events and on
  serving stale data. Follow existing service logging conventions.
- **Resilience:** Stale-on-error (FR-18). If the provider changes shape, the
  failure is isolated to sports-service, and the widget shows its error state
  rather than breaking the dashboard.
- **Multi-tenancy:** No tenant data is stored (§6). Widget config tenancy is
  inherited from dashboard-service.
- **Testing:** The provider client is tested against recorded ESPN fixtures
  (current week, a past final week, a live in-progress sample, malformed
  event). The Sleeper URL builder is table-tested, including the `WSH`→`was`
  override and an Eastern-date rollover case
  (`2026-12-04T01:15Z` → `2026-12-03`). Cache TTL selection and singleflight
  are unit-tested. Frontend tests are as listed in §7.

## 9. Open Questions

- **Full abbreviation override table:** Only `WSH`→`was` has been observed. The
  design phase must check all 32 teams on sleeper.com/nfl/scores (e.g. `JAX`,
  `LAR`/`LAC`, `LV`) and commit the table.
- **Postseason and neutral-site slugs:** It is unverified that Sleeper uses the
  same away-first slug for playoff and Super Bowl games (neutral site,
  designated home team). Until verified, apply the same rule.
- **Logo hotlinking:** v1 loads logos straight from ESPN's CDN. If that turns
  out to be unreliable or undesirable, a follow-up could bundle 32 static logos.
- **Provider drift:** ESPN's feed is undocumented. If it breaks, the documented
  fallback is a keyed provider behind the same interface. No work is planned
  for that now.

## 10. Acceptance Criteria

- [ ] `services/sports-service` exists, builds, and is wired into compose,
      nginx, k8s (deployment + ingress), Forgejo workflows, `tools/verify.sh`
      and `scripts/`.
- [ ] `GET /api/v1/sports/nfl/scoreboard` with no params returns the current
      NFL week as an `nfl-scoreboards` resource matching §5, including
      `previous`/`next`, `teamsOnBye`, and all games.
- [ ] With `season/seasonType/week` it returns that week. Partial or invalid
      params return 400. A week missing from the calendar returns 404. A
      request without a JWT returns 401.
- [ ] ESPN statuses map to the `state` enum per FR-7. Scores are ints or null
      per FR-6.
- [ ] `boxScoreUrl` for KC @ LAR kicking off `2026-12-04T01:15Z` is exactly
      `https://sleeper.com/nfl/scores/kc-chiefs-lar-rams-2026-12-03`, and a
      Washington game uses `was-commanders`.
- [ ] Cache TTLs follow FR-16. Concurrent misses produce one upstream call.
      Upstream failure with a cache under 24 h old serves `stale: true`.
      Without a cache it returns 502.
- [ ] `nfl-scores` is in the Go and TS widget allowlists and the shared fixture.
      Dashboard-service accepts layouts containing it.
- [ ] The widget appears in the designer palette. It can be added to the home
      dashboard and saved. The favorite-teams multi-select persists in the
      widget config.
- [ ] The widget renders scheduled, live, halftime, final, postponed and
      canceled games per FR-24. Kickoff times are in the household timezone.
- [ ] Favorite-team games are sorted first and highlighted with a non-color-only
      marker. Bye teams are listed.
- [ ] Prev/next navigation works across the season-type boundaries in FR-13.
      Buttons are disabled at the ends.
- [ ] Each card opens the Sleeper box score in a new tab with
      `rel="noopener noreferrer"` and an accessible name.
- [ ] The widget polls every 60 s while games are live and every 10 min
      otherwise.
- [ ] Loading, error, empty and stale states render. The widget works at mobile
      width and in kiosk mode.
- [ ] sports-service docs (`domain.md`, `rest.md`, `storage.md`, `README.md`)
      and `docs/architecture.md` are updated.
- [ ] Flagless `tools/verify.sh` exits 0, and the code-review gate has run.
