# SDD ledger — plan: docs/tasks/task-060-nfl-scores-widget/plan.md

Spec: docs/tasks/task-060-nfl-scores-widget/design.md (PRD prd.md). Mode: headless (CLAUDE_DRIVE=1).

## Pre-flight scan

| Pair / task | Produces → consumes | Finding |
|---|---|---|
| T1 → T3,T4,T5,T6 | domain model, builders, Provider, sentinel errors | consistent |
| T2 → T5 | sleeper.BoxScoreURL/TeamRef | consistent |
| T3 → T4 | cache/ttl unexported API, same package | consistent |
| T4 → T6 | Service/Processor/Request/Result; fakeProvider/fakeClock in processor_test.go reused by resource_test.go (same package) | consistent |
| T5 → T6 | espn.NewClient | consistent |
| T6 → T7 | go.mod replace list decides Dockerfile COPY lines | consistent |
| T8 → T10,T11 | types, hook, helpers, NFL_TEAM_ABBRS/LABELS | consistent |
| T9 → T11 | array-of-enum meta contract (.meta before .default) | consistent; refine keeps ZodArray in zod 4 |
| T10 → T11 | NflScoreboardWidget | consistent |
| T1 | tests vs code | self-consistent |
| T2 | tests vs code; 33-entry map | self-consistent |
| T3 | Step 4 says `-race` | conflicts with task-implementer contract (no -race) — ruled below |
| T4 | Step 2/4 `-race` | same — ruled below |
| T5 | fixture capture via curl to ESPN (public, read-only) | ok; hand-authored fallback allowed by plan |
| T6 | Step 4 `-race` | same — ruled below |
| T7 | Step 2 docker build/run/curl; Step 3 `docker compose config -q` | conflicts with task-implementer contract (no docker) — ruled below |
| T8 | npm ci before first frontend task | ok |
| T9, T10, T11 | self-consistent | — |

Ruling: implementers run plan test commands without `-race`; the controller's background gate for T3–T6 appends `cd services/sports-service && go test -race ./...` — verify.sh has no race leg and the implementer contract forbids it — if wrong, a race slips to CI (no race leg there either), cost: one fix round later.
Ruling: T7 implementer skips Step 2 (docker build/run/curl 401) and the `docker compose config -q` check; the controller runs `docker compose ... config -q` itself, and the image build is covered by the flagless verify docker leg at branch end; the 401 curl folds into the manual smoke — cost if wrong: a Dockerfile bug surfaces at branch end instead of T7.

Gate launched: tools/verify.sh --quick --base d48eff0 (Task 1 range) → /tmp/gate-task-060-1.log
Agent: Task 1 type=task-implementer model=sonnet status=DONE commit=2d1f8ac
Agent: Task 1 type=task-reviewer model=sonnet status=DONE commit=2d1f8ac verdict=APPROVED caused-fix=no
Note: Task 1 reviewer returned its review inline and did not write task-1-review.md (it says it was told not to, but the dispatch did not say that). Non-blocking: Game/TeamLine pointer fields are shared with the builder caller rather than copied.
Task 1: complete (commits d48eff0..2d1f8ac, review clean)
Gate: d48eff0..2d1f8ac PASS (--quick; docker skipped). Last gated: 2d1f8ac.
Gate launched: tools/verify.sh --quick --base 2d1f8ac (Task 2 range) → /tmp/gate-task-060-2.log
Agent: Task 2 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=9977030
Ruling: Task 2's DST test row follows the implementer's correction, not the plan. DST ends 2026-11-01 06:00Z, so 2026-11-01T04:30Z is 00:30 EDT on Nov 1 and the plan's expected `2026-10-31` was wrong. The test now has two boundary rows: 2026-11-02T04:30Z gives 11-01, and 2026-11-01T03:30Z gives 10-31. Cost if wrong: one test row.
Agent: Task 2 type=task-reviewer model=sonnet status=DONE commit=9977030 verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 2): the 2026-11-01T03:30Z DST row does not discriminate EDT from EST, so 05:30Z would pin the pre-boundary side. The ZONEINFO test is a weak tzdata guard. Both are in task-2-review.md.
Task 2: complete (commits 2d1f8ac..9977030, review clean)
Gate: 2d1f8ac..9977030 PASS (--quick). Last gated: 9977030.
Gate launched: tools/verify.sh --quick --base 9977030 + sports-service go test -race (Task 3 range) → /tmp/gate-task-060-3.log
Agent: Task 3 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=1d1673b
Agent: Task 3 type=task-reviewer model=sonnet status=DONE commit=1d1673b verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 3): TestCache uses sequential subtests with distinct setups rather than a single table, which is looser than DOM-20. Details in task-3-review.md.
Task 3: complete (commits 9977030..1d1673b, review clean)
Gate: 9977030..1d1673b PASS (--quick + go test -race). Last gated: 1d1673b.
Gate launched: tools/verify.sh --quick --base 1d1673b + sports-service go test -race -count=3 (Task 4 range) → /tmp/gate-task-060-4.log
Agent: Task 4 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=c4ff260
Gate: 1d1673b..c4ff260 FAIL. The quick verify passed, but `go test -race -count=3` failed in TestProcessorGet/singleflight with "calls = 2" (processor_test.go:177). That range goes into Task 4's fix round.
Agent: Task 4 type=task-reviewer model=sonnet status=DONE commit=c4ff260 verdict=CHANGES_REQUIRED caused-fix=yes
Task 4: minor (deferred): the stale WARN log omits the duration_ms and shared fields (processor.go:90).
Gate launched: tools/verify.sh --quick --base 1d1673b + go test -race -count=3 (Task 4 range incl. fix e2d4b05) → /tmp/gate-task-060-4b.log
Agent: Task 4 type=task-implementer model=sonnet status=DONE commit=e2d4b05
Agent: Task 4 type=task-reviewer model=sonnet status=DONE commit=e2d4b05 verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 4: fix round 1/5 (2 addressed, 0 open — the unknown provider error is no longer rewrapped as ErrUpstream; the singleflight check-then-act race is closed by re-checking the cache inside fetch; commits c4ff260..e2d4b05)
Task 4: minor (deferred): the unknown-error subtest does not seed a stale entry, so "no stale/not cached" for unknown errors is untested. The fetch re-check has no dedicated deterministic test. The singleflight test does not prove coalescing.
Gate: 1d1673b..e2d4b05 PASS (--quick + go test -race -count=3). Last gated: e2d4b05.
Task 4: complete (commits 1d1673b..e2d4b05, review clean)
Carry-forward for later tasks: Task 6 controller resolution: the Processor now returns unknown provider errors unchanged, so the handler's default branch maps them to 500. The race check stays in the controller gate (pre-flight ruling) for T5/T6.
Handoff after Task 4 (4 plan tasks completed this controller session)
