# SDD ledger — plan: docs/tasks/task-061-ai-agent-access/plan.md

Mode: headless (CLAUDE_DRIVE set). Spec: design.md + prd.md.

## Pre-flight scan

| Pair / task | Produces vs consumes | Found |
|---|---|---|
| 1 / 2 | `MembershipChecker` interface vs `HTTPChecker` | consistent |
| 1 / 3 | `Access`, `RequireInternalToken`, `MustHaveInternalToken` | consistent |
| 2 / 3 | `CheckResponse` JSON and path vs endpoint body | consistent (tenant-only gives null household) |
| 3 / 4,5,6 | `access` leaf package vs its users | consistent; avoids the membership/preference cycle |
| 4 / 5, 4 / 6 | both edit household, invitation, preference | sequential, different rules; no contradiction |
| 1 / 8,10,11,12 | rename to LegacyMiddleware, adopt, delete | consistent; 12 must be last |
| 7 / 8,10,11 | `WithHouseholdFilter`, `RegisterHouseholdCallbacks` | consistent |
| 7 / 9 | filter vs tenant-wide ingredient operations | 9 opts out explicitly; consistent |
| 8 / 9 | both edit recipe-service, different packages | consistent |
| 1 / 13,14 | two `Claims` structs | tags must match; 14 tests it |
| 13 / 14 | `cmd/api.go`, issuer, apikey package | consistent |
| 14 / 15 | `ExchangeResponse` vs `HTTPExchanger` | consistent; 2 s timeout covers the 1 s check |
| 15 / 16 | principal, limiter, `mountMCP` | limiter built in 15, used in 16; consistent |
| 16 / 17 / 18 | registry counts | 16 read; 16 + 17 = 33 write; 8 destructive; matches the contract test |
| 17 / 18 | write log has "exactly" nine fields vs added batch counts | conflict, ruled below |
| 13 / 20 | `expires_in_days` null vs omitted | consistent |
| 4 / 19 | onboarding headers vs identity routes | consistent |
| 15 / 21 | service exists before verify.sh, CI and Compose wiring | expected gap until 21 |
| 12 / 21 | `ACCOUNT_SERVICE_URL` rename vs manifests | consistent |
| 21 / 22 | count 13 to 14 in scripts, then docs | consistent |

Each task alone (tests vs code, files created vs touched): 1-16 and 18-22 self-consistent. 17: "exactly" nine fields vs "create tools log the created ID", ruled below. All tasks: file lists are headed `**Files:**`, not `### Files`, ruled below.

Ruling: only `add_shopping_items` adds `attempted` and `succeeded` to the nine write-log fields; created IDs go inside `targets` — design 7.7 asks for batch counts — a test edit if wrong.
Ruling: the controller rewrites `**Files:**` to `### Files` in each generated brief and appends patterns to copy — task-implementer looks for that heading — no cost.
Ruling: every implementer and reviewer runs on sonnet, including the final review — docs/agent-dispatch.md overrides the plugin's model advice and no task is tagged opus — an extra fix round if wrong.

## Progress

Task 1: gate PASS (e8cf19f..9beaea5, --quick). last-gated-commit 9beaea5
Agent: Task 1 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=9beaea5
Agent: Task 1 type=task-reviewer model=sonnet verdict=CHANGES_REQUIRED caused-fix=yes
Ruling: commit trailers name the model that wrote the commit (Sonnet 5.6), not the plan's Opus 5.6 — attribution should be accurate — a cosmetic amend if wrong.
Task 1: minor (deferred): AssertRoutesGuarded passes when every /api/v1 route is exempt
Task 1: minor (deferred): LegacyMiddleware logs the raw jwt error until Task 12 deletes it
Agent: Task 1 type=task-implementer model=sonnet status=DONE commit=99507d8
Agent: Task 1 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 1: fix round 1/5 (1 addressed, 0 open; commits 9beaea5..99507d8)
Task 1: minor (deferred): an exempt entry covers both an exact and a prefix route with the same template
Task 1: complete (commits e8cf19f..99507d8)
Agent: Task 2 type=task-implementer model=sonnet status=DONE commit=ba2d230
Agent: Task 2 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 2: gate PASS (9beaea5..ba2d230, --quick). last-gated-commit ba2d230
Task 2: minor (deferred): TestHTTPChecker_Timeout does not pin the 500 ms attempt limit
Task 2: minor (deferred): HTTPChecker accepts a 200 with `{}` as a denial (so WaitReady reports ready) and `{"allowed":true}` without a tenant
Task 2: minor (deferred): HTTPChecker retries malformed responses as if they were connection errors
Task 2: complete (commits 99507d8..ba2d230)
Agent: Task 3 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=adf7f3e
Agent: Task 3 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Ruling: the missing INTERNAL_SERVICE_TOKEN in k8s and .env.example is left to Task 21, which owns it — the branch deploys as a whole — no cost.
Task 3: minor (deferred): TestCheck_IgnoresAmbientTenant would pass without WithoutTenantFilter (callback does not match access.Membership)
Task 3: complete (commits ba2d230..adf7f3e)
Task 3: gate PASS (ba2d230..adf7f3e, --quick). last-gated-commit adf7f3e
Agent: Task 4 type=task-implementer model=sonnet status=DONE commit=84b1641
Agent: Task 4 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 4: gate PASS (adf7f3e..84b1641, --quick). last-gated-commit 84b1641
Ruling: `canCreateHousehold` keeps meaning "owner of the active household" — no spec rule changes it and it only hides a button, the server stays authoritative — an owner of another household in the tenant must switch households first to see the button.
Task 4: minor (deferred): no test fails if CreateAuthorized stops locking the tenant row; TestLockTenantSQL covers only lockByID
Task 4: minor (deferred): no handler-level test for the no-memberships status or a malformed hint header on GET /contexts/current
Task 4: minor (deferred, predates branch): invitation Accept is not transactional, so its cross-tenant check can race
Task 4: complete (commits adf7f3e..84b1641)
Note: `go.work.sum` has two added checksum lines, written by the Go toolchain in workspace mode. It is left uncommitted; commit it with Task 15, which edits `go.work`.
Note: briefs come from `tools/task-brief.sh`, then `**Files:**` becomes `### Files`, and patterns plus the plan's Global Constraints are appended. Reports and reviews are in `.superpowers/sdd/plan/`.
Handoff after Task 4 (4 tasks completed this session)
Agent: Task 5 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=b3b27e4
Agent: Task 5 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 5: gate PASS (84b1641..b3b27e4, --quick). last-gated-commit b3b27e4
Ruling: `owner` becomes a valid invitation role — the plan's table lets an owner invite an owner, which returned 422 before — a one-line revert if wrong.
Task 5: minor (deferred to Task 22): account-service docs/domain.md:256 lists the old invitation roles
Task 5: minor (deferred): PATCH /memberships stores any non-empty role, POST returns 422 for an unknown one
Task 5: minor (deferred, predates branch): an invitation with an empty email inserts a row before returning 400
Task 5: minor (deferred): the tenant condition in getMembersByHousehold is untested (Postgres-only SQL); no household test for checker failure = 500
Task 5: minor (deferred, predates branch): POST /memberships accepts a user from another tenant, invitation accept does not
Task 5: complete (commits 2b6fa22..b3b27e4)
Ruling: `UpdateRequest` for preferences gains the `activeHousehold` relationship — the UI already sends it and gets 400 today, and Task 6 names both forms — no cost.
Agent: Task 6 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=7b3bb4d
Agent: Task 6 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Ruling: "validate every field before writing any" (Task 6) binds the preference update, not the retention category patch — it stands beside the preference rule and the retention behavior predates the branch — a small validation pass if wrong.
Task 6: minor (deferred, predates branch): retention PATCH can write some categories before returning 400 for another
Task 6: minor (deferred): no test checks the RunScope that GET /retention-runs passes to ListRuns
Task 6: minor (deferred to Task 22): account-service docs/rest.md:380 lacks the new 403 and 404 for PATCH /preferences/{id}
Task 6: complete (commits b3b27e4..7b3bb4d)
Task 6: gate PASS (b3b27e4..7b3bb4d, --quick). last-gated-commit 7b3bb4d
Agent: Task 7 type=task-implementer model=sonnet status=DONE commit=9f89997
Agent: Task 7 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 7: minor (deferred): the doc comment omits that Save on a slice is always an unfiltered upsert
Task 7: minor (deferred): a named `gorm:"embedded"` field holding a household-owned struct is not detected
Task 7: minor (deferred, same as the tenant filter): a chained `.Or(...)` escapes both filters; the four target services have no `.Or(` calls
Task 7: complete (commits 7b3bb4d..9f89997)
Note: for Tasks 8 to 11, confirmed against GORM 1.31.2: `Save` on a row the filter excludes falls back to an unfiltered upsert, and `Scan`, `Row` and `Rows` skip the filter. Each brief must list the service's `Save` and `Scan` calls.
Note: the Task 8 brief is finished in `.superpowers/sdd/plan/task-8-brief.md`, with patterns and constraints. Do not regenerate it; dispatch it.
Handoff after Task 7 (gate 7b3bb4d..9f89997 unreconciled)
