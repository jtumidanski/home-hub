# REST API

All endpoints are prefixed with `/api/v1` and require JWT authentication. Responses use JSON:API format.

## Endpoints

### GET /api/v1/sports/nfl/scoreboard

Returns the NFL scoreboard for one week. With no query parameters, returns the current week.

**Parameters:**

| Name       | In    | Type | Required | Description                                  |
|------------|-------|------|----------|----------------------------------------------|
| season     | query | int  | no*      | Season year, 2000 to next year (New York time) |
| seasonType | query | int  | no*      | 1 preseason, 2 regular season, 3 postseason  |
| week       | query | int  | no*      | Week number, 1 to 30                         |

\* `season`, `seasonType` and `week` must be supplied together or not at all.

**Response:** JSON:API `nfl-scoreboards` resource. The id is `<season>-<seasonType>-<week>`.

| Attribute       | Type           | Notes                                   |
|-----------------|----------------|-----------------------------------------|
| season          | int            |                                         |
| seasonType      | int            |                                         |
| seasonTypeLabel | string         |                                         |
| week            | int            |                                         |
| weekLabel       | string         |                                         |
| startDate       | RFC 3339 UTC   |                                         |
| endDate         | RFC 3339 UTC   |                                         |
| isCurrent       | bool           | Whether this is the current week        |
| previous        | week ref/null  | `{season, seasonType, week}`            |
| next            | week ref/null  | `{season, seasonType, week}`            |
| teamsOnBye      | []string       | Always an array                         |
| fetchedAt       | RFC 3339 UTC   | When the data was fetched from upstream |
| stale           | bool           | True when served past TTL after an upstream failure |
| games           | []game         | Always an array                         |

Game: `id`, `kickoff`, `state` (`scheduled`, `in_progress`, `halftime`, `delayed`, `final`, `postponed`, `canceled`), `statusDetail`, `period` (nullable), `displayClock` (nullable), `away` and `home` (team), `venue`, `broadcast`, `boxScoreUrl`, `espnUrl` (all nullable).

Team: `abbreviation`, `name`, `displayName`, `logoUrl`, `record`, `score`, `winner` (the last four nullable).

Nullable fields serialize as explicit `null`. `boxScoreUrl` is null when either team has no known Sleeper abbreviation.

**Errors:**

| Status | Title                | When                                                                                  |
|--------|----------------------|---------------------------------------------------------------------------------------|
| 400    | Invalid Parameters   | Some but not all of the three parameters supplied, a non-integer, or a value out of range |
| 404    | Week Not Found       | The week is not in the season calendar                                                |
| 502    | Scores Unavailable   | Upstream failed and no cached copy within the 24 hour stale limit exists              |
| 500    |                      | Any other failure                                                                     |

400, 404, 502 and 500 are JSON:API error objects. A 401 is a plain-text response from the shared auth middleware, not a JSON:API error.
