# Domain

## Scoreboard

### Responsibility

Fetches the NFL scoreboard (schedule, live scores and the season calendar) from ESPN, normalizes it into an immutable domain model, caches it in memory, and serves it by week. Data is global; the service does not use tenant or household context.

### Core Models

**Scoreboard** (`scoreboard.Scoreboard`): week (`CalendarWeek`), previous and next `WeekRef`, teams on bye, games, and the full season calendar (used for navigation and validation, not serialized).

**WeekRef**: season, seasonType, week. Comparable, used as the cache key.

**CalendarWeek**: week ref, label, season type label, start and end time.

**Game**: id, kickoff, state, status detail, optional period and display clock, away and home `TeamLine`, optional venue, broadcast, box score URL and ESPN URL.

**TeamLine**: abbreviation, name, display name, optional logo URL, record, score and winner.

**Result**: a `Scoreboard` plus `FetchedAt`, `Stale` and `IsCurrent`. These describe a serving of the model and are not stored on it.

Models are built through a builder that validates the week ref is non-zero and that every game has an id, a non-zero kickoff and both teams.

### Game States

`scheduled`, `in_progress`, `halftime`, `delayed`, `final`, `postponed`, `canceled`.

- Live: `in_progress`, `halftime`, `delayed`
- Settled: `final`, `postponed`, `canceled`

### Cache TTL Policy

The TTL is chosen per cached scoreboard, first matching rule wins:

| Condition                                                                                   | TTL        |
|---------------------------------------------------------------------------------------------|------------|
| Any game is live, or a scheduled game kicked off within the last 4 hours                    | 30 seconds |
| The entry is the current-week key                                                           | 10 minutes |
| Any scheduled game has a kickoff in the future                                              | 10 minutes |
| Otherwise (all settled, empty week, or scheduled games more than 4 hours past kickoff)      | 6 hours    |

Other limits: a week missing from the calendar is negatively cached for 6 hours; when the upstream fails an expired entry is served with `stale: true` up to 24 hours old; the cache holds 64 entries (LRU). Concurrent requests for the same key are collapsed with singleflight.

### Sleeper Box-Score URL Rule

`https://sleeper.com/nfl/scores/<away>-<awayNickname>-<home>-<homeNickname>-<date>`

- `<away>` and `<home>` are the Sleeper tokens from the table below.
- Nickname tokens are lowercased, whitespace runs become `-`, and characters outside `[a-z0-9-]` are dropped.
- `<date>` is the kickoff date in America/New_York (`YYYY-MM-DD`). The timezone database is embedded in the binary (`time/tzdata`) because the runtime image has none.
- If either abbreviation is not in the table the URL is omitted (`boxScoreUrl` is null).
- Postseason and the Super Bowl use the same rule, with the ESPN-designated home team as home.

The table maps ESPN abbreviations to Sleeper tokens (33 rows: 31 identity rows lowercased, `WSH` to `was`, and a defensive `WAS` to `was`):

| ESPN | Sleeper |
|------|---------|
| ARI | ari |
| ATL | atl |
| BAL | bal |
| BUF | buf |
| CAR | car |
| CHI | chi |
| CIN | cin |
| CLE | cle |
| DAL | dal |
| DEN | den |
| DET | det |
| GB | gb |
| HOU | hou |
| IND | ind |
| JAX | jax |
| KC | kc |
| LAC | lac |
| LAR | lar |
| LV | lv |
| MIA | mia |
| MIN | min |
| NE | ne |
| NO | no |
| NYG | nyg |
| NYJ | nyj |
| PHI | phi |
| PIT | pit |
| SEA | sea |
| SF | sf |
| TB | tb |
| TEN | ten |
| WSH | was |
| WAS | was |
