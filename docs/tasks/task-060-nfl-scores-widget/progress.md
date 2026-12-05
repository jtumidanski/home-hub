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
Resumed (session 2) at Task 5. BASE b1538d2.
Agent: Task 5 type=task-implementer model=sonnet status=DONE commit=47edbf1
Note: Task 5 implementer and reviewer both returned inline and did not write report/review files, citing a "no report files" rule (same as Task 1). The controller transcribed both into the workspace.
Gate: e2d4b05..47edbf1 PASS (--quick + go test -race -count=3). Last gated: 47edbf1.
Agent: Task 5 type=task-reviewer model=sonnet status=DONE commit=47edbf1 verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 5): the off-season test asserts only that Label is non-empty and is not table-driven. Client.Current has no off-season test. Skipping an event with no status is stricter than the design. Week(type 4) gives 404 by design. Details in task-5-review.md.
Task 5: complete (commits b1538d2..47edbf1, review clean)
Agent: Task 6 type=task-implementer model=sonnet status=DONE commit=9345dd5
Gate: 47edbf1..9345dd5 PASS (--quick + go test -race -count=3). Last gated: 9345dd5.
Agent: Task 6 type=task-reviewer model=sonnet status=DONE commit=9345dd5 verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 6): six minor notes in task-6-review.md. The LoadLocation failure falls back to UTC (unreachable because tzdata is embedded). The rest_test subtests are not strictly table-driven. TransformSlice is only tested for length. The processor's error text goes into the 400 detail.
Task 6: complete (commits 47edbf1..9345dd5, review clean)
Agent: Task 7 type=task-implementer model=sonnet status=DONE commit=f283b30
Controller check (Task 7 pre-flight ruling): `docker compose -f deploy/compose/docker-compose.yml config -q` exited 0. Docker build/run was skipped; the flagless verify at branch end builds the image.
Gate: 9345dd5..f283b30 PASS (--quick). Last gated: f283b30.
Agent: Task 7 type=task-reviewer model=sonnet status=DONE commit=f283b30 verdict=APPROVED caused-fix=no
Parked (non-blocking, Task 7): build-all.sh and test-all.sh follow weather's already incomplete coverage. docs/verification.md still cites .github/workflows/pr.yml, which doesn't exist (pre-existing). The k8s image uses weather's registry prefix `registry.tumidanski/jtumidanski/` (matches the template).
Task 7: complete (commits 9345dd5..f283b30, review clean)
Agent: Task 8 type=task-implementer model=sonnet status=DONE commit=f68266e
Note: Task 8's formatKickoff normalizes U+202F/U+00A0 to a space and strips en-US's post-weekday comma to produce "Thu 8:15 PM". `frontend/node_modules` is now installed in this worktree (npm ci; lockfile unchanged).
Gate: f283b30..f68266e PASS (--quick). Last gated: f68266e.
Agent: Task 8 type=task-reviewer model=sonnet status=DONE commit=f68266e verdict=APPROVED caused-fix=no
Task 8: complete (commits f283b30..f68266e, review clean)
Carry-forward: dispatch prompts must explicitly require writing the report/review file. The Task 1 and Task 5 agents skipped it, citing a "no report files" default.
Handoff after Task 8 (4 plan tasks completed this controller session; last gated f68266e)
Resumed (session 3) at Task 9. BASE 833f2dd.
Gate launched: tools/verify.sh --quick --base f68266e (Task 9 range) → /tmp/gate-task-060-9.log
Agent: Task 9 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=c1f3e49
Ruling: Task 9's option labels are "LAR"/"SF", not the brief's "Lar"/"Sf". `toTitleCase` only uppercases first letters, so the brief was wrong and the code behaves as designed. The base-ui Checkbox exposes `aria-disabled`, so the test asserts that instead of `toBeDisabled()`. Cost if wrong: two test assertions.
Agent: Task 9 type=task-reviewer model=sonnet status=DONE commit=c1f3e49 verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 9): there is no assertion that a disabled box re-enables after a deselect. Details in task-9-review.md.
Task 9: complete (commits 833f2dd..c1f3e49, review clean)
Gate: f68266e..c1f3e49 PASS (--quick). Last gated: c1f3e49.
Gate launched: tools/verify.sh --quick --base c1f3e49 (Task 10 range) → /tmp/gate-task-060-10.log
Agent: Task 10 type=task-implementer model=sonnet status=DONE commit=eccda3a
Agent: Task 10 type=task-reviewer model=sonnet status=DONE commit=eccda3a verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, Task 10): the error branch has no Card/header wrapper, which is cosmetic. A state with no data, no error and not loading shows the skeleton indefinitely. When a logo is missing, a card shows the abbreviation twice (badge and row text). Details in task-10-review.md.
Task 10: complete (commits c1f3e49..eccda3a, review clean)
Gate: c1f3e49..eccda3a PASS (--quick). Last gated: eccda3a.
Gate launched: tools/verify.sh --quick --base eccda3a (Task 11 range) → /tmp/gate-task-060-11.log
Agent: Task 11 type=task-implementer model=sonnet status=DONE commit=c4153d3
Agent: Task 11 type=task-reviewer model=sonnet status=DONE commit=c4153d3 verdict=APPROVED caused-fix=no
Note: Task 11's reviewer marked the dashboard-service go test not_evaluable because it did not run it. The implementer's report records a PASS for it, and the gate's range covers shared/go/dashboard.
Task 11: complete (commits eccda3a..c4153d3, review clean)
Handoff after Task 11 (gate eccda3a..c4153d3 unreconciled; all plan tasks complete — next: re-run the gate, then Step 5 branch end starting at merge-main)
Resumed (session 4) at branch end. Gate eccda3a..c4153d3: the /tmp/gate-task-060-11.log run shows EXIT=0 (--quick). Superseded by the branch-end flagless verify.
Branch end: merge-main up-to-date
Agent: Branch-end type=plan-adherence-reviewer(T1-6) model=sonnet status=DONE commit=33efc1c verdict=APPROVED caused-fix=no
Agent: Branch-end type=plan-adherence-reviewer(T7-11) model=sonnet status=DONE commit=33efc1c verdict=APPROVED caused-fix=no
Agent: Branch-end type=backend-guidelines-reviewer model=sonnet status=DONE commit=33efc1c verdict=APPROVED_WITH_FINDINGS caused-fix=no
Agent: Branch-end type=frontend-guidelines-reviewer model=sonnet status=DONE commit=33efc1c verdict=CHANGES_REQUIRED caused-fix=yes
Branch end: review CHANGES_REQUIRED. The nfl-scores loading state has no CardTitle, which breaks the registry-wide widget-container test. Reviewers wrote to separate files to avoid concurrent-write clobber; the controller merged them into audit.md.
Agent: Branch-end fix 1 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=e571e8a
Ruling: nfl-scores stays out of the seed layouts (the PRD non-goal at prd.md:54). The parity test gets an explicit UNSEEDED_TYPES exemption plus a staleness assertion. Cost if wrong: a one-line revert plus a seed edit.
Agent: Branch-end fix 2 type=task-implementer model=sonnet status=DONE commit=0124766
Note: a flagless verify on 33efc1c was stopped once it was stale. It had already shown the fmt/lint legs failing for sports-service (goimports x3, errcheck client.go:98) and the eslint leg failing for no-irregular-whitespace in nfl-scoreboard.ts:57. Those legs are skipped under --quick, so the per-task gates missed them.
Agent: Branch-end fix 3 type=task-implementer model=sonnet status=DONE commit=0da223e
Branch end: fix rounds 3/3 used (commits 33efc1c..0da223e). Next: flagless verify plus a task-reviewer over the fix range.
Agent: Branch-end fixes type=task-reviewer model=sonnet status=DONE commit=0da223e verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (non-blocking, branch-end fixes): the UNSEEDED_TYPES staleness check uses the registry, not WIDGET_TYPES. The whitespace normalization is pinned only through ICU output. Details in reviews/branch-end-fixes.md.
Branch end: review APPROVED_WITH_FINDINGS (the four branch-end reviewers plus the task-reviewer over fixes 33efc1c..0da223e; no blocking findings remain)
Flagless verify launched on 0eece72 → /tmp/verify-task-060-nfl-scores-widget-0eece72.log (not finished when this context ended)
Handoff after branch end (verify unreconciled)
Branch end: verify PASS. The flagless tools/verify.sh at 0eece72 had all 8 legs pass, including docker. The log is /tmp/verify-task-060-nfl-scores-widget-0eece72.log. Only ledger/docs commits have landed since. Next: Step 5 item 4, open the PR.
Branch end: pr opened PR #43 (head af576bc)
CI wait: PR #43 head 90cd706
