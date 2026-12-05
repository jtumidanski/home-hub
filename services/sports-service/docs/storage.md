# Storage

sports-service has no persistence. It owns no database schema, runs no migrations and holds no tenant data; the scoreboard is global (not tenant or household scoped).

## In-memory cache

Normalized scoreboards are held in a fixed-capacity (64 entries) in-memory LRU keyed by week reference (season, seasonType, week), with a separate current-week key. Expired entries are retained so they can be served stale when the upstream fails (up to 24 hours). The cache is lost on restart and is not shared between replicas. See [domain.md](domain.md) for the TTL policy.

## Guideline checklist: not applicable by design

Because the service has no persistence and is GET-only, the following backend checklist items are N/A by design:

| Item    | Description                      | Reason                          |
|---------|----------------------------------|---------------------------------|
| DOM-02  | `ToEntity`                       | No entities                     |
| DOM-03  | `Make(Entity)`                   | No entities                     |
| DOM-08  | Input handlers                   | GET-only, no request bodies     |
| DOM-10  | Test DB tenant callbacks         | No database                     |
| DOM-11  | Lazy DB providers                | No database                     |
| DOM-15  | Entity creation                  | No entities                     |
| DOM-16  | `administrator.go`               | No writes                       |
| DOM-19  | Request models                   | GET-only, no request bodies     |
