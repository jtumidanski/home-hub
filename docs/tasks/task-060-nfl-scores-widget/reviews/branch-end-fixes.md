# Review: branch-end fixes 33efc1c..0da223e

verdict: APPROVED_WITH_FINDINGS. Blocking: 0.

## e571e8a (fix 1) PASS
- nfl-scoreboard-widget.tsx:44 loading branch renders CardTitle with the same classes as the loaded state (:61), so the widget-container title test is satisfied. Body skeletons are kept.
- New test "shows the title while loading" asserts the title text. It would fail before, because the header held only a Skeleton.
- The widget-container test, the sports tests and the parity test pass (7 files, 74 tests).

## 0124766 (fix 2) PASS
- Seeds are untouched, as ruled.
- UNSEEDED_TYPES is applied to both coverage tests.
- The new staleness test asserts each exempt type is registered (findWidget) and absent from both seeds, so it fails if a seed adds nfl-scores or the registry drops it. It passes.
- Non-blocking: the second skip loop iterates WIDGET_TYPES, but the staleness test checks the registry rather than the WIDGET_TYPES allowlist. An exempt type removed from WIDGET_TYPES but still registered would go unnoticed. Low risk.

## 0da223e (fix 3) PASS
- Whitespace: the old line 57 bytes are `[` e2 80 af (U+202F) c2 a0 (U+00A0) `]`. The new regex is `/[  ]/g`, which is identical in meaning. No irregular whitespace remains in frontend/src/lib/sports. The formatKickoff tests pass, including "Thu 8:15 PM" with a regular space. ESLint reports no issues.
- Non-blocking: no test feeds a literal U+202F or U+00A0 through formatKickoff, so the normalization is pinned only indirectly, through ICU output. The behavior is unchanged by this commit.
- goimports: the three files now have third-party imports first, then a separate local group. gofmt -l prints nothing.
- errcheck: client.go:99 now uses `defer func() { _ = resp.Body.Close() }()`. Behavior is the same.
- go test ./... in services/sports-service: 109 passed.

## Not evaluable
- I did not run golangci-lint and did not grep the other sports-service .go files for misordered imports (brief item 1). The controller's verify.sh covers both.
