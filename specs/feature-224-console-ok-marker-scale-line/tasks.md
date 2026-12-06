# Tasks: Console theme: OK marker on alert-capable cards and a scale line under the load gauges

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Skeleton: `#load-scale` element, empty `renderBadge(el, level)` and `fmtCores(n)` | `internal/web/assets/index.html`, `internal/web/assets/app.js` | AC10, AC13 | — | Dev | [ ] |
| 2 | G1 | Failing browser tests of the OK marker; adaptation of `TestAppJS_RenderAlertsSkipsOKStates` and of the Console green check (`greenOutsideDot`, `checkOnlyPiholeGreen`, subtest name, fixtures) | `internal/web/okmarker_test.go`, `internal/web/alerts_test.go`, `internal/web/palette_test.go` | AC1–AC9 | 1 | Tester | [ ] |
| 3 | G1 | Failing browser tests of the scale line | `internal/web/gaugescale_test.go` | AC10, AC11, AC13 | 1 | Tester | [ ] |
| 4 | G1 | `computeAlertLevels`, `renderBadge`, `fmtCores`, scale text; CSS rules of the plan | `internal/web/assets/app.js`, `internal/web/assets/style.css` | AC1–AC13 | 2, 3 | Dev | [ ] |
| 5 | G1 | Area documents, README feature list, *Related decisions* | `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md`, `README.md` | AC1–AC13 | 4 | Dev | [ ] |
| 6 | G1 | Browser-tier guard list | `docs/UNIT_TESTS.md` | AC1–AC13 | 4 | Tester | [ ] |
