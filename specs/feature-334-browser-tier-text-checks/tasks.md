# Tasks: Move the per-core markup and picker-clear text checks onto the browser tier

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | No new API (tier `tests`, no skeleton). Probe plan facts 5 and 6 on the unbroken page; add `axNode` and route `axIgnored` and `canvasAccessibility` through it | `internal/web/testhelpers_test.go`, `internal/web/gaugescale_test.go`, `internal/web/sparkcaption_test.go` | AC1 | — | Tester | [x] |
| 2 | G1 | `TestBrowser_PerCoreAccessible_AC1` with `meterAccessibility` and `checkMeterAccessible`; remove the second subtest of `TestIndexHTML_PerCoreList_AC8`; update the file's header comment | `internal/web/percore_test.go` | AC1 | 1 | Tester | [x] |
| 3 | G1 | Reduce `TestAppJS_StylePickerClear_AC1` to the scoped absence of `innerHTML` | `internal/web/theme_test.go` | AC2 | — | Tester | [x] |
| 4 | G1 | Run the broken versions and equal rewrites of spec AC3 in a scratch worktree; report the table | — (scratch worktree) | AC3 | 2, 3 | Tester | [x] |
| 5 | G1 | `docs/UNIT_TESTS.md` item 3: per-core meters' accessible text | `docs/UNIT_TESTS.md` | AC1 | 2 | Tester | [x] |
