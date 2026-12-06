# Tasks: Caption under the CPU Usage and Temperature sparklines

Plan: [plan.md](plan.md)

One group, no new API (no Go signature; step 4 skipped, plan *Signatures*).

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | No new API (no skeleton). Test doubles: `pointsEvery` (with `fakeSeries` on it), `setSparkSeries` (bumps `gen`), `apiOverrideJS` behind `failAPI` and the new `answerAPI` | `internal/web/testhelpers_test.go` | AC3, AC5, AC6 | — | Tester | [ ] |
| 2 | G1 | Tests first: the tests of plan *Tests per criterion*, failing on the current assets | `internal/web/sparkcaption_test.go` | AC1–AC10 | 1 | Tester | [ ] |
| 3 | G1 | Markup: the two captions after their canvases; canvas `role`, `aria-label`, `aria-describedby` | `internal/web/assets/index.html` | AC1, AC2, AC5, AC8 | 2 | Dev | [ ] |
| 4 | G1 | Script: `celsiusNumber`, `wholeNumber` (per-core meter on it), `sparkSpanText`, `sparkRangeText`, `renderSparkCaption`, `drawCardSparkline`, `redrawSparklines` | `internal/web/assets/app.js` | AC1–AC7, AC10 | 3 | Dev | [ ] |
| 5 | G1 | Stylesheet: `.spark-caption` base, Console and Berry rules | `internal/web/assets/style.css` | AC5, AC9 | 3 | Dev | [ ] |
| 6 | G1 | Documentation: `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md`, `README.md`, `docs/ARCHITECTURE.md` as plan *Documentation updates* | `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md`, `README.md`, `docs/ARCHITECTURE.md` | AC1–AC9 | 4, 5 | Dev | [ ] |
| 7 | G1 | Test documentation: *Test doubles* and item 3 of `docs/UNIT_TESTS.md` | `docs/UNIT_TESTS.md` | AC3, AC5, AC6 | 2 | Tester | [ ] |
