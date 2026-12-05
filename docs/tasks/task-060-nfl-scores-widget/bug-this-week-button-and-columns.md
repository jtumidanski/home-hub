# bug: "This week" button shows on the current week after navigating back; plus matchups-per-row setting

Two items from PR #43 live testing. Item 1 is a bug; item 2 is a small enhancement
the operator asked for in the same pass.

## Item 1 — "This week" button visible on the current week

**Reproduced:** Live dashboard (operator), PR #43 head `8a289f3`. NFL Scores widget →
click "Next week" → click "Previous week" (now back on the current week).
**Observed:** The "This week" button is still shown, even though the widget is on the current week.
**Expected:** "This week" appears only when the displayed week is not the current week.
The button exists only to jump back to the current week, so it has no purpose there.
**Root cause:** `frontend/src/components/features/sports/nfl-scoreboard-widget.tsx:25`
shows the button when `ref !== null`, meaning whenever any week has been picked with the
arrows, whatever week that is. The response already includes
`attributes.isCurrent` (`frontend/src/types/models/sports.ts:49`). The backend computes it
correctly for explicit refs: it compares against the cached current-week ref, or falls back
to the week's start/end window (`services/sports-service/internal/scoreboard/processor.go:147`).
No backend change is needed.

## Item 2 — matchups per row (operator ruling: "Auto + optional override")

The widget currently stacks game cards in a single column
(`nfl-scoreboard-widget.tsx`, the `space-y-2 overflow-y-auto` div). At wide sizes (the widget
can already be resized to 12 columns; `maxSize.w` is 12, so don't change sizing) that leaves
most of the card empty.

- New config field `columns`, default `"auto"`.
  - `"auto"`: the number of columns follows the widget's container width, using container
    queries (the card is already `@container`). Start from 1 column and add columns as the
    container widens. Suggested thresholds: 2 at `@2xl`, 3 at `@5xl`, 4 at `@7xl`. Tune them
    so a game card never gets cramped; `nfl-game-card.tsx` is the content that has to fit.
  - `"1"`–`"4"`: a fixed number of columns, but still 1 column when the container is very
    narrow (below `@md`), so a 3-wide widget with override 4 doesn't break.
  - Tailwind needs static class names. Use an explicit map from setting to class string, not
    template-built classes.
- The list stays scrollable (`min-h-0 flex-1 overflow-y-auto`). Swap `space-y-2` for
  `grid gap-2` plus the column classes.
- The "No games this week" message spans the full row (`col-span-full`) or sits outside the grid.

## Fix

- `frontend/src/components/features/sports/nfl-scoreboard-widget.tsx`:
  - Line 25: the success-path button condition becomes `ref !== null && !(attrs?.isCurrent ?? false)`.
    Keep showing the button in the error branch while `ref !== null`, since there's no
    `attrs` there and the escape is still needed.
  - Add a `columns` prop (type `NflColumns = "auto" | "1" | "2" | "3" | "4"`, default
    `"auto"`) and lay out the game list as a grid as described above.
- `frontend/src/lib/dashboard/widgets/nfl-scores.ts`: add
  `columns: z.enum(["auto","1","2","3","4"]).meta({ optionLabels: { auto: "Auto", "1": "1 per row", "2": "2 per row", "3": "3 per row", "4": "4 per row" } }).default("auto")`,
  extend `NflScoresConfig` with `columns?: …`, and add it to `defaultConfig`. Layouts saved
  before this change have no `columns` key, so treat a missing value as `"auto"`.
- `frontend/src/components/features/dashboard-widgets/nfl-scores-adapter.tsx`: pass `config.columns` through.
- Tests:
  - `frontend/src/components/features/sports/__tests__/nfl-scoreboard-widget.test.tsx`: add a
    case where you navigate away, come back, and the response has `isCurrent: true`. Assert
    "This week" is **not** shown. It must fail before the fix and pass after. Keep the
    existing case at :112 (navigating to a non-current week shows the button) and adjust its
    fixture so the navigated-to week has `isCurrent: false`. Add a test that a fixed
    `columns` value applies its grid class and that `"auto"` applies the container-query classes.
  - `frontend/src/lib/dashboard/__tests__/widgets/nfl-scores.schema.test.ts`: check that
    `columns` defaults to `"auto"`, accepts `"1"`–`"4"`, and rejects `"5"`.
  - If `frontend/src/pages/dashboard-designer/__tests__/zod-form.test.tsx` or the renderer
    parity test pins the NFL config shape, update it.

## Not yet answered

- Whether `zod-form.tsx` renders `optionLabels` from `.meta()` on a plain `z.enum` (it
  definitely does for the enum inside `favoriteTeams`, see `zod-form.tsx:287`). If it
  doesn't, drop the meta and accept the title-cased raw values. Don't extend `zod-form.tsx`
  for this.
- Exact container-query thresholds: pick values that keep `NflGameCard` readable, and note
  your choice in the report.

## Outcome

- **Fixed in:** `64e9ae8`, "fix(frontend): hide This week on current week; add NFL columns setting".
- **Implementer (task-implementer, sonnet):** DONE.
  - Thresholds kept as suggested: 2 columns at `@2xl`, 3 at `@5xl`, 4 at `@7xl`. Not yet
    checked visually against how the game card renders.
  - Fixed `columns` values `"2"`–`"4"` use `grid-cols-1` plus `@md:grid-cols-N`, so they drop
    to one column below `@md`.
  - `optionLabels` meta dropped: plain `z.enum` fields in `zod-form.tsx` render
    `toTitleCase(opt)`, so the designer shows "Auto", "1"–"4".
  - The new "This week" test was not run against the pre-fix code, so it hasn't been seen to fail there.
- **Gates:**
  - `tools/verify.sh --quick --base 8a289f3` passed, but the frontend legs were skipped.
  - Flagless `tools/verify.sh` passed every leg: pins, build, vet, test, lint, frontend-build,
    eslint, docker.
- **Live re-test:** pending (operator).
- **Sizing:** no change. The widget can already be resized to 12 columns.
