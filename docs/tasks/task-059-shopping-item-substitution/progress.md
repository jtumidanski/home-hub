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
