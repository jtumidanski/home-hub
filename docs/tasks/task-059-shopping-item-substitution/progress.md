# SDD ledger — plan: docs/tasks/task-059-shopping-item-substitution/plan.md

Spec: docs/tasks/task-059-shopping-item-substitution/design.md (PRD prd.md). Mode: interactive (CLAUDE_DRIVE unset).

## Pre-flight scan

| Pair / task | Produces → consumes | Finding |
|---|---|---|
| T1↔T2 | getters/setters/`CloneModel` → Substitute/Remove | consistent |
| T1↔T5 | both touch `item/rest.go`, `rest_test.go` (T1 attrs, T5 `SubstituteRequest`) | additive, no conflict |
| T2↔T3 | `CategoryRef`, `Substitute`, `RemoveSubstitution`, errors | consistent |
| T3↔T4 | `SubstituteInput`, `Processor.Substitute/RemoveSubstitution(listID,id,…)` | consistent |
| T4↔T5 | `SubstituteItem(…, accessToken)`, `RemoveItemSubstitution`; error set | consistent |
| T6↔T7 | hook vars `{itemId, attrs}`, schema | consistent |
| T6↔T8 | remove hook vars `itemId`; T6 tsc fixture fixes may touch page test fixtures T8 rewrites | overlap only, no conflict |
| T7↔T8 | `SubstituteItemDialog` props | consistent |
| T1 self | tests use `ptr` helper | implementer adds if absent |
| T2 self | `CloneModel(...).SetQuantity` needs `.Build()` | wording only |
| T3 self | FR-13 test relies on existing `UpdateInput.ClearCategory` + unchanged `Update` | consistent with "do not modify Update" |
| T4 self | tests vs rules 1–3 of resolveSubstituteCategory | consistent |
| T5 self | malformed JSON → 400 depends on `server.InputHandler` | implementer verifies against shared server |
| T6, T7, T8 self | tests match interfaces | consistent |
| T9 self | duplicates /execute-task Step 5 item 2 | see ruling |

Ruling: Plan Task 9 (flagless verify + PRD §10 tick) is executed as branch-end item 2 (flagless verify via the gate) followed by a PRD-tick commit before review — the command's Step 5 owns the gate — cost if wrong: none, same command runs.
Ruling: plan tasks use `**Files:**` not `### Files`; controller appends a `### Files` inventory block to each brief — cost if wrong: a few lines of duplication.

Task 1: implementer DONE commit 0cd22d9 (base 2f674dc); implementer did not capture a red run.
Agent: Task 1 type=task-implementer model=sonnet status=DONE commit=0cd22d9
Gate 2f674dc..0cd22d9 attempt 1: ERROR — `/usr/bin/env bash` resolved to /bin/bash 3.2 (no `declare -A`); script crashed after the pins leg yet printed EXIT=0.
Ruling: every gate in this task runs with `PATH=/opt/homebrew/bin:$PATH` (bash 5.3) — tools/verify.sh is out of scope for task-059 and is not modified here; the false EXIT=0 goes to the user as a follow-up — cost if wrong: none, the gate script is the same.
Agent: Task 1 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 1: complete (commits 2f674dc..0cd22d9)
Parked (T1 review, non-blocking): `Make` routes originals through `Build()`, so a persisted `""` original_name breaks reads — T2/T3 must never persist "". JSON-null test checks only original_name. No red run captured.
Gate 2f674dc..0cd22d9 attempt 2 (bash 5.3): PASS (pins build vet). last-gated=0cd22d9
Task 2: implementer DONE commit a95a9cc (base 0cd22d9); red run captured.
Agent: Task 2 type=task-implementer model=sonnet status=DONE commit=a95a9cc
Ruling: design §5.2 step 2 "ref = … otherwise `name`" means the model's current name (`m.name`), not the trimmed input that step 1 also calls `name` — the brief's FR-7 case ("  Red Onion " → error) only holds under that reading — cost if wrong: none, the spec's own test case decides it. Design text left as-is; the ledger is the record.
Agent: Task 2 type=task-reviewer model=sonnet verdict=APPROVED caused-fix=no
Task 2: complete (commits 0cd22d9..a95a9cc)
Gate 0cd22d9..a95a9cc: PASS (pins build vet). last-gated=a95a9cc
Task 3: implementer DONE commit 044a684 (base a95a9cc); no red run captured; report abbreviated.
Agent: Task 3 type=task-implementer model=sonnet status=DONE commit=044a684
Gate a95a9cc..044a684: PASS (pins build vet). last-gated=044a684
Agent: Task 3 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 3: complete (commits a95a9cc..044a684)
Parked (T3 review, non-blocking): AfterPatch test asserts name/qty/category name only (not CategoryID/sort order); no processor test pins NULL-category restore after a PATCH adds a category (model handles it, substitution.go:63-77) — review focus 2 says "including NULLs"; surface at branch-end review. Provider errors map to ErrNotFound (matches existing pattern).
Task 4: implementer DONE commit 6ac7d35 (base 044a684); no red run captured.
Agent: Task 4 type=task-implementer model=sonnet status=DONE commit=6ac7d35
Gate 044a684..6ac7d35: PASS (pins build vet). last-gated=6ac7d35
Agent: Task 4 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 4: complete (commits 044a684..6ac7d35)
Parked (T4 review, non-blocking): lookup-miss/error tests don't assert the recipe stub was hit; Warn log fields unasserted; case-only no-op substitute still calls recipe lookup before the 422 (matches design).
Note for next context: run every gate as `PATH=/opt/homebrew/bin:$PATH tools/verify.sh …` (see ruling above). Briefs for Tasks 5-8 not yet generated; append a `### Files` block to each. Gate fully reconciled through 6ac7d35.
Handoff after Task 4 (4 tasks this session)
Ruling: this host runs bash 5.2 natively (no /opt/homebrew); gates from Task 5 on run plain `tools/verify.sh` — cost if wrong: an ERROR gate, re-run.
Task 5: implementer DONE commit 7624ee8 (base 7a9390c). Routes follow design §5.5: POST and DELETE `/shopping/lists/{id}/items/{itemId}/substitution`, both 200 with `shopping-items`. (Controller's Files block wrongly said PATCH; design wins.) No report file written; the hand-back is the report.
Agent: Task 5 type=task-implementer model=sonnet status=DONE commit=7624ee8
Gate 6ac7d35..7624ee8: launched.
Agent: Task 5 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 5: complete (commits 7a9390c..7624ee8)
Parked (T5 review, non-blocking): recipe stub always returns 404, so there is no HTTP-level category-resolution test (covered in T4 processor tests).
Gate 6ac7d35..7624ee8: PASS (pins build vet). last-gated=7624ee8
Note: `go.work.sum` shows an uncommitted +2 line diff (go toolchain side effect); left uncommitted, not task scope.
Task 6: implementer DONE_WITH_CONCERNS commit 9d8914b (base 7624ee8); no red run captured; ran `npm ci` in frontend (gitignored). No report file; hand-back is the report.
Agent: Task 6 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=9d8914b
Gate 7624ee8..9d8914b: PASS (pins build vet; frontend legs skipped under --quick). last-gated=9d8914b
Agent: Task 6 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 6: complete (commits 7624ee8..9d8914b)
Parked (T6 review, non-blocking): removeSubstitution test doesn't assert setTenant; hooks untested (brief didn't ask); fixtures not grepped for missing new fields (tsc clean).
Task 7: implementer DONE_WITH_CONCERNS commit c0faacd (base 9d8914b).
Ruling: the brief's helper-text formula `original_quantity ?? quantity` contradicts its own test case (substituted, original_quantity null → no "·"); the implementation uses `is_substituted ? original_quantity : quantity` — the test case decides, same as the T2 ruling — cost if wrong: one-line display change.
Agent: Task 7 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=c0faacd
Gate 9d8914b..c0faacd: PASS (pins build vet; frontend legs skipped under --quick). last-gated=c0faacd
Agent: Task 7 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 7: complete (commits 9d8914b..c0faacd)
Parked (T7 review, non-blocking): Radix polyfills on HTMLElement.prototype are not restored (vitest per-file isolation contains them); the form resets only when item.id changes, so the parent must null `item` on close (carried into the T8 brief).
Task 8: implementer DONE_WITH_CONCERNS commit facca76 (base c0faacd); no red run captured; full frontend vitest passed (178 files / 1137 tests), tsc clean, lint 0 errors (1 pre-existing warning in new-dashboard-modal.tsx).
Agent: Task 8 type=task-implementer model=sonnet status=DONE_WITH_CONCERNS commit=facca76
Gate c0faacd..facca76: PASS (pins build vet; frontend legs skipped under --quick). last-gated=facca76
Agent: Task 8 type=task-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Task 8: complete (commits c0faacd..facca76)
Parked (T8 review, non-blocking): page-test Radix polyfills not restored in afterEach (ruled non-blocking, per-file isolation); the "for:" test checks only the for-line for line-through.
Note for next context: Task 9 is executed as branch-end per the earlier ruling — start Step 5 item 1 (merge main), then flagless verify (it is the first run of the frontend legs on this branch), then the PRD §10 tick commit, then review. Gates on this host run plain `tools/verify.sh` (bash 5.2). `go.work.sum` has a stray uncommitted +2 line diff; it may block merge-main, so resolve it first (inspect it, then commit or restore it).
Handoff after Task 8 (4 tasks this session)
Branch end: merge-main up-to-date
Ruling: Plan Task 9 Step 3 (PRD §10 tick) landed as 20e8ca4 before the flagless verify, so the verify judges the final head; the "flagless verify exits 0" box stays unticked until the gate passes — cost if wrong: one docs-only commit.
Agent: Branch-end type=plan-adherence-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Agent: Branch-end type=backend-guidelines-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Agent: Branch-end type=frontend-guidelines-reviewer model=sonnet verdict=APPROVED_WITH_FINDINGS caused-fix=no
Parked (branch-end review, non-blocking): substitution validation returns 422 not 400 (DOM-17), as the PRD/design require; item/substitution_test.go is mostly sequential subtests, not table-driven; no processor-level NULL-category restore test (model level covers it); shopping-item-actions.tsx is tested only through page tests; page checks original_quantity truthiness while the dialog checks `!== null`; plan.md step checkboxes are unticked (the ledger holds the state).
Branch end: review APPROVED
Note for next context: flagless verify was launched on head 20e8ca4 and logs to /tmp/verify-task-059-shopping-item-substitution-20e8ca4.log. If that log has an `EXIT=` line, reconcile from it; otherwise re-run it. The review artifact docs/tasks/task-059-shopping-item-substitution/audit.md is still uncommitted, so the verified head stays 20e8ca4. After verify PASS, tick the last PRD §10 box and commit it together with audit.md as a docs commit; it touches docs/tasks only. Then open the PR (Step 5 item 4).
Handoff after branch end (verify unreconciled)
Branch end: verify FAIL (head 20e8ca4; lint leg only — gofumpt in services/shopping-service/internal/item/builder.go:75; pins/build/vet/test/frontend-build/eslint/docker PASSED)
Verify fix round 1: dispatched task-implementer (sonnet), brief .superpowers/sdd/plan/verify-fix-1-brief.md.
Agent: Branch-end verify fix 1 type=task-implementer model=sonnet status=DONE commit=a08abcc
Verify fix round 1: a08abcc — whitespace-only gofumpt fix to services/shopping-service/internal/item/builder.go; matches the gofumpt diff from the failing log. gofumpt was not run standalone; the lint leg of the next verify confirms it.
Agent: Branch-end verify fix 1 type=task-reviewer model=sonnet verdict=APPROVED caused-fix=no
Branch end: review APPROVED (fix round 1 a08abcc re-reviewed; earlier full-branch review stands — the fix is formatting-only)
Note for next context: flagless verify was launched on head a08abcc and logs to /tmp/verify-task-059-shopping-item-substitution-a08abcc.log. The commit after a08abcc is ledger-only, so that log judges the code head. If the log has an `EXIT=` line, reconcile from it; otherwise re-run it. Then follow the earlier note: tick the last PRD §10 box, commit it together with audit.md (docs only), and open the PR. Leave the `go.work.sum` stray diff uncommitted.
Handoff after branch end (verify unreconciled)
Branch end: verify PASS (head a08abcc; /tmp/verify-task-059-shopping-item-substitution-a08abcc.log EXIT=0, all 8 legs PASSED; later commits are ledger/docs-only)
CI wait: PR #41 head 17c126e
